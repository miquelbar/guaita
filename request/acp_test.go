package request

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run this test binary as a synthetic stdio agent. No installed agent,
// network, account, model or user transcript participates.
func TestACPWorker(t *testing.T) {
	if os.Getenv("GUAITA_FIXTURE_ACP") != "1" {
		return
	}
	mode := os.Getenv("GUAITA_FIXTURE_MODE")
	scanner := bufio.NewScanner(os.Stdin)
	read := func(method string) acpMessage {
		var msg acpMessage
		if !scanner.Scan() || json.Unmarshal(scanner.Bytes(), &msg) != nil || msg.Method != method {
			os.Exit(3)
		}
		return msg
	}
	read("initialize")
	fmt.Printf(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":%t}}}`+"\n", mode != "unsupported")
	load := read("session/load")
	if !strings.Contains(string(load.Params), `"sessionId":"fixture"`) {
		os.Exit(4)
	}
	sid := "fixture"
	if mode == "foreign" {
		sid = "other"
	}
	chunk := func(role, text string) {
		fmt.Printf(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":%q,"update":{"sessionUpdate":"%s_message_chunk","content":{"type":"text","text":%q}}}}`+"\n", sid, role, text)
	}
	chunk("user", "first")
	chunk("agent", "part ")
	chunk("agent", "two")
	fmt.Println(`{"jsonrpc":"2.0","id":2,"result":{}}`)
	if mode == "reconnect" {
		if _, err := os.Stat("seen"); os.IsNotExist(err) {
			os.WriteFile("seen", nil, 0600)
			os.Exit(0)
		}
	}
	read("session/prompt")
	if mode == "lost" {
		os.Exit(0)
	}
	chunk("user", "new")
	fmt.Println(`{"jsonrpc":"2.0","id":"p","method":"session/request_permission","params":{"sessionId":"fixture","toolCall":{"title":"Read example?","toolCallId":"call"},"options":[{"optionId":"deny","name":"No","kind":"reject_once"}]}}`)
	reply := read("")
	if string(reply.ID) != `"p"` || !strings.Contains(string(reply.Result), `"optionId":"deny"`) {
		os.Exit(5)
	}
	chunk("agent", "finished")
	fmt.Println(`{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`)
	scanner.Scan()
	os.Exit(0)
}
func fixtureProfile(t *testing.T, mode string) (acpProfile, *Store) {
	t.Helper()
	t.Setenv("GUAITA_FIXTURE_ACP", "1")
	t.Setenv("GUAITA_FIXTURE_MODE", mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := acpProfile{Name: "sample", SessionID: "fixture", Command: exe, Args: []string{"-test.run=^TestACPWorker$"}, Cwd: t.TempDir()}
	store := NewStore(nil, nil)
	store.SetOnline(p.source(), true)
	return p, store
}
func TestACPTranscriptAndPermission(t *testing.T) {
	p, s := fixtureProfile(t, "")
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	if _, err := p.Link(ctx, "other", s); err == nil {
		t.Fatal("unconfigured session")
	}
	chat, err := p.Link(ctx, p.SessionID, s)
	if err != nil {
		t.Fatal(err)
	}
	defer chat.Close()
	page, err := chat.Page(ctx, "")
	if err != nil || len(page.Rows) != 2 || page.Rows[0].Role != "user" || page.Rows[1].Role != "agent" || page.Rows[1].Text != "part two" {
		t.Fatal(page, err)
	}
	if _, err := chat.Send(ctx, "stale", "n", "new", ""); err == nil {
		t.Fatal("stale send")
	}
	if _, err := chat.Send(ctx, page.Revision, "n", "new", ""); err != nil {
		t.Fatal(err)
	}
	var r Request
	for {
		snap, ch := s.Watch()
		if len(snap.Requests) == 1 {
			r = snap.Requests[0]
			break
		}
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatal("no permission")
		}
	}
	if r.Source != p.source() || r.Session != p.SessionID {
		t.Fatal(r)
	}
	if s.Submit(ctx, r.ID, Answers{"permission": {"unknown"}}) != ErrInvalid {
		t.Fatal("unknown option")
	}
	if err := s.Submit(ctx, r.ID, Answers{"permission": {"deny"}}); err != nil {
		t.Fatal(err)
	}
	if s.Submit(ctx, r.ID, Answers{"permission": {"deny"}}) != ErrUnavailable {
		t.Fatal("duplicate permission")
	}
	for {
		next, err := chat.Page(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if next.Turn == "" {
			if len(next.Rows) != 4 || next.Rows[2].Text != "new" || next.Rows[3].Text != "finished" || s.HasSession(r.Source, r.Session) {
				t.Fatal(next)
			}
			if _, err := chat.Send(ctx, next.Revision, "n", "new", ""); err == nil {
				t.Fatal("nonce replay")
			}
			break
		}
		select {
		case <-chat.Events():
		case <-ctx.Done():
			t.Fatal("turn never completed")
		}
	}
}
func TestACPFailClosed(t *testing.T) {
	for _, mode := range []string{"foreign", "unsupported", "lost"} {
		t.Run(mode, func(t *testing.T) {
			p, s := fixtureProfile(t, mode)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			chat, err := p.Link(ctx, p.SessionID, s)
			if mode != "lost" {
				if err == nil {
					chat.Close()
					t.Fatal("unexpected link")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer chat.Close()
			page, _ := chat.Page(ctx, "")
			if _, err = chat.Send(ctx, page.Revision, "n", "new", ""); err != ErrUnknownDelivery {
				t.Fatal(err)
			}
			if s.reserveDelivery(p.source(), p.SessionID, page.Revision, "again", "new") == nil {
				t.Fatal("ambiguous resend")
			}
			if err = s.reserveDelivery(p.source(), p.SessionID, page.Revision, "next", "different"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestACPReconnectIdle(t *testing.T) {
	p, s := fixtureProfile(t, "reconnect")
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	chat, err := p.Link(ctx, p.SessionID, s)
	if err != nil {
		t.Fatal(err)
	}
	defer chat.Close()
	link := chat.(*reconnectLink)
	before := link.chat()
	for before == link.chat() {
		select {
		case <-chat.Events():
		case <-ctx.Done():
			t.Fatal("no reconnect")
		}
	}
	if page, err := chat.Page(ctx, ""); err != nil || len(page.Rows) != 2 {
		t.Fatal(page, err)
	}
}
func TestACPConfig(t *testing.T) {
	p, _ := fixtureProfile(t, "")
	path := filepath.Join(t.TempDir(), "profiles.json")
	write := func(profiles ...acpProfile) {
		raw, _ := json.Marshal(profiles)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(p, p)
	if _, err := ACPProviders(path); err == nil {
		t.Fatal("duplicate source")
	}
	other := p
	other.Name = "second"
	other.Cwd = t.TempDir()
	write(p, other)
	if providers, err := ACPProviders(path); err != nil || len(providers) != 2 {
		t.Fatal(err)
	}
	os.Chmod(path, 0644)
	if _, err := ACPProviders(path); err == nil {
		t.Fatal("public config")
	}
}

func TestACPTurnEcho(t *testing.T) {
	for _, tc := range []struct {
		name   string
		chunks []string
		want   string
	}{
		{"progress before user", []string{"Hello"}, ""},
		{"fragmented echo", []string{"He", "ll", "o"}, ""},
		{"different continuation", []string{"He", "lp"}, "Help"},
		{"second message", []string{"Hello", "Hello"}, "Hello"},
		{"longer message", []string{"He", "lloMore"}, "HelloMore"},
		{"shorter message", []string{"He"}, "He"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &acpChat{acpProfile: acpProfile{SessionID: "sample"}, phase: "live", prompt: "Hello", accepted: make(chan struct{}), events: make(chan struct{}, 1), page: ChatPage{Turn: "3"}}
			emit := func(kind, text string) {
				msg := fmt.Sprintf(`{"sessionId":"sample","update":{"sessionUpdate":%q,"content":{"type":"text","text":%q}}}`, kind, text)
				if err := c.update(json.RawMessage(msg)); err != nil {
					t.Fatal(err)
				}
			}
			emit("tool_call", "")
			emit("agent_message_chunk", "Hello")
			for _, text := range tc.chunks {
				emit("user_message_chunk", text)
			}
			if err := c.handle(acpMessage{ID: json.RawMessage("3"), Result: json.RawMessage(`{"stopReason":"end_turn"}`)}); err != nil {
				t.Fatal(err)
			}
			rows := c.page.Rows
			if len(rows) < 2 || rows[0].Role != "user" || rows[1].Role != "agent" || rows[0].Text != "Hello" || rows[1].Text != "Hello" {
				t.Fatal(rows)
			}
			if tc.want == "" && len(rows) != 2 || tc.want != "" && (len(rows) != 3 || rows[2].Text != tc.want) {
				t.Fatal(rows)
			}
			emit("user_message_chunk", "Hello")
			if len(c.page.Rows) != len(rows)+1 {
				t.Fatal("suppressed a later turn")
			}
		})
	}
}
