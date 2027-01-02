package server

import (
	"context"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"guaita/herdr"
	"guaita/request"
)

type pausedProvider struct{ wait, started chan struct{} }

func (p pausedProvider) List(ctx context.Context) ([]request.ThreadInfo, error) { return nil, nil }

func (p pausedProvider) Link(ctx context.Context, id string, _ *request.Store) (request.Conversation, error) {
	if p.wait != nil {
		close(p.started)
		select {
		case <-p.wait:
		case <-ctx.Done():
		}
	}
	return nil, request.ErrUnavailable
}

func changeFixtureLink(s *Server, source, id, key string) int {
	r := httptest.NewRequest("POST", "http://localhost/api/chats", nil)
	r.PostForm = url.Values{"source": {source}, "id": {id}, "key": {key}}
	w := httptest.NewRecorder()
	s.changeChat(w, r)
	return w.Code
}

func TestSlowProviderDoesNotBlockAnotherLink(t *testing.T) {
	p := pausedProvider{make(chan struct{}), make(chan struct{})}
	s := New(Config{ChatProviders: map[string]request.ChatProvider{"slow": p, "fast": pausedProvider{}}})
	done := make(chan int, 1)
	go func() { done <- changeFixtureLink(s, "slow", "demo", "") }()
	<-p.started
	unrelated := make(chan int, 1)
	go func() { unrelated <- changeFixtureLink(s, "fast", "other", "") }()
	_, _ = s.sessionChats(herdr.AgentStatus{})
	select {
	case status := <-unrelated:
		if status != 502 {
			t.Error("other link did not reach provider")
		}
	case <-time.After(time.Second):
		t.Error("other link blocked until slow link released")
	}
	close(p.wait)
	<-done
}

func TestRelinkAfterProviderExit(t *testing.T) {
	c := &testConversation{done: make(chan struct{}), changes: make(chan struct{})}
	c.Close()
	s := New(Config{ChatProviders: map[string]request.ChatProvider{"source": pausedProvider{}}})
	s.chats = map[string]*linkedChat{"gone": {key: "gone", source: "source", thread: c}}
	visible, _ := s.sessionChats(herdr.AgentStatus{})
	before := changeFixtureLink(s, "source", "first", "")
	r := httptest.NewRequest("GET", "http://localhost/api/chats", nil)
	r.RemoteAddr = "127.0.0.1:4123"
	w := httptest.NewRecorder()
	s.chatsAPI(w, r)
	after := changeFixtureLink(s, "source", "first", "")
	t.Logf("visible=%d before list=%d list=%d after list=%d", len(visible), before, w.Code, after)
	if len(visible) != 0 || before != 502 || before != after {
		t.Error("read changed relink outcome")
	}
}

func TestSelectionPerBrowserView(t *testing.T) {
	s := New(Config{})
	a := httptest.NewRequest("GET", "http://localhost/", nil)
	a.URL.RawQuery = "view=11111111111111111111111111111111"
	a.RemoteAddr = "127.0.0.1:50001"
	b := httptest.NewRequest("GET", "http://localhost/", nil)
	b.URL.RawQuery = "view=22222222222222222222222222222222"
	b.RemoteAddr = "127.0.0.1:50002"
	m := httptest.NewRequest("GET", "http://localhost/", nil)
	m.URL.RawQuery = a.URL.RawQuery
	m.RemoteAddr = "192.0.2.1:50003"
	s.selectPane(a, "one")
	s.selectPane(m, "mobile")
	s.selectPane(b, "two")
	t.Logf("a=%s b=%s mobile=%s", s.preferredPane(a), s.preferredPane(b), s.preferredPane(m))
	if s.preferredPane(a) != "one" || s.preferredPane(b) != "two" {
		t.Error("second desktop window moves first")
	}
	if s.preferredPane(m) != "mobile" {
		t.Error("phone moved")
	}
}

