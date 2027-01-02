package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"guaita/herdr"
	"guaita/request"
)

func TestRecoverUnboundConversationFromLoadedThread(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	root := filepath.Join(home, "sessions", "2026", "01", "01")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	const first = "Check the totals in the example sales report."
	const reply = "The sales report has two entries and the totals match."
	rows := `{"type":"event_msg","payload":{"type":"user_message","message":"` + first + `"}}
{"type":"event_msg","payload":{"type":"agent_message","message":"` + reply + `"}}
`
	if err := os.WriteFile(filepath.Join(root, "rollout-demo-private-thread.jsonl"), []byte(rows), 0600); err != nil {
		t.Fatal(err)
	}
	thread := request.LoadedThread{ThreadInfo: request.ThreadInfo{ID: "private-thread", Name: "Report"}, Cwd: "/sample", Originator: "codex-tui"}
	st := herdr.AgentStatus{TerminalID: "one", PaneID: "p", HerdrOnline: true, CodexActivity: true, Title: "⠴ Report | sample", WorkingDir: "/sample", Output: "› " + first + "\n• " + reply, Panes: []herdr.PaneSummary{{PaneID: "p", TerminalID: "one", Backend: "herdr", Agent: "codex"}}}
	s := New(Config{})
	s.discovery.publish([]request.LoadedThread{thread})
	if s.sessionSnapshot(st, "").Activity.Messages != nil {
		t.Fatal("discovery enabled without host configuration")
	}
	s.cfg.RecoverCodexHistory = true
	expect := func(label string, want bool) {
		t.Helper()
		v := s.sessionSnapshot(st, "")
		if (v.Activity != nil && v.Activity.Messages != nil) != want {
			t.Fatalf("%s: expected transcript %v", label, want)
		}
		if want {
			if !v.Activity.Recovered || len(*v.Activity.Messages) != 2 || (*v.Activity.Messages)[1].Text != reply || v.Activity.Session == herdr.ActivitySessionID(st) {
				t.Fatal("incorrect transcript")
			}
			raw, _ := json.Marshal(v)
			if strings.Contains(string(raw), thread.ID) || v.Delivery != nil || v.Archive != nil || v.Files != nil || v.NativeRequest || v.AttachmentSession != herdr.ActivitySessionID(st) {
				t.Fatal("read-only association changed capabilities")
			}
		}
	}
	full := st.Output
	st.Output = "Working"
	expect("title alone", false)
	st.Output = full
	expect("verified", true)
	s.statusProvider = func() (herdr.AgentStatus, error) { return st, nil }
	writes := 0
	s.messageSender = func(context.Context, herdr.AgentStatus, string) error { writes++; return nil }
	session := herdr.ActivitySessionID(st)
	attempt := messageAttempt{history: s.sessionSnapshot(st, "").Activity.Session}
	if err := s.deliverMessage(t.Context(), st.PaneID, session, "", "example", attempt); err != nil || writes != 1 {
		t.Fatal("verified destination rejected", err)
	}
	st.Title = "Another report | sample"
	if err := s.deliverMessage(t.Context(), st.PaneID, session, "", "example", attempt); err == nil || writes != 1 {
		t.Fatal("old draft followed a replacement conversation")
	}
	st.Title = "Report | sample"
	expect("returned", true)
	st.Title = "Report | sample"
	st.Output = "Working"
	expect("redraw", true)
	st.Output = "› Different prompt\n• Unrelated answer."
	expect("conflict", false)
	st.Output = "Working"
	expect("revoked", false)
	st.Output = full
	expect("verified again", true)
	st.WorkingDir = "/other/sample"
	expect("different workspace", false)
	st.WorkingDir = "/sample"
	st.Title = "Other Report | sample"
	expect("substring", false)
	st.Title = "Report | sample"
	duplicate := thread
	duplicate.ID = "other"
	s.discovery.publish([]request.LoadedThread{thread, duplicate})
	expect("ambiguous", false)
	s.discovery.publish([]request.LoadedThread{thread})
	expect("unique", true)
	st.Panes[0].CaptureMissing = true
	expect("missing capture", false)
	st.Panes[0].CaptureMissing = false
	s.discovery.expires = time.Now().Add(-time.Second)
	expect("expired", false)
	s.discovery.publish(nil)
	expect("daemon lost", false)
	s.cfg.HistoryLinks = map[string]string{session: thread.ID}
	expect("private link", true)
	st.Output = "Working"
	if s.sessionSnapshot(st, "").Archive == nil {
		t.Fatal("private archive missing")
	}
	s.discovery.publish([]request.LoadedThread{duplicate})
	if v := s.sessionSnapshot(st, ""); v.Archive != nil || v.Activity.Messages != nil || s.matchesDisplayedHistory(st, attempt.history) {
		t.Fatal("previous archive survived a thread switch")
	}
}

func TestHistorySurvivesCompletedTurnAndColdBrowser(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	root := filepath.Join(home, "sessions", "2026", "01", "01")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	const first = "The updated inventory report includes the following corrections for the west warehouse."
	const last = "Both warehouses now agree with the signed manifest and the shipment is ready for dispatch."
	const answer = first + "\n\n- Checked both sites.\n\n| Site | Count |\n|---|---:|\n| West | 150 |\n\n" + last
	const visible = first + "\n\n  • Checked both sites.\n\n  Site Count\n  ━━━━ ━━━━━\n  West 150\n\n  " + last
	const prompt = "Check the shipment counts against the order."
	raw := `{"type":"event_msg","payload":{"type":"user_message","message":"` + prompt + `"}}
{"type":"event_msg","payload":{"type":"agent_message","message":` + strconv.Quote(answer) + `}}
`
	if err := os.WriteFile(filepath.Join(root, "rollout-demo-inventory.jsonl"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	st := herdr.AgentStatus{TerminalID: "one", PaneID: "p", HerdrOnline: true, CodexActivity: true, Title: "Report | sample", WorkingDir: "/sample", AgentState: "done", Panes: []herdr.PaneSummary{{PaneID: "p", TerminalID: "one", Backend: "herdr", Agent: "codex"}}}
	rows := []request.LoadedThread{{ThreadInfo: request.ThreadInfo{ID: "inventory", Name: "Report"}, Cwd: "/sample", Originator: "codex-tui"}}
	s := New(Config{RecoverCodexHistory: true})
	check := func(output string) {
		t.Helper()
		st.Output = output
		v := s.sessionSnapshot(st, "")
		if v.Activity == nil || v.Activity.Messages == nil || len(*v.Activity.Messages) != 2 || (*v.Activity.Messages)[1].Text != answer || v.Delivery != nil {
			t.Fatal("missing or changed completed transcript")
		}
	}
	s.discovery.publish(rows)
	check("› " + prompt + "\n• " + visible)
	check("▸ Activity\n• " + visible)
	s = New(Config{RecoverCodexHistory: true})
	s.discovery.publish(rows)
	check("▸ Activity\n• " + visible)
	check("Working")
	check("› " + prompt + "\n  " + visible)
	s.discovery.publish(nil)
	if s.sessionSnapshot(st, "").Activity.Messages != nil {
		t.Fatal("lost daemon identity still exposed history")
	}
}
