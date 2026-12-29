package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"guaita/herdr"
	"guaita/request"
)

type testProvider struct{ *testConversation }

func (p testProvider) List(context.Context) ([]request.ThreadInfo, error) {
	return []request.ThreadInfo{p.Metadata()}, nil
}
func (p testProvider) Link(_ context.Context, id string, _ *request.Store) (request.Conversation, error) {
	if id != p.Metadata().ID {
		return nil, request.ErrInvalid
	}
	return p.testConversation, nil
}

type testConversation struct {
	done    chan struct{}
	changes chan struct{}
	mu      sync.Mutex
	page    request.ChatPage
}

func (c *testConversation) Metadata() request.ThreadInfo {
	return request.ThreadInfo{ID: "first", Name: "Example", Features: []string{"send"}}
}
func (c *testConversation) Page(context.Context, string) (request.ChatPage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.page, nil
}
func (c *testConversation) Send(context.Context, string, string, string, string) (string, error) {
	return "", request.ErrInvalid
}
func (c *testConversation) Events() <-chan struct{} { return c.changes }
func (c *testConversation) Done() <-chan struct{}   { return c.done }
func (c *testConversation) Close() {
	select {
	case <-c.done:
	default:
		close(c.done)
	}
}

func TestChatLinkAndIncrementalHistory(t *testing.T) {
	c := &testConversation{done: make(chan struct{}), changes: make(chan struct{}, 1), page: request.ChatPage{Revision: "one", Rows: []request.ChatRow{{ID: "a", Role: "agent", Text: "Same"}}}}
	defer c.Close()
	s := New(Config{AdminToken: "admin", ChatProviders: map[string]request.ChatProvider{"demo": testProvider{c}}})
	routes := s.Routes()
	run := func(method, path, form string, admin bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(form))
		r.RemoteAddr = "127.0.0.1:8081"
		if admin {
			r.Header.Set("X-Guaita-Admin-Token", "admin")
		}
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		return w
	}
	if w := run("GET", "/api/chats?discover=1", "", false); w.Code == 200 || strings.Contains(w.Body.String(), "Example") {
		t.Fatal("unprivileged discovery")
	}
	if w := run("GET", "/api/chats", "", true); strings.Contains(w.Body.String(), "Example") {
		t.Fatal("implicit sharing")
	}
	result := run("POST", "/api/chats", "source=demo&id=first", true)
	var link struct{ Key string }
	if json.Unmarshal(result.Body.Bytes(), &link) != nil || link.Key == "" {
		t.Fatal(result.Code)
	}
	path := "/api/chats/" + link.Key
	var frame struct {
		Page    request.ChatPage
		Version string
		Keep    int
		Forms   []request.Request
	}
	read := func(query string) {
		w := run("GET", path+query, "", true)
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &frame) != nil {
			t.Fatal(w.Code)
		}
	}
	read("")
	if len(frame.Page.Rows) != 1 || frame.Page.Rows[0].ID != "a" {
		t.Fatal("missing initial row")
	}
	c.mu.Lock()
	c.page = request.ChatPage{Revision: "two", Rows: []request.ChatRow{{ID: "a", Role: "agent", Text: "Same"}, {ID: "b", Role: "user", Text: "Same"}}}
	c.mu.Unlock()
	c.changes <- struct{}{}
	read("?after=" + url.QueryEscape(frame.Version) + "&base=one")
	if frame.Keep != 1 || len(frame.Page.Rows) != 1 || frame.Page.Rows[0].ID != "b" {
		t.Fatal("incorrect delta")
	}
	read("")
	if len(frame.Page.Rows) != 2 || frame.Keep != 0 {
		t.Fatal("reconnect lost history")
	}
	s.requests.SetOnline("demo", true)
	for _, session := range []string{"first", "other"} {
		s.requests.Open(request.Request{ID: session, Source: "demo", Session: session, Questions: []request.Question{{ID: "choice", Text: "Choose", Options: []request.Option{{Label: "Yes", Value: "accept"}}}}}, nil)
	}
	read("?after=" + url.QueryEscape(frame.Version) + "&base=two")
	if len(frame.Forms) != 1 || frame.Forms[0].ID != "first" || frame.Forms[0].Questions[0].Options[0].Value != "accept" || frame.Keep != 2 {
		t.Fatal("wrong inline form or cross-chat disclosure")
	}
	s.requests.Resolve("first")
	read("?after=" + url.QueryEscape(frame.Version) + "&base=two")
	if len(frame.Forms) != 0 {
		t.Fatal("expired form retained")
	}
	if w := run("GET", "/chat", "", true); w.Code != 302 || w.Header().Get("Location") != "/?sessions=1" {
		t.Fatal("old chat link")
	}
	for _, route := range []string{"/", "/requests"} {
		body := run("GET", route, "", true).Body.String()
		if !strings.Contains(body, "function responseForms(") || strings.Contains(body, "/* response.") {
			t.Fatal("missing response controls", route)
		}
	}
	if run("POST", "/api/chats", "key="+link.Key, true).Code != http.StatusNoContent || run("GET", path, "", true).Code != 404 {
		t.Fatal("removed link still readable")
	}
}

func TestChatUsesWorkspaceControls(t *testing.T) {
	s := New(Config{ChatProviders: map[string]request.ChatProvider{"demo": testProvider{}}})
	for _, page := range []string{RenderMobileHTML(2), RenderAdminHTML(AdminPageData{})} {
		html := s.withRequestLink(page)
		if strings.Count(html, `id="linkedChat"`) != 1 || strings.Contains(html, `href="/chat"`) || strings.Count(html, `class="session-list"`) != 1 || !strings.Contains(html, "function mountChat(") {
			t.Fatal("one session workspace required")
		}
	}
	for _, page := range []string{chatHTML, requestsPage} {
		html := renderQuestionPage(page, "nonce")
		if strings.Contains(html, "%%") || strings.Contains(html, "/* workspace.css */") || !strings.Contains(html, themeCSS) {
			t.Fatal("missing or malformed workspace primitives")
		}
	}
}

func TestChatPaneIdentity(t *testing.T) {
	ref := herdr.NativeSession{Agent: "example", Kind: "id", Value: "original"}
	refs := map[string]herdr.NativeSession{"pane": ref}
	if matchingPane("Example", "original", refs) != "pane" || matchingPane("Other", "original", refs) != "" || matchingPane("Example", "inal", refs) != "" {
		t.Fatal("provider and full ID required")
	}
	refs["duplicate"] = ref
	if matchingPane("Example", "original", refs) != "" {
		t.Fatal("ambiguous identity")
	}
	delete(refs, "duplicate")
	ref.Kind = "path"
	refs["pane"] = ref
	if matchingPane("Example", "original", refs) != "" {
		t.Fatal("path cannot identify a conversation")
	}
}
