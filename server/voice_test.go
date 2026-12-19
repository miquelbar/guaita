package server

import (
	"bytes"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalVoice(t *testing.T) {
	dir := t.TempDir()
	cli := filepath.Join(dir, "whisper-cli")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\n/bin/cat >/dev/null\necho 'Check totals.'\n"), 0700); err != nil {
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
		{"127.0.0.1:8000", "", 1920002, 413},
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
