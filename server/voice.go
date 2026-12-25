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

	"github.com/gorilla/websocket"
)

const maxVoiceBytes = 5 * 60 * 32000 // Five minutes of mono 16-bit PCM at 16 kHz.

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
	if r.ContentLength > maxVoiceBytes {
		http.Error(w, "Invalid or oversized recording", 413)
		return
	}
	// Allow slower uploads without extending read deadlines for other routes.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(90 * time.Second))
	var audio bytes.Buffer
	defer func() { clear(audio.Bytes()) }()
	if r.ContentLength > 0 {
		audio.Grow(int(r.ContentLength) + bytes.MinRead)
	}
	if _, err := audio.ReadFrom(http.MaxBytesReader(w, r.Body, maxVoiceBytes)); err != nil {
		http.Error(w, "Invalid or oversized recording", 413)
		return
	}
	text, status := transcribeVoice(r.Context(), cli, model, audio.Bytes())
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	io.WriteString(w, text)
}

func transcribeVoice(parent context.Context, cli, model string, pcm []byte) (string, int) {
	if len(pcm) < 8000 || len(pcm)%2 != 0 {
		return "Invalid recording", 400
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	// With stdin input, whisper-cli needs an explicit text output. The dash routes it to stdout.
	cmd := exec.CommandContext(ctx, cli, "-m", model, "-l", "auto", "-nt", "-np", "-otxt", "-of", "-", "-f", "-")
	cmd.Stdin = voiceWAV(pcm)
	out, err := cmd.Output()
	if err != nil {
		return "Transcription failed", 502
	}
	text := strings.TrimSpace(string(out))
	if text == "" || text == "[BLANK_AUDIO]" {
		return "No speech detected", 422
	}
	return text, 200
}

// A closed connection discards unfinished recordings. Only an explicit finish
// hands the bounded, in-memory PCM buffer to the local transcriber.
func (s *Server) handleVoiceStream(w http.ResponseWriter, r *http.Request) {
	if !s.checkRemoteAuth(w, r) {
		return
	}
	if !s.isSameOriginRequest(r) {
		http.Error(w, "Invalid origin", 403)
		return
	}
	cli, model, ok := voiceTools()
	if !ok || !s.voiceStreaming.CompareAndSwap(false, true) {
		http.Error(w, "Voice stream unavailable", 503)
		return
	}
	defer s.voiceStreaming.Store(false)
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(16384)
	deadline := time.Now().Add(6 * time.Minute)
	var audio bytes.Buffer
	defer func() { clear(audio.Bytes()) }()
	for {
		next := time.Now().Add(15 * time.Second)
		if next.After(deadline) {
			next = deadline
		}
		conn.SetReadDeadline(next)
		kind, data, err := conn.ReadMessage()
		if err != nil || !s.IsAuthorized(r) {
			return
		}
		if kind == websocket.TextMessage && string(data) == "finish" {
			if !s.voiceBusy.CompareAndSwap(false, true) {
				return
			}
			defer s.voiceBusy.Store(false)
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			// A tab closing during transcription should stop the subprocess.
			conn.SetReadDeadline(time.Now().Add(6 * time.Minute))
			go func() {
				defer cancel()
				_, _, _ = conn.ReadMessage()
			}()
			text, status := transcribeVoice(ctx, cli, model, audio.Bytes())
			if s.IsAuthorized(r) {
				conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				conn.WriteJSON(map[string]any{"status": status, "text": text})
			}
			return
		}
		if kind != websocket.BinaryMessage || len(data) == 0 || len(data)%2 != 0 || audio.Len()+len(data) > maxVoiceBytes {
			return
		}
		audio.Write(data)
	}
}

// A same-origin module keeps the audio processor compatible with the page CSP.
func (s *Server) handleVoiceProcessor(w http.ResponseWriter, r *http.Request) {
	if !s.checkRemoteAuth(w, r) {
		return
	}
	w.Header().Set("Content-Type", "text/javascript")
	io.WriteString(w, `class VoicePCM extends AudioWorkletProcessor {
    constructor() {
        super();
        this.frame = new Int16Array(4000);
        this.used = 0;
        this.port.onmessage = () => {
            this.done = true;
            if (this.used) this.port.postMessage(this.frame.slice(0, this.used).buffer);
            this.port.postMessage(null);
        };
    }
    process(inputs) {
        if (this.done) return false;
        const samples = inputs[0][0];
        if (!samples) return true;
        for (const sample of samples) {
            this.frame[this.used++] = Math.max(-1, Math.min(1, sample)) * 32767;
            if (this.used === this.frame.length) {
                this.port.postMessage(this.frame.buffer);
                this.used = 0;
            }
        }
        return true;
    }
}
registerProcessor('voice-pcm', VoicePCM);`)
}
