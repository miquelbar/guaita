package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"guaita/herdr"
	"guaita/request"
)

func TestUnboundScreensNeverCreateMessages(t *testing.T) {
	srv := New(Config{})
	status := herdr.AgentStatus{PaneID: "one", TerminalID: "one", CodexActivity: true}
	for _, frame := range []string{"› New request\n• Ready.", "• Ready.\n› Other request", "  Working (2s)", ""} {
		status.Output = frame
		snap := srv.sessionSnapshot(status, "")
		if snap.Output != frame || snap.Archive != nil || snap.Activity == nil || snap.Activity.Messages != nil {
			t.Fatal("terminal content crossed into chat")
		}
	}
}

func TestCodexActivityFallsBackWhileSessionReferenceIsStale(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	base := filepath.Join(home, "sessions", "2026", "04", "10")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(id, text string) {
		t.Helper()
		file := filepath.Join(base, "rollout-fixture-"+id+".jsonl")
		content := fmt.Sprintf(`{"timestamp":"2026-04-10T12:00:00Z","type":"event_msg","payload":{"type":"agent_message","message":%q}}`, text)
		if err := os.WriteFile(file, []byte(content+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const intro = "I checked the `example` configuration."
	const oldText = intro + " The previous test failed."
	const newText = intro + " The new test passed."
	const currentScreen = "• I checked the example configuration.\n  The new test passed.\n\n  GPT-6.2 · main"
	write("previous-thread", oldText)
	write("current-thread", newText)

	srv := New(Config{})
	status := herdr.AgentStatus{PaneID: "fixture-pane", TerminalID: "fixture-terminal", CodexActivity: true,
		NativeSession: herdr.NativeSession{Agent: "codex", Kind: "id", Value: "previous-thread"}}
	status.Output = "• I checked the example configuration.\n  The previous test failed.\n\n• Ran the fixture checks\n  └ Done."
	got := srv.activitySnapshot(status)
	if got == nil || got.Messages == nil || (*got.Messages)[0].Text != oldText {
		t.Fatalf("the matching native conversation was not used: %+v", got)
	}

	status.Output = currentScreen
	fallback := srv.activitySnapshot(status)
	if fallback == nil || fallback.Messages != nil || fallback.Session == got.Session ||
		fallback.Terminal != got.Terminal {
		t.Fatalf("a stale reference hid the new conversation: %+v", fallback)
	}

	status.Output = "  Working (2s)"
	unavailable := srv.activitySnapshot(status)
	if unavailable == nil || unavailable.Session != fallback.Session || unavailable.Messages != nil {
		t.Fatalf("a redraw brought back the stale transcript: %+v", unavailable)
	}

	status.NativeSession.Value = "current-thread"
	status.Output = currentScreen
	recovered := srv.activitySnapshot(status)
	if recovered == nil || recovered.Messages == nil || (*recovered.Messages)[0].Text != newText ||
		recovered.Terminal != fallback.Terminal {
		t.Fatalf("the current native conversation did not replace the fallback: %+v", recovered)
	}
}

func TestScopedHistoryRestoresAbbreviatedUserText(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	base := filepath.Join(home, "sessions", "2026", "01", "01")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("All original paragraphs must survive.\n", 270)
	reply := "The final report has been generated."
	var data strings.Builder
	for i, m := range []struct{ role, text string }{{"user", "Previous question"}, {"agent", "Previous reply"}, {"user", long}, {"agent", reply}} {
		fmt.Fprintf(&data, `{"timestamp":"2026-01-01T10:00:0%dZ","type":"event_msg","payload":{"type":"%s_message","message":%q}}`+"\n", i, m.role, m.text)
	}
	if err := os.WriteFile(filepath.Join(base, "rollout-demo-first.jsonl"), []byte(data.String()), 0600); err != nil {
		t.Fatal(err)
	}
	status := herdr.AgentStatus{PaneID: "one", TerminalID: "original", CodexActivity: true, Output: "› " + long[:35] + "…\n\n• " + reply}
	key := herdr.ActivitySessionID(status)
	srv := New(Config{RequestSources: []string{request.Codex}, HistoryLinks: map[string]string{key: "first"}})
	unconfirmed := status
	unconfirmed.Output = ""
	if srv.sessionSnapshot(unconfirmed, "").Archive != nil {
		t.Fatal("profile alone opened an unconfirmed thread")
	}
	snapshot := srv.sessionSnapshot(status, "")
	if snapshot.Activity == nil || !snapshot.Activity.Recovered || snapshot.Activity.Earlier != 3 || snapshot.Activity.Messages == nil || snapshot.Activity.Session == key || snapshot.AttachmentSession != key || snapshot.Archive != nil || len(snapshot.Files) != 0 {
		t.Fatal("incorrect history scope")
	}
	if snapshot.Delivery != nil {
		t.Fatal("reading history granted write access")
	}
	c := &testConversation{done: make(chan struct{})}
	defer c.Close()
	srv.chats = map[string]*linkedChat{"exact": {thread: c, source: request.Codex, healthy: true, current: request.ChatPage{Revision: "live"}}}
	route := srv.sessionSnapshot(status, "").Delivery
	if route == nil || route.Key != "exact" || route.Revision != "live" {
		t.Fatal("confirmed live history lost the independent send link")
	}
	blocked := status
	blocked.Waiting = true
	if srv.sessionSnapshot(blocked, "").Delivery != nil {
		t.Fatal("pending prompt acquired a send link")
	}
	srv.requests.SetOnline(request.Codex, true)
	srv.requests.Open(request.Request{ID: "ask", Source: request.Codex, Session: "first", Questions: []request.Question{{Text: "Choose an option"}}}, nil)
	for _, frame := range []herdr.AgentStatus{status, unconfirmed} {
		got := srv.sessionSnapshot(frame, "")
		if !got.Waiting || !got.NativeRequest || len(got.NativeRequestIDs) != 1 || got.NativeRequestIDs[0] != "ask" || got.Delivery != nil || got.Archive != nil && got.Archive.Delivery != nil || got.TerminalRevision != "" {
			t.Fatal("a pending linked question appeared as a verification wait")
		}
	}
	srv.requests.Resolve("ask")
	ms := *snapshot.Activity.Messages
	if len(ms) != 4 || ms[2].Role != "user" || ms[2].Text != long || ms[3].Role != "agent" {
		t.Fatal("lost original text or role")
	}
	for _, frame := range []string{"› " + long[:35] + "…", "› Another prompt\n• " + reply, "• Unrelated answer", ""} {
		status.Output = frame
		if got := srv.historyReader.RecoverHistory(status, srv.cfg.HistoryLinks); got != nil {
			t.Fatal("unconfirmed frame inherited history")
		}
	}
	redraw := srv.sessionSnapshot(status, "")
	if redraw.Archive == nil || redraw.Archive.Delivery == nil || *redraw.Archive.Delivery != *route || redraw.Activity.Messages != nil || len(redraw.Archive.Page.Rows) != 4 || redraw.Archive.Page.Rows[2].Text != long || redraw.Archive.Session != snapshot.Activity.Session || redraw.Archive.Page.Rows[2].Timestamp != ms[2].Timestamp {
		t.Fatal("redraw lost the separate read-only thread")
	}
	next := strings.Repeat("More detail. ", 1200)
	f, err := os.OpenFile(filepath.Join(base, "rollout-demo-first.jsonl"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fmt.Fprintf(f, `{"type":"event_msg","payload":{"type":"agent_message","message":%q}}`+"\n", next)
	if err != nil || f.Close() != nil {
		t.Fatal("append failed")
	}
	status.Output = "• Something unrelated"
	updated := srv.sessionSnapshot(status, "")
	if updated.Archive == nil || updated.Archive.Page.Revision == redraw.Archive.Page.Revision || len(updated.Archive.Page.Rows) != 5 || updated.Archive.Page.Rows[4].Text != next || updated.Archive.Page.Rows[4].Role != "agent" || updated.Activity.Messages != nil || len(updated.Files) != 0 {
		t.Fatal("independent transcript did not follow the original event stream")
	}
	status.Waiting = true
	if srv.sessionSnapshot(status, "").Archive != nil {
		t.Fatal("terminal request merged into history")
	}
	status.Waiting = false
	status.NativeSession = herdr.NativeSession{Agent: "other", Kind: "id", Value: "new"}
	if srv.sessionSnapshot(status, "").Archive != nil {
		t.Fatal("different thread inherited history")
	}
	status.NativeSession = herdr.NativeSession{}
	status.Output = "• " + reply
	if srv.sessionSnapshot(status, "").Archive != nil {
		t.Fatal("missing reference resurrected the previous thread")
	}
	status.TerminalID = "other"
	if srv.sessionSnapshot(status, "").Archive != nil {
		t.Fatal("reused pane inherited archive")
	}
	if got := srv.historyReader.RecoverHistory(status, srv.cfg.HistoryLinks); got != nil {
		t.Fatal("reused pane inherited history")
	}
}

func TestTerminalDeliveryRequiresFreshDestination(t *testing.T) {
	st := herdr.AgentStatus{PaneID: "one", TerminalID: "original", CodexActivity: true, Output: "visible output", Title: "Example", Panes: []herdr.PaneSummary{{PaneID: "one", Agent: "sample"}}}
	key := herdr.ActivitySessionID(st)
	t.Setenv("CODEX_HOME", t.TempDir())
	s := New(Config{HistoryLinks: map[string]string{key: "fixture"}, RequestSources: []string{request.Codex}})
	s.statusProvider = func() (herdr.AgentStatus, error) { return st, nil }
	writes := 0
	s.messageSender = func(_ context.Context, status herdr.AgentStatus, text string) error {
		pane := status.PaneID
		if pane != "one" || text != "sample message" {
			t.Fatal("wrong destination or body")
		}
		writes++
		return nil
	}
	revision := s.sessionSnapshot(st, "").TerminalRevision
	if revision == "" {
		t.Fatal("missing terminal revision")
	}
	check := func(session, token string, want bool) {
		t.Helper()
		before := writes
		err := s.sendConversationMessage(t.Context(), "one", session, token, "sample message")
		if (err == nil) != want || want && writes != before+1 || !want && writes != before {
			t.Fatalf("unexpected delivery: %v, writes: %d", err, writes)
		}
	}
	check(key, "", false)
	check("", revision, false)
	check(key, revision, true)
	s.requests.SetOnline(request.Codex, true)
	s.requests.Open(request.Request{ID: "ask", Source: request.Codex, Session: "fixture", Questions: []request.Question{{Text: "Example?"}}}, nil)
	check(key, revision, false)
	s.requests.Resolve("ask")
	if s.offerAttachments(t.Context(), attachmentOffer{Pane: "one", Session: key}, "sample message") != 409 || writes != 1 {
		t.Fatal("file bypass")
	}
	st.Output = "changed"
	check(key, revision, false)
	st.Output = "visible output"
	st.StateSeq++
	check(key, revision, false)
	st.StateSeq--
	st.Panes[0].CompletionSeq++
	check(key, revision, false)
	st.Panes[0].CompletionSeq--
	st.Panes[0].Waiting = true
	check(key, revision, false)
	st.Panes[0].Waiting = false
	st.Panes[0].CaptureMissing = true
	check(key, revision, false)
	st.Panes[0].CaptureMissing = false
	st.TerminalID = "other"
	check(key, revision, false)
	check(herdr.ActivitySessionID(st), revision, false)
	check(herdr.ActivitySessionID(st), "", true)
}

func TestRelinkBeforeBrowserReconnects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	base := filepath.Join(home, "sessions", "2026", "01", "01")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	const reply = "The example report is ready for review."
	const data = `{"type":"event_msg","payload":{"type":"user_message","message":"Review it"}}
{"type":"event_msg","payload":{"type":"agent_message","message":"` + reply + `"}}
`
	if err := os.WriteFile(filepath.Join(base, "rollout-demo-first.jsonl"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	a := herdr.AgentStatus{PaneID: "one", TerminalID: "t", CodexActivity: true, Panes: []herdr.PaneSummary{{PaneID: "one", TerminalID: "t", Agent: "codex"}}}
	key := herdr.ActivitySessionID(a)
	s := New(Config{HistoryLinks: map[string]string{key: "first"}})
	a.Output = "› Review it\n• " + reply
	prior := s.verifyLinkedPanes(a, nil)
	if s.archives.resolve(key, nil) != nil {
		t.Fatal("unlinked pane registered")
	}
	c := &testConversation{done: make(chan struct{})}
	defer c.Close()
	s.chats = map[string]*linkedChat{"grant": {thread: c, source: request.Codex}}
	good := a.Output
	a.Output = "› Other\n• " + reply
	prior = s.verifyLinkedPanes(a, prior)
	if s.archives.resolve(key, nil) != nil {
		t.Fatal("contradiction accepted")
	}
	a.Output = good
	prior = s.verifyLinkedPanes(a, prior)
	a.Output = ""
	if s.sessionSnapshot(a, "").Archive == nil {
		t.Fatal("redraw lost verified history")
	}
	a.NativeSession = herdr.NativeSession{Agent: "codex", Kind: "id", Value: "another"}
	s.verifyLinkedPanes(a, prior)
	if s.archives.resolve(key, nil) != nil {
		t.Fatal("changed session retained history")
	}
}
