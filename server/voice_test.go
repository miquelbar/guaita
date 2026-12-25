package server

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestLocalVoice(t *testing.T) {
	dir := t.TempDir()
	cli := filepath.Join(dir, "whisper-cli")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\n/bin/cat >/dev/null\ncase \" $* \" in *\" -otxt -of - \"*) ;; *) exit 0;; esac\necho 'Check totals.'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("GUAITA_VOICE_MODEL", cli)
	s := New(Config{})
	if !strings.Contains(RenderMobileHTML(7), `data-local="true"`) || !strings.Contains(RenderAdminHTML(AdminPageData{}), `data-local="true"`) {
		t.Fatal("missing local voice control")
	}
	for _, test := range []struct {
		addr, origin string
		size, code   int
	}{
		{"192.0.2.1:8000", "", 8000, 401},
		{"127.0.0.1:8000", "https://example.invalid", 8000, 403},
		{"127.0.0.1:8000", "", 8001, 400},
		{"127.0.0.1:8000", "", 9600002, 413},
		{"127.0.0.1:8000", "", 9600000, 200},
		{"127.0.0.1:8000", "", 1920002, 200},
		{"127.0.0.1:8000", "", 8000, 200},
	} {
		r := httptest.NewRequest("POST", "http://localhost:8085/api/voice", bytes.NewReader(make([]byte, test.size)))
		r.RemoteAddr = test.addr
		r.Header.Set("Content-Type", "application/octet-stream")
		r.Header.Set("Origin", test.origin)
		w := httptest.NewRecorder()
		s.Routes().ServeHTTP(w, r)
		if w.Code != test.code || w.Code == 200 && w.Body.String() != "Check totals." {
			t.Fatalf("expected %d, got %d %q", test.code, w.Code, w.Body.String())
		}
	}
	wav, _ := io.ReadAll(voiceWAV(make([]byte, 8000)))
	if len(wav) != 8044 || string(wav[:4]) != "RIFF" || string(wav[36:40]) != "data" {
		t.Fatal("invalid WAV envelope")
	}
}

func TestVoiceStream(t *testing.T) {
	dir := t.TempDir()
	cli := filepath.Join(dir, "whisper-cli")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\n/bin/cat > \"$CAPTURE\"\necho 'Draft.'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("GUAITA_VOICE_MODEL", cli)
	capture := filepath.Join(dir, "voice.wav")
	t.Setenv("CAPTURE", capture)
	s := New(Config{})
	server := httptest.NewServer(s.Routes())
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/voice/stream"
	if c, resp, err := websocket.DefaultDialer.Dial(url, http.Header{"Origin": {"https://example.invalid"}}); err == nil || resp == nil || resp.StatusCode != 403 {
		if c != nil {
			c.Close()
		}
		t.Fatal("foreign origin accepted")
	}
	dial := func() *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Origin": {server.URL}})
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		return c
	}
	c := dial()
	first := bytes.Repeat([]byte{1, 2}, 4000)
	second := bytes.Repeat([]byte{3, 4}, 200)
	if err := c.WriteMessage(websocket.BinaryMessage, first); err != nil {
		t.Fatal(err)
	}
	c.Close()
	for i := 0; i < 100 && s.voiceStreaming.Load(); i++ {
		time.Sleep(time.Millisecond * 10)
	}
	if _, err := os.Stat(capture); !os.IsNotExist(err) {
		t.Fatal("canceled recording transcribed")
	}
	c = dial()
	defer c.Close()
	for _, frame := range [][]byte{first, second} {
		if err := c.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.WriteMessage(websocket.TextMessage, []byte("finish")); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Status int
		Text   string
	}
	if err := c.ReadJSON(&reply); err != nil || reply.Status != 200 || reply.Text != "Draft." {
		t.Fatalf("reply: %v %v", reply, err)
	}
	data, err := os.ReadFile(capture)
	if err != nil || len(data) != 8444 || !bytes.Equal(data[44:], append(first, second...)) {
		t.Fatal("missing or reordered audio")
	}
}

// Exercise the installed CLI with synthetic speech when the local model is available.
func TestWhisperReturnsSpeechOnStdout(t *testing.T) {
	cli, model, ok := voiceTools()
	if !ok {
		t.Skip("local transcription unavailable")
	}
	say, err := exec.LookPath("say")
	if err != nil {
		t.Skip("system speech synthesizer unavailable")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "fixture.wav")
	if err := exec.Command(say, "-o", input, "--data-format=LEI16@16000", "Hello, this is a microphone test. Please check the documents for tomorrow.").Run(); err != nil {
		t.Fatal(err)
	}
	wav, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(wav, []byte("data"))
	if start < 0 || start+8 >= len(wav) {
		t.Fatal("missing WAV audio")
	}
	t.Chdir(dir)
	text, status := transcribeVoice(context.Background(), cli, model, wav[start+8:])
	if status != 200 || strings.TrimSpace(text) == "" {
		t.Fatalf("expected speech on stdout, got %d: %s", status, text)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != "fixture.wav" {
		t.Fatal("unexpected transcription artifact")
	}
}