func TestDeliveryRequiresUniqueLiveGrant(t *testing.T) {
	s := New(Config{RequestSources: []string{"demo"}})
	c := &testConversation{done: make(chan struct{})}
	chat := &linkedChat{thread: c, source: "demo", healthy: true, current: request.ChatPage{Revision: "revision"}}
	s.chats = map[string]*linkedChat{"key": chat}
	check := func(want bool) {
		t.Helper()
		got := s.linkedDelivery("demo", "first")
		if (got != nil) != want || got != nil && (got.Key != "key" || got.Revision != "revision") {
			t.Fatal("incorrect delivery grant")
		}
	}
	check(true)
	if s.linkedDelivery("other", "first") != nil || s.linkedDelivery("demo", "different") != nil {
		t.Fatal("provider or thread mismatch")
	}
	s.chats["duplicate"] = chat
	check(false)
	delete(s.chats, "duplicate")
	chat.healthy = false
	check(false)
	chat.healthy = true
	chat.current.Turn = "busy"
	check(false)
	chat.current.Turn = ""
	s.requests.SetOnline("demo", true)
	s.requests.Open(request.Request{ID: "ask", Source: "demo", Session: "first", Questions: []request.Question{{Text: "Example?"}}}, nil)
	check(false)
	s.requests.Resolve("ask")
	check(true)
	c.Close()
	check(false)
}

type workspaceFixture struct{ *testConversation }

func (w workspaceFixture) WorkspacePane() (string, string, string) {
	return "pane", "original", "sample"
}

func TestWorkspaceChatRevalidatesItsTerminal(t *testing.T) {
	c := workspaceFixture{&testConversation{done: make(chan struct{})}}
	s := New(Config{ChatProviders: map[string]request.ChatProvider{"Managed": testProvider{c.testConversation}}})
	s.chats = map[string]*linkedChat{"key": {thread: c, source: "Managed", healthy: true}}
	st := herdr.AgentStatus{PaneID: "pane", TerminalID: "original", Panes: []herdr.PaneSummary{{PaneID: "pane", TerminalID: "original", Agent: "sample", Backend: "herdr"}}}
	s.statusProvider = func() (herdr.AgentStatus, error) { return st, nil }
	chats, _ := s.sessionChats(st)
	if len(chats) != 1 || chats[0].Pane != "pane" || !s.workspaceWritable(t.Context(), c) {
		t.Fatal("valid session detached")
	}
	st.Panes[0].Waiting = true
	if s.workspaceWritable(t.Context(), c) {
		t.Fatal("bypassed active question")
	}
	st.Panes[0].Waiting = false
	st.Panes[0].CaptureMissing = true
	if s.workspaceWritable(t.Context(), c) {
		t.Fatal("blind delivery")
	}
	st.Panes[0].CaptureMissing = false
	st.Panes[0].Agent = "different"
	if s.workspaceWritable(t.Context(), c) {
		t.Fatal("changed agent")
	}
	st.Panes[0].Agent = "sample"
	st.Panes[0].TerminalID = "replacement"
	st.TerminalID = "replacement"
	chats, _ = s.sessionChats(st)
	if len(chats) != 0 || s.workspaceWritable(t.Context(), c) {
		t.Fatal("reused pane inherited a link")
	}
}

func TestOnlyVerifiedHistoryGroupsWithTerminal(t *testing.T) {
	st := herdr.AgentStatus{PaneID: "p", TerminalID: "t", CodexActivity: true}
	st.Panes = []herdr.PaneSummary{{PaneID: "p", TerminalID: "t", Agent: "codex"}}
	key := herdr.ActivitySessionID(st)
	s := New(Config{RequestSources: []string{request.Codex}, HistoryLinks: map[string]string{key: "first"}})
	c := &testConversation{done: make(chan struct{})}
	defer c.Close()
	s.chats = map[string]*linkedChat{"link": {source: request.Codex, thread: c, healthy: true}}
	check := func(want string) {
		t.Helper()
		rows, _ := s.sessionChats(st)
		if len(rows) != 1 || rows[0].HistoryPane != want || rows[0].Pane != "" {
			t.Fatal("incorrect navigation or terminal binding")
		}
	}
	check("")
	s.archives.resolve(key, localTranscript{&s.historyReader, "first"})
	check("p")
	st.Panes[0].TerminalID = "replacement"
	check("")
	st.Panes[0].TerminalID = "t"
	st.NativeSession = herdr.NativeSession{Agent: "codex", Kind: "id", Value: "second"}
	check("")
}
