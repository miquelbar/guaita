package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"guaita/herdr"
	"guaita/request"
)

func TestRequestInboxUsesExistingAccessControl(t *testing.T) {
	server := New(Config{AdminToken: "fixture-admin-token", RequestSources: []string{"fixture"}})
	store := server.RequestStore()
	store.SetOnline("fixture", true)
	store.Open(request.Request{
		ID: "fixture-id", Source: "fixture", Session: "fixture-session", Questions: []request.Question{
			{ID: "1", Text: "Fictional question", Custom: true},
		},
	}, func(context.Context, request.Answers) error { return nil })
	handler := server.Routes()
	run := func(method, path, token, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://localhost:8085"+path, strings.NewReader(`{"1":["fictional response"]}`))
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("X-Guaita-Admin-Token", token)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		return out
	}
	if got := run("GET", "/api/requests", "", ""); got.Code != 401 || strings.Contains(got.Body.String(), "Fictional") {
		t.Fatalf("unauthorized response: %d %s", got.Code, got.Body)
	}
	if got := run("GET", "/api/requests", "fixture-admin-token", ""); got.Code != 200 || !strings.Contains(got.Body.String(), "Fictional question") {
		t.Fatalf("authenticated response: %d %s", got.Code, got.Body)
	}
	path := "/api/requests/fixture-id/reply"
	if got := run("POST", path, "fixture-admin-token", "http://example.test"); got.Code != 403 {
		t.Fatalf("cross-origin response: %d %s", got.Code, got.Body)
	}
	if got := run("POST", path, "fixture-admin-token", "http://localhost:8085"); got.Code != 202 {
		t.Fatalf("first response: %d %s", got.Code, got.Body)
	}
	if got := run("POST", path, "fixture-admin-token", "http://localhost:8085"); got.Code != 409 {
		t.Fatalf("replayed response: %d %s", got.Code, got.Body)
	}
}

func TestNativeInboxOwnsInputBeforeTerminalRenders(t *testing.T) {
	srv := New(Config{RequestSources: []string{request.Codex}})
	srv.requests.SetOnline(request.Codex, true)
	srv.requests.Open(request.Request{ID: "q", Source: request.Codex, Session: "thread-a"}, nil)
	state := herdr.AgentStatus{PaneID: "p", TerminalID: "t", NativeSession: herdr.NativeSession{Agent: "codex", Kind: "id", Value: "thread-a"}}
	srv.statusProvider = func() (herdr.AgentStatus, error) { return state, nil }
	for _, terminal := range []bool{false, true} {
		state.Waiting = terminal
		state.PromptType = herdr.PromptCodexReply
		st, _, _, _ := srv.pollStatus()
		snap := srv.sessionSnapshot(st, "")
		if snap.PendingRequests != 1 || !snap.NativeRequest || !snap.Waiting || snap.QuestionID != "" || snap.PromptType != herdr.PromptTerminalReview || snap.Interaction == nil || snap.Interaction.Input != "review" {
			t.Fatal("native request has no owner or duplicate controls")
		}
		if err := srv.sendTerminalKey(t.Context(), "p", snap.AttachmentSession, snap.Interaction.ID, "enter"); err != herdr.ErrQuestionChanged {
			t.Fatal("terminal accepted inbox response")
		}
	}
	state.NativeSession.Value = "thread-b"
	other, _, _, _ := srv.pollStatus()
	if other.NativeRequest || other.Interaction() != herdr.InteractionReply {
		t.Fatal("inbox captured a different thread")
	}
	srv.requests.Resolve("q")
	if _, pending := srv.sessionChats(other); pending != 0 {
		t.Fatal("closed request still counted")
	}
	for _, page := range []string{RenderMobileHTML(2), RenderAdminHTML(AdminPageData{})} {
		html := srv.withRequestLink(page)
		if strings.Count(html, `id="pendingCount"`) != 1 || !strings.Contains(html, `id="inbox" class="sidebar-action"`) {
			t.Fatal("missing sidebar inbox")
		}
	}
}

func TestIndependentPaneSelection(t *testing.T) {
	s := New(Config{})
	admin := httptest.NewRequest("GET", "http://localhost/", nil)
	admin.RemoteAddr = "127.0.0.1:50000"
	mobile := httptest.NewRequest("GET", "http://localhost/", nil)
	mobile.RemoteAddr = "192.0.2.3:50000"
	s.selectPane(admin, "desktop")
	s.selectPane(mobile, "phone")
	if s.preferredPane(admin) != "desktop" || s.preferredPane(mobile) != "phone" {
		t.Fatal("device selection leaked")
	}
	if err := s.SetToken("another-pairing"); err != nil {
		t.Fatal(err)
	}
	if s.preferredPane(admin) != "desktop" || s.preferredPane(mobile) != "" {
		t.Fatal("pairing reset kept remote selection or cleared local selection")
	}
}

