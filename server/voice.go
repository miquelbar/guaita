package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func voiceTools() (string, string, bool) {
	cli, err := exec.LookPath("whisper-cli")
	if err != nil {
		return "", "", false
	}
	model := os.Getenv("GUAITA_VOICE_MODEL")
	if model == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return "", "", false
		}
		model = filepath.Join(cache, "guaita", "ggml-base.bin")
	}
	info, err := os.Stat(model)
	return cli, model, err == nil && info.Mode().IsRegular()
}

func localVoiceAvailable() bool {
	_, _, ok := voiceTools()
	return ok
}

// Build the WAV header here so the decoder only receives mono 16 kHz PCM.
func voiceWAV(pcm []byte) io.Reader {
	var header bytes.Buffer
	header.WriteString("RIFF")
	binary.Write(&header, binary.LittleEndian, uint32(len(pcm)+36))
	header.WriteString("WAVEfmt ")
	binary.Write(&header, binary.LittleEndian, uint32(16))
	binary.Write(&header, binary.LittleEndian, []uint16{1, 1})
	binary.Write(&header, binary.LittleEndian, []uint32{16000, 32000})
	binary.Write(&header, binary.LittleEndian, []uint16{2, 16})
	header.WriteString("data")
	binary.Write(&header, binary.LittleEndian, uint32(len(pcm)))
	return io.MultiReader(&header, bytes.NewReader(pcm))
}

func (s *Server) handleVoice(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) || !s.checkRemoteAuth(w, r) {
		return
	}
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		http.Error(w, "Expected PCM audio", http.StatusUnsupportedMediaType)
		return
	}
	cli, model, ok := voiceTools()
	if !ok {
		http.Error(w, "Local transcription unavailable", 503)
		return
	}
	if !s.voiceBusy.CompareAndSwap(false, true) {
		http.Error(w, "Transcription busy", 429)
		return
	}
	defer s.voiceBusy.Store(false)
	pcm, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 60*32000))
	if err != nil {
		http.Error(w, "Invalid or oversized recording", 413)
		return
	}
	if len(pcm) < 8000 || len(pcm)%2 != 0 {
		http.Error(w, "Invalid recording", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, "-m", model, "-l", "auto", "-nt", "-np", "-otxt", "-of", "-", "-f", "-")
	cmd.Stdin = voiceWAV(pcm)
	out, err := cmd.Output()
	if err != nil {
		http.Error(w, "Transcription failed", 502)
		return
	}
	text := strings.TrimSpace(string(out))
	if text == "" || text == "[BLANK_AUDIO]" {
		http.Error(w, "No speech detected", 422)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, text)
}
