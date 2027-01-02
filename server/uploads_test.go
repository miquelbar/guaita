package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"guaita/herdr"
)

func TestAttachmentDelivery(t *testing.T) {
	s := New(Config{})
	state := herdr.AgentStatus{PaneID: "p", TerminalID: "t", Panes: []herdr.PaneSummary{{PaneID: "p", Agent: "codex", Backend: "herdr"}}}
	s.statusProvider = func() (herdr.AgentStatus, error) { return state, nil }
	session := s.activityReader.Snapshot(state).Session
	prompts := make(chan string, 1)
	s.messageSender = func(_ context.Context, _ herdr.AgentStatus, text string) error { prompts <- text; return nil }
	server := httptest.NewServer(s.Routes())
	defer server.Close()
	endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/chat/files"
	if c, r, err := websocket.DefaultDialer.Dial(endpoint, http.Header{"Origin": {"https://example.invalid"}}); err == nil || r.StatusCode != 403 {
		if c != nil {
			c.Close()
		}
		t.Fatal("origin accepted")
	}
	req := httptest.NewRequest("GET", "http://localhost/api/chat/files", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	rec := httptest.NewRecorder()
	s.Routes().ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatal("unauthorized connection accepted")
	}
	dial := func() *websocket.Conn {
		for i := 0; i < 100 && s.attachmentBusy.Load(); i++ {
			time.Sleep(time.Millisecond)
		}

		c, _, err := websocket.DefaultDialer.Dial(endpoint, http.Header{"Origin": {server.URL}})
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		return c
	}
	offer := func(c *websocket.Conn, target string, size int) {
		if err := c.WriteJSON(map[string]any{"pane": "p", "session": target, "text": "Review", "files": []any{map[string]any{"ext": "png", "size": size}, map[string]any{"ext": "pdf", "size": 8}}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []struct {
		target string
		size   int
	}{{"old", 12}, {session, 26 << 20}} {
		c := dial()
		offer(c, bad.target, bad.size)
		var reply struct{ Status int }
		if err := c.ReadJSON(&reply); err != nil || reply.Status < 400 {
			t.Fatalf("invalid offer accepted: %v", err)
		}
		c.Close()
		if len(prompts) != 0 {
			t.Fatal("sent invalid offer")
		}
	}
	c := dial()
	defer c.Close()
	offer(c, session, 70000)
	var reply struct {
		Status int
		Text   string
	}
	if err := c.ReadJSON(&reply); err != nil || reply.Status != 200 {
		t.Fatalf("offer: %v %+v", err, reply)
	}
	prompt := <-prompts
	path := regexp.MustCompile("/tmp/guaita-[a-zA-Z0-9]+/relay").FindString(prompt)
	if path == "" || reply.Text != prompt || !strings.Contains(prompt, "/1.png") || !strings.Contains(prompt, "/2.pdf") {
		t.Fatal("invalid instructions")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		t.Fatal("missing socket")
	}
	prefix := regexp.MustCompile("/[a-f0-9]{32}/").FindString(prompt)
	if prefix == "" {
		t.Fatal("missing single-use path")
	}
	if second, r, err := websocket.DefaultDialer.Dial(endpoint, nil); err == nil || r.StatusCode != 429 {
		if second != nil {
			second.Close()
		}
		t.Fatal("parallel upload accepted")
	}
	client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return net.Dial("unix", path) }}}
	denied, err := client.Get("http://localhost/1.png")
	if err != nil || denied.StatusCode != 404 {
		t.Fatal("unscoped read accepted")
	}
	denied.Body.Close()
	for _, item := range []struct {
		name string
		size int
	}{{"1.png", 70000}, {"1.png", 0}, {"2.pdf", 8}} {
		done := make(chan bool, 1)
		go func() {
			resp, err := client.Get("http://localhost" + prefix + item.name)
			if err != nil {
				done <- false
				return
			}
			defer resp.Body.Close()
			data, err := io.ReadAll(resp.Body)
			done <- err == nil && ((item.size == 0 && resp.StatusCode == 404) || (item.size > 0 && string(data) == strings.Repeat("x", item.size)))
		}()
		for remaining := item.size; remaining > 0; {
			var request struct{ Length int }
			if err := c.ReadJSON(&request); err != nil || request.Length < 1 || request.Length > min(65536, remaining) {
				t.Fatalf("invalid pull: %v", err)
			}
			if err := c.WriteMessage(websocket.BinaryMessage, []byte(strings.Repeat("x", request.Length))); err != nil {
				t.Fatal(err)
			}
			remaining -= request.Length
		}
		if !<-done {
			t.Fatal("delivery or replay check failed")
		}
	}
	var finish struct{ Done bool }
	if err := c.ReadJSON(&finish); err != nil || !finish.Done {
		t.Fatal("missing completion")
	}
	c.ReadMessage()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("socket still open")
	}

	interrupted := dial()
	offer(interrupted, session, 70000)
	if err := interrupted.ReadJSON(&reply); err != nil || reply.Status != 200 {
		t.Fatal("second transfer unavailable")
	}
	path = regexp.MustCompile("/tmp/guaita-[a-zA-Z0-9]+/relay").FindString(<-prompts)
	prefix = regexp.MustCompile("/[a-f0-9]{32}/").FindString(reply.Text)
	stopped := make(chan bool, 1)
	go func() {
		resp, err := client.Get("http://localhost" + prefix + "1.png")
		if err != nil {
			stopped <- false
			return
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		stopped <- err != nil && len(data) == 65536
	}()
	for i := 0; i < 2; i++ {
		var pull struct{ Length int }
		if err := interrupted.ReadJSON(&pull); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			interrupted.WriteMessage(websocket.BinaryMessage, make([]byte, pull.Length))
		}
	}
	interrupted.Close()
	if !<-stopped {
		t.Fatal("incomplete stream did not fail closed")
	}
	for i := 0; i < 100 && s.attachmentBusy.Load(); i++ {
		time.Sleep(time.Millisecond)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("canceled socket still open")
	}
}

func TestAttachmentControlInsideComposer(t *testing.T) {
	for _, page := range []string{RenderMobileHTML(7), RenderAdminHTML(AdminPageData{})} {
		_, tail, found := strings.Cut(page, `aria-label="Attach files"`)
		composer, _, closed := strings.Cut(tail, "</form>")
		if !found || !closed || !strings.Contains(composer, `aria-label="Message to agent"`) || !strings.Contains(composer, `class="session-mic"`) {
			t.Fatal("attachment control must precede the draft and microphone in the same form")
		}
	}
}