func TestCombinedAnswerByteLimit(t *testing.T) {
	for _, tc := range []struct {
		text           string
		fields, status int
	}{{"a", 6, 202}, {"界", 6, 202}, {"界", 23, 413}} {
		s := New(Config{RequestSources: []string{"demo"}})
		s.requests.SetOnline("demo", true)
		req := request.Request{Source: "demo", Session: "one", ID: "q"}
		ans := request.Answers{}
		for i := 0; i < tc.fields; i++ {
			key := fmt.Sprint(i)
			req.Questions = append(req.Questions, request.Question{ID: key, Text: "Example", Custom: true})
			ans[key] = []string{strings.Repeat(tc.text, 8000)}
		}
		s.requests.Open(req, func(context.Context, request.Answers) error { return nil })
		encoded, _ := json.Marshal(ans)
		r := httptest.NewRequest("POST", "http://localhost/api/requests/q/reply", bytes.NewReader(encoded))
		r.RemoteAddr = "127.0.0.1:8081"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.Routes().ServeHTTP(w, r)

		if w.Code != tc.status {
			t.Errorf("body %d bytes: status %d, want %d", len(encoded), w.Code, tc.status)
		}
	}
}
func TestUnconfirmedReplyDoesNotBlockHistory(t *testing.T) {
	s := New(Config{RequestSources: []string{request.Codex}})
	s.requests.SetOnline(request.Codex, true)
	s.requests.Open(request.Request{ID: "ask", Session: "first", Source: request.Codex, Questions: []request.Question{{ID: "q", Text: "Example", Custom: true}}}, func(context.Context, request.Answers) error { return request.ErrUnknownDelivery })
	if s.requests.Submit(context.Background(), "ask", request.Answers{"q": {"blue"}}) == nil {
		t.Fatal("setup")
	}
	c := &testConversation{done: make(chan struct{})}
	defer c.Close()
	s.chats = map[string]*linkedChat{"test": {source: request.Codex, thread: c, healthy: true, current: request.ChatPage{Revision: "one"}}}
	_, forms, _ := s.requests.ChatQuestions(request.Codex, "first")
	items := s.inboxBySession()(herdr.NativeSession{Agent: "codex", Kind: "id", Value: "first"})
	st := herdr.AgentStatus{TerminalID: "t", PaneID: "p", CodexActivity: true}
	s.cfg.HistoryLinks = map[string]string{herdr.ActivitySessionID(st): "first"}
	activity := &herdr.ActivitySnapshot{Recovered: true, Session: request.ID("history", "first")}
	route := s.historyDelivery(&st, activity, nil)
	if st.Waiting || st.NativeRequest || route == nil || len(forms) != 0 || len(items) != 0 {
		t.Fatal("ambiguous response still requests interaction")
	}
	if s.requests.Submit(t.Context(), "ask", request.Answers{"q": {"another"}}) != request.ErrUnavailable {
		t.Fatal("replayed answer")
	}
	s.requests.SetOnline(request.Codex, false)
	if len(s.inboxBySession()(herdr.NativeSession{Agent: "codex", Kind: "id", Value: "first"})) != 0 {
		t.Fatal("stale question resurfaced on disconnect")
	}
}

func TestPermissionPriorityIsScopedAndClears(t *testing.T) {
	s := New(Config{RequestSources: []string{request.Codex}})
	s.requests.SetOnline(request.Codex, true)
	c := &testConversation{done: make(chan struct{})}
	defer c.Close()
	s.chats = map[string]*linkedChat{"test": {source: request.Codex, thread: c, healthy: true}}
	s.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{PaneID: "one", TerminalID: "t", NativeSession: herdr.NativeSession{Agent: "codex", Kind: "id", Value: "first"}, Panes: []herdr.PaneSummary{{PaneID: "one", TerminalID: "t"}}}, nil
	}
	s.requests.Open(request.Request{ID: "a", Source: request.Codex, Session: "first"}, nil)
	s.requests.Open(request.Request{ID: "z", Source: request.Codex, Session: "first", Permission: true}, nil)
	s.requests.Open(request.Request{ID: "y", Source: request.Codex, Session: "other", Permission: true}, nil)
	snapshot, _ := s.requests.Watch()
	if snapshot.Requests[2].ID != "a" {
		t.Fatal("permission ranked below a question")
	}
	for i, want := range []string{"permission", "question", ""} {
		st, _, _, _ := s.pollStatus()
		chats, _ := s.sessionChats(st)
		if len(chats) != 1 || chats[0].Permission != (i == 0) || st.Panes[0].Decision != want {
			t.Fatal("stale or unrelated request", i)
		}
		s.requests.Resolve([]string{"z", "a", "y"}[i])
	}
}
