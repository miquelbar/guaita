package request

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

var MCPAgents = []string{"Agy", "Vibe", "Claude", "MCP"}

func mcpAgent(name string) bool {
	for _, agent := range MCPAgents {
		if name == agent {
			return true
		}
	}
	return false
}

func privateSocketDirectory(path string) bool {
	dir, err := os.Stat(filepath.Dir(path))
	return err == nil && dir.IsDir() && dir.Mode().Perm()&0077 == 0 &&
		dir.Sys().(*syscall.Stat_t).Uid == uint32(os.Getuid())
}

// ListenMCP protects the bridge with a private directory and a process-owned lock.
func ListenMCP(path string) (net.Listener, func(), error) {
	if !filepath.IsAbs(path) {
		return nil, nil, errors.New("request socket path must be absolute")
	}
	if !privateSocketDirectory(path) {
		return nil, nil, errors.New("request socket needs a private directory owned by the current user")
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, nil, errors.New("request socket is already in use")
	}
	cleanup := func() { _ = lock.Close() }
	if info, statErr := os.Lstat(path); statErr == nil {
		if info.Mode()&os.ModeSocket == 0 {
			cleanup()
			return nil, nil, errors.New("request socket path is occupied")
		}
		if err = os.Remove(path); err != nil {
			cleanup()
			return nil, nil, err
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		cleanup()
		return nil, nil, statErr
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return listener, func() {
		_ = listener.Close()
		cleanup()
	}, nil
}

type mcpCall struct {
	ID        string     `json:"id"`
	Agent     string     `json:"agent"`
	Session   string     `json:"session"`
	Questions []Question `json:"questions"`
}

func mcpQuestions(questions []Question) bool {
	if len(questions) == 0 || len(questions) > 20 {
		return false
	}
	seen := make(map[string]bool)
	for _, question := range questions {
		if question.ID == "" || question.Text == "" || seen[question.ID] ||
			(len(question.Options) == 0 && !question.Custom) || len(question.Options) > 20 {
			return false
		}
		seen[question.ID] = true
		for _, option := range question.Options {
			if option.Value == "" || option.Label == "" {
				return false
			}
		}
	}
	return true
}

// MCPHandler is served only on a dedicated local Unix socket.
func MCPHandler(store *Store) http.Handler {
	waiting := make(map[string]bool)
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("POST /call", func(w http.ResponseWriter, r *http.Request) {
		var call mcpCall
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
		if decoder.Decode(&call) != nil || !mcpAgent(call.Agent) ||
			len(call.Session) != 24 || len(call.ID) != 64 || !mcpQuestions(call.Questions) {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		id := ID(call.Agent, call.Session, call.ID)
		mu.Lock()
		if waiting[id] {
			mu.Unlock()
			http.Error(w, "Request is already connected", http.StatusConflict)
			return
		}
		waiting[id] = true
		mu.Unlock()
		defer func() {
			store.Resolve(id)
			mu.Lock()
			delete(waiting, id)
			mu.Unlock()
		}()

		answers := make(chan Answers)
		store.Open(Request{ID: id, Source: call.Agent, Session: call.Session, Questions: call.Questions}, func(_ context.Context, values Answers) error {
			select {
			case <-r.Context().Done():
				return ErrUnavailable
			case answers <- values:
				return nil
			}
		})
		select {
		case <-r.Context().Done():
		case reply := <-answers:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(reply)
		}
	})
	return mux
}

var askTool = json.RawMessage(`{
	"name": "ask_user",
	"description": "Ask the user questions via the Guaita Requests inbox and wait for their responses. Use this tool when you need the user to choose options or provide clarifying input.",
	"inputSchema": {
		"type": "object",
		"required": ["questions"],
		"properties": {"questions": {"type": "array", "minItems": 1, "maxItems": 20, "items": {
			"type": "object",
			"required": ["id", "text"],
			"properties": {
				"id": {"type":"string"},
				"header": {"type":"string"},
				"text": {"type":"string"},
				"multiple": {"type":"boolean"},
				"custom": {"type":"boolean", "description":"Enable write-in answers."},
				"options": {"type":"array", "items":{"type":"object", "required":["value","label"],
					"properties":{"value":{"type":"string"},"label":{"type":"string"},"detail":{"type":"string"}}}}
			}
		}}}
	}
}`)

// ServeMCP bridges a standard stdio MCP session to the same inbox as native requests.
func ServeMCP(ctx context.Context, agent, socket string, in io.Reader, out io.Writer) error {
	if !mcpAgent(agent) || !filepath.IsAbs(socket) {
		return errors.New("provide a supported agent name and an absolute socket path")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			if !privateSocketDirectory(socket) {
				return nil, errors.New("request socket directory is unavailable")
			}
			dialer := net.Dialer{Timeout: 2 * time.Second}
			return dialer.DialContext(ctx, "unix", socket)
		},
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	session := make([]byte, 12)
	_, _ = rand.Read(session)
	sessionID := hex.EncodeToString(session)

	var outputMu sync.Mutex
	encoder := json.NewEncoder(out)
	reply := func(id json.RawMessage, result any) {
		outputMu.Lock()
		defer outputMu.Unlock()
		_ = encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
	fail := func(id json.RawMessage, code int, message string) {
		outputMu.Lock()
		defer outputMu.Unlock()
		_ = encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message}})
	}

	reader := bufio.NewScanner(in)
	reader.Buffer(make([]byte, 4096), 256<<10)
	var callsMu sync.Mutex
	calls := make(map[string]context.CancelFunc)
	var sequence uint64
	initialized := false
	for reader.Scan() {
		var msg rpcMessage
		if json.Unmarshal(reader.Bytes(), &msg) != nil {
			continue
		}
		if msg.Method == "notifications/cancelled" {
			var params struct{ RequestID json.RawMessage }
			if json.Unmarshal(msg.Params, &params) == nil {
				callsMu.Lock()
				if stop := calls[string(params.RequestID)]; stop != nil {
					stop()
				}
				callsMu.Unlock()
			}
			continue
		}
		if len(msg.ID) == 0 {
			continue
		}
		if !initialized && msg.Method != "initialize" && msg.Method != "ping" {
			fail(msg.ID, -32600, "Initialize the MCP session first")
			continue
		}
		switch msg.Method {
		case "initialize":
			var params struct{ ProtocolVersion string }
			_ = json.Unmarshal(msg.Params, &params)
			switch params.ProtocolVersion {
			case "2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05":
			default:
				params.ProtocolVersion = "2024-11-05"
			}
			reply(msg.ID, map[string]any{
				"protocolVersion": params.ProtocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]string{"name": "guaita-requests", "version": "1"},
				"instructions":    "Use ask_user when you need a decision or additional information from the user.",
			})
			initialized = true
		case "ping":
			reply(msg.ID, map[string]any{})
		case "tools/list":
			reply(msg.ID, map[string]any{"tools": []json.RawMessage{askTool}})
		case "tools/call":
			var params struct {
				Name      string
				Arguments struct{ Questions []Question }
			}
			if json.Unmarshal(msg.Params, &params) != nil || params.Name != "ask_user" || !mcpQuestions(params.Arguments.Questions) {
				fail(msg.ID, -32602, "Provide valid questions")
				continue
			}
			key := string(msg.ID)
			callsMu.Lock()
			if calls[key] != nil {
				callsMu.Unlock()
				fail(msg.ID, -32600, "Request ID is already in use")
				continue
			}
			callCtx, stop := context.WithCancel(ctx)
			calls[key] = stop
			callsMu.Unlock()
			sequence++
			call := mcpCall{ID: ID(key, strconv.FormatUint(sequence, 10)), Agent: agent, Session: sessionID, Questions: params.Arguments.Questions}
			go func(id json.RawMessage, call mcpCall) {
				defer func() {
					stop()
					callsMu.Lock()
					delete(calls, string(id))
					callsMu.Unlock()
				}()
				result, err := bridgeCall(callCtx, client, call)
				if callCtx.Err() != nil {
					return
				}
				text := string(result)
				if err != nil {
					text = err.Error()
				}
				reply(id, map[string]any{
					"content": []map[string]string{{"type": "text", "text": text}}, "isError": err != nil,
				})
			}(msg.ID, call)
		default:
			fail(msg.ID, -32601, "Method not found")
		}
	}
	return reader.Err()
}

func bridgeCall(ctx context.Context, client *http.Client, call mcpCall) ([]byte, error) {
	body, err := json.Marshal(call)
	if err != nil {
		return nil, err
	}
	for ctx.Err() == nil {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/call", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err == nil {
			if resp.StatusCode == http.StatusOK {
				result, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
				resp.Body.Close()
				if err == nil && json.Valid(result) {
					return result, nil
				}
			} else {
				resp.Body.Close()
				if resp.StatusCode != http.StatusConflict {
					return nil, errors.New("Guaita rejected this request")
				}
			}
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	return nil, ctx.Err()
}
