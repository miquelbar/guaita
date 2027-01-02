package request

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"guaita/internal/questionreply"
)

func fixtureSocket(t *testing.T, h http.Handler) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "chat-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "fixture.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv := http.Server{Handler: h}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return path
}

func TestIndependentBridge(t *testing.T) {
	var writes atomic.Int32
	path := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/sessions":
			fmt.Fprint(w, `[{"id":"a","features":["send"],"models":["fast"]},{"id":"b"}]`)
		case "/v1/history":
			fmt.Fprint(w, `{"session":"a","revision":"r1","rows":[{"id":"1","text":"Same","role":"user"},{"id":"2","text":"Same","role":"agent"}]}`)
		case "/v1/send":
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			if body["session"] != "a" || body["model"] != "fast" {
				t.Error("wrong target")
			}
			writes.Add(1)
			fmt.Fprint(w, `{"session":"a","nonce":"xyz","receipt":"ok"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	ctx := t.Context()
	a, err := BridgeProvider(path).Link(ctx, "a", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := BridgeProvider(path).Link(ctx, "b", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := b.Page(ctx, ""); err == nil {
		t.Fatal("wrong session returned")
	}
	page, err := a.Page(ctx, "")
	if err != nil || len(page.Rows) != 2 || page.Rows[0].Role == page.Rows[1].Role {
		t.Fatal("lost distinct messages")
	}
	if _, err := a.Send(ctx, "r0", "abc", "text", "fast"); err == nil {
		t.Fatal("stale send")
	}
	if _, err := a.Send(ctx, "r1", "abc", "text", "unknown"); err == nil {
		t.Fatal("unsupported model")
	}
	if receipt, err := a.Send(ctx, "r1", "xyz", "text", "fast"); err != nil || receipt != "ok" {
		t.Fatal(err)
	}
	if _, err := a.Send(ctx, "r1", "xyz", "text", "fast"); err == nil || writes.Load() != 1 {
		t.Fatal("repeat")
	}
}

func TestOpenCodeChatScope(t *testing.T) {
	var writes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("directory") != "/demo" {
			t.Error("lost workspace")
		}
		switch r.URL.Path {
		case "/session":
			fmt.Fprint(w, `[{"id":"one","title":"Example"}]`)
		case "/provider":
			fmt.Fprint(w, `{"connected":["fixture"],"all":[{"id":"fixture","models":{"quick":{}}}]}`)
		case "/session/one/message":
			fmt.Fprint(w, `[{"info":{"sessionID":"one","id":"a","role":"assistant"},"parts":[{"type":"text","text":"Visible"},{"type":"text","text":"Skip","synthetic":true}]}]`)
		case "/session/one/prompt_async":
			writes.Add(1)
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	ctx := t.Context()
	c, err := OpenCodeChat(u, "/demo", "").Link(ctx, "one", NewStore(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err := c.Page(ctx, "")
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Text != "Visible" || p.Rows[0].Role != "agent" {
		t.Fatal(p, err)
	}
	if id, err := c.Send(ctx, p.Revision, "one", "draft", "fixture/quick"); err != nil || id != "" {
		t.Fatal("transport success was promoted to confirmed")
	}
	if _, err := c.Send(ctx, p.Revision, "two", "draft", ""); err == nil || writes.Load() != 1 {
		t.Fatal("duplicate send")
	}
}

func TestLocalThreadAsyncDelivery(t *testing.T) {
	var writes atomic.Int32
	socket := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			var m rpcMessage
			if conn.ReadJSON(&m) != nil {
				return
			}
			if len(m.ID) == 0 {
				continue
			}
			result := "{}"
			switch m.Method {
			case "thread/loaded/list":
				result = `{"data":["demo"]}`
			case "thread/resume":
				result = `{"thread":{"id":"demo"}}`
			case "thread/turns/list":
				result = `{"data":[{"id":"turn-1","status":"inProgress","items":[{"id":"item","type":"agentMessage","delivery":"async","text":"Color?","questions":[{"title":"Color?"}]}]}]}`
				if writes.Load() > 0 {
					answer, _ := json.Marshal("<send_user_message_question_reply>" + `[{"answer":"blue","question":"Which color?","questionItemId":"[\"request_user_input_async\",\"item\",0]"}]` + "</send_user_message_question_reply>")
					result = fmt.Sprintf(`{"data":[{"id":"turn-1","status":"inProgress","items":[{"id":"item","type":"agentMessage","delivery":"async","questions":[{"title":"Color?"}]},{"id":"reply","type":"userMessage","content":[{"type":"text","text":%s}]}]}]}`, answer)
				}
			case "turn/steer":
				var p struct {
					ThreadID, ExpectedTurnID string
					Input                    []struct{ Text string }
				}
				json.Unmarshal(m.Params, &p)
				if p.ThreadID != "demo" || p.ExpectedTurnID != "turn-1" || len(p.Input) != 1 || p.Input[0].Text != "<send_user_message_question_reply>\n"+`[{"answer":"blue","question":"Color?","questionItemId":"[\"request_user_input_async\",\"item\",0]"}]`+"\n</send_user_message_question_reply>" {
					t.Error("wrong destination or question")
				}
				writes.Add(1)
				result = `{"turnId":"turn-1"}`
			}
			if conn.WriteJSON(map[string]any{"id": m.ID, "result": json.RawMessage(result)}) != nil {
				return
			}
		}
	}))
	ctx := context.Background()
	store := NewStore([]string{Codex}, nil)
	store.SetOnline(Codex, true)
	c, err := LinkThread(ctx, socket, "demo", store)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Page(ctx, ""); err != nil {
		t.Fatal(err)
	}
	snap, _ := store.Watch()
	if len(snap.Requests) != 1 {
		t.Fatal("missing async request")
	}
	id := snap.Requests[0].ID
	if err := store.Submit(ctx, id, Answers{"0": {"blue"}}); err != nil {
		t.Fatal(err)
	}
	c.Page(ctx, "")
	if store.HasSession(Codex, "demo") || writes.Load() != 1 {
		t.Fatal("replayed request")
	}
	c.Close()
	<-c.Done()
	relinked, err := LinkThread(ctx, socket, "demo", store)
	if err != nil {
		t.Fatal(err)
	}
	defer relinked.Close()
	page, err := relinked.Page(ctx, "")
	if err != nil || len(page.Rows) != 2 || page.Rows[0].QuestionState != "answered" || store.HasSession(Codex, "demo") || writes.Load() != 1 {
		t.Fatal("relink reopened an answered request or submitted a second answer")
	}
}

func TestPartialFormKeepsOriginalIndices(t *testing.T) {
	var partial atomic.Bool
	var writes atomic.Int32
	socket := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			var m rpcMessage
			if conn.ReadJSON(&m) != nil {
				return
			}
			if len(m.ID) == 0 {
				continue
			}
			result := "{}"
			switch m.Method {
			case "thread/loaded/list":
				result = `{"data":["demo"]}`
			case "thread/resume":
				result = `{"thread":{"id":"demo"}}`
			case "thread/turns/list":
				extra := ""
				if partial.Load() {
					reply, _ := json.Marshal(`<send_user_message_question_reply>[{"answer":"orange","question":"Color?","questionItemId":"[\"request_user_input_async\",\"item\",0]"}]</send_user_message_question_reply>`)
					extra = fmt.Sprintf(`,{"type":"userMessage","id":"a","content":[{"type":"text","text":%s}]}`, reply)
				}
				result = fmt.Sprintf(`{"data":[{"id":"turn","status":"inProgress","items":[{"id":"item","type":"agentMessage","delivery":"async","questions":[{"title":"Color?"},{"title":"Season?"}]}%s]}]}`, extra)
			case "turn/steer":
				writes.Add(1)
				var p struct{ Input []struct{ Text string } }
				if json.Unmarshal(m.Params, &p) != nil || len(p.Input) != 1 {
					t.Error("missing input")
					return
				}
				replies := questionreply.Parse(p.Input[0].Text)
				if len(replies) != 1 || replies[0].QuestionItemID != `["request_user_input_async","item",1]` || replies[0].Answer != "winter" {
					t.Error("replayed or renumbered a field")
				}
				result = `{"turnId":"turn"}`
			}
			if conn.WriteJSON(map[string]any{"id": m.ID, "result": json.RawMessage(result)}) != nil {
				return
			}
		}
	}))
	ctx := t.Context()
	s := NewStore([]string{Codex}, nil)
	s.SetOnline(Codex, true)
	c, err := LinkThread(ctx, socket, "demo", s)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	current := func() Request {
		if _, err := c.Page(ctx, ""); err != nil {
			t.Fatal(err)
		}
		_, forms, _ := s.ChatQuestions(Codex, "demo")
		if len(forms) != 1 {
			t.Fatal("expected exactly one form")
		}
		return forms[0]
	}
	old := current()
	partial.Store(true)
	next := current()
	if old.ID == next.ID || len(next.Questions) != 1 || next.Questions[0].ID != "1" {
		t.Fatal("obsolete form or wrong field")
	}
	if s.Submit(ctx, old.ID, Answers{"0": {"orange"}, "1": {"winter"}}) != ErrUnavailable {
		t.Fatal("stale form accepted")
	}
	if err = s.Submit(ctx, next.ID, Answers{"1": {"winter"}}); err != nil || writes.Load() != 1 || s.HasSession(Codex, "demo") {
		t.Fatal("partial completion failed", err)
	}
}

func TestDaemonTransportRecovery(t *testing.T) {
	var sessions, writes atomic.Int32
	socket := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		n := sessions.Add(1)
		for {
			var m rpcMessage
			if conn.ReadJSON(&m) != nil {
				return
			}
			if len(m.ID) == 0 {
				continue
			}
			result := "{}"
			switch m.Method {
			case "thread/loaded/list":
				result = `{"data":["demo"]}`
			case "thread/resume":
				result = `{"thread":{"id":"demo"}}`
			case "thread/turns/list":
				result = `{"data":[]}`
			case "turn/start", "turn/steer":
				writes.Add(1)
			}
			if conn.WriteJSON(map[string]any{"id": m.ID, "result": json.RawMessage(result)}) != nil {
				return
			}
			if m.Method == "thread/turns/list" {
				if n == 2 {
					conn.WriteJSON(map[string]any{"method": "thread/closed", "params": map[string]string{"threadId": "demo"}})
				}
				return
			}
		}
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	link, err := CodexDaemon(socket).Link(ctx, "demo", NewStore([]string{Codex}, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer link.Close()
	for i := range 2 {
		for {
			if _, err := link.Page(ctx, ""); err == nil {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal("no recovery", i)
			case <-link.Events():
			}
		}
	}
	select {
	case <-link.Done():
	case <-ctx.Done():
		t.Fatal("ignored explicit close")
	}
	if sessions.Load() != 2 || writes.Load() != 0 {
		t.Fatal(sessions.Load(), writes.Load())
	}
}

func TestHistoryCandidatesUseReadOnlyDaemonMethods(t *testing.T) {
	socket := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		for {
			var m rpcMessage
			if c.ReadJSON(&m) != nil {
				return
			}
			result := "{}"
			switch m.Method {
			case "initialize":
			case "initialized":
				continue
			case "thread/loaded/list":
				result = `{"data":["demo","child"]}`
			case "thread/read":
				result = `{"thread":{"id":"demo","cwd":"/sample","name":"Report","originator":"codex-tui"}}`
				if strings.Contains(string(m.Params), "child") {
					result = `{"thread":{"id":"child","parentThreadId":"demo"}}`
				}
			default:
				t.Errorf("unexpected subscription or write %s", m.Method)
				return
			}
			c.WriteJSON(map[string]any{"id": m.ID, "result": json.RawMessage(result)})
		}
	}))
	rows, err := CodexDaemon(socket).HistoryCandidates(t.Context())
	if err != nil || len(rows) != 1 || rows[0].ID != "demo" || rows[0].Cwd != "/sample" || rows[0].Name != "Report" || rows[0].Originator != "codex-tui" {
		t.Fatal(rows, err)
	}
}
