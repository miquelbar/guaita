package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"guaita/herdr"
)

func TestUnregisteredCodexActivityAddsSourceTimesWithoutRevealingHistory(t *testing.T) {
	home, cwd := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	base := filepath.Join(home, "sessions", "2026", "04", "10")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	const prompt = "Check that the demo report includes both totals."
	const reply = "The generated report includes both totals."
	const sentAt = "2026-04-10T12:00:00Z"
	const repliedAt = "2026-04-10T12:01:00Z"
	write := func(name, directory string, reversed bool) {
		t.Helper()
		promptRow := fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"user_message","message":%q}}`, sentAt, prompt)
		replyRow := fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"agent_message","message":%q}}`, repliedAt, reply)
		if reversed {
			promptRow, replyRow = replyRow, promptRow
		}
		content := fmt.Sprintf(`{"type":"session_meta","payload":{"cwd":%q}}`, directory) + "\n" +
			`{"timestamp":"2026-04-10T11:00:00Z","type":"event_msg","payload":{"type":"user_message","message":"Earlier unobserved text."}}` + "\n" +
			promptRow + "\n" + replyRow + "\n"
		if err := os.WriteFile(filepath.Join(base, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("rollout-fixture-one.jsonl", cwd, false)
	write("rollout-fixture-two.jsonl", t.TempDir(), false)
	write("rollout-fixture-three.jsonl", cwd, true)
	status := herdr.AgentStatus{PaneID: "fixture-pane", TerminalID: "fixture-terminal", CodexActivity: true, WorkingDir: cwd}
	capture := func(string) string {
		return "› " + prompt + "\n\n• The generated **report** includes both totals.\n\n› Unsent draft\n  GPT-6.2 · main"
	}
	snapshot, _ := New(Config{}).activitySnapshot(status, capture)
	if snapshot == nil || snapshot.Messages != nil || len(snapshot.CapturedTimes) != 2 ||
		snapshot.CapturedTimes["user:"+prompt] != sentAt || snapshot.CapturedTimes["agent:"+reply] != repliedAt {
		t.Fatalf("unexpected capture timestamps: %+v", snapshot)
	}
	if snapshot.MatchedText["user:"+prompt] != prompt || snapshot.MatchedText["agent:"+reply] != reply {
		t.Fatal("complete visible messages were not corroborated")
	}
	body, err := json.Marshal(snapshot)
	if err != nil || strings.Contains(string(body), cwd) || strings.Contains(string(body), "Earlier unobserved text.") {
		t.Fatalf("captured timestamps exposed unrelated history: %s (%v)", body, err)
	}

	partial := func(string) string {
		return "› " + prompt + "\n\n• The generated report includes"
	}
	clipped, _ := New(Config{}).activitySnapshot(status, partial)
	if len(clipped.MatchedText) != 1 || clipped.MatchedText["user:"+prompt] != prompt {
		t.Fatal("a partial first line was treated as a complete reply")
	}
	raw, err := json.Marshal(clipped)
	if err != nil || strings.Contains(string(raw), reply) {
		t.Fatal("a partial line exposed hidden transcript content")
	}
	write("rollout-fixture-ambiguous.jsonl", cwd, false)
	snapshot, _ = New(Config{}).activitySnapshot(status, capture)
	if len(snapshot.CapturedTimes) != 0 || len(snapshot.MatchedText) != 0 {
		t.Fatalf("ambiguous sources should not supply timestamps: %+v", snapshot.CapturedTimes)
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
	got, capture := srv.activitySnapshot(status, func(string) string {
		t.Fatal("matching live output should not require a separate capture")
		return ""
	})
	if got == nil || got.Messages == nil || (*got.Messages)[0].Text != oldText || capture != "" {
		t.Fatalf("the matching native conversation was not used: %+v", got)
	}

	status.Output = currentScreen
	readCurrent := func(pane string) string {
		if pane != status.PaneID {
			t.Fatalf("read a different pane %q", pane)
		}
		return currentScreen
	}
	fallback, capture := srv.activitySnapshot(status, readCurrent)
	if fallback == nil || fallback.Messages != nil || fallback.Session == got.Session ||
		fallback.Terminal != got.Terminal || !strings.Contains(capture, "The new test passed.") {
		t.Fatalf("a stale reference hid the new conversation: %+v", fallback)
	}

	status.Output = "  Working (2s)"
	fromHistory, capture := srv.activitySnapshot(status, readCurrent)
	if fromHistory == nil || fromHistory.Session != fallback.Session || capture != currentScreen {
		t.Fatalf("recent terminal history did not recover the new conversation: %+v", fromHistory)
	}
	unavailable, capture := srv.activitySnapshot(status, func(string) string { return "" })
	if unavailable == nil || unavailable.Session != fallback.Session || unavailable.Messages != nil || capture != "" {
		t.Fatalf("a redraw brought back the stale transcript: %+v", unavailable)
	}

	status.NativeSession.Value = "current-thread"
	status.Output = currentScreen
	recovered, capture := srv.activitySnapshot(status, readCurrent)
	if recovered == nil || recovered.Messages == nil || (*recovered.Messages)[0].Text != newText ||
		recovered.Terminal != fallback.Terminal || capture != "" {
		t.Fatalf("the current native conversation did not replace the fallback: %+v", recovered)
	}
}

func TestUnboundTerminalDoesNotCarryHistoryAcrossMatchingTurns(t *testing.T) {
	srv := New(Config{})
	status := herdr.AgentStatus{PaneID: "fixture-pane", TerminalID: "fixture-terminal", CodexActivity: true}
	const older = "› Draft the example release notes.\n\n• The release notes are ready.\n\n"
	const overlap = "› Add the final migration warning.\n\n• The warning now describes the affected versions.\n\n"
	const newer = "› Review the headings and links.\n\n• The headings and links are correct.\n"
	frame := func(capture string) string {
		t.Helper()
		status.Output = capture
		_, history := srv.activitySnapshot(status, func(string) string { return capture })
		return history
	}
	frame(older + overlap)
	if got := frame(overlap + newer); got != overlap+newer {
		t.Fatalf("cross-thread history imported:\n%s", got)
	}
	if got := frame(overlap + newer); got != overlap+newer {
		t.Fatalf("another client inherited history:\n%s", got)
	}
	const other = "› Start a different example conversation.\n\n• This is a new thread with different content.\n"
	if got := frame(other); got != other {
		t.Fatalf("unrelated threads were combined:\n%s", got)
	}
	status.TerminalID = "another-fixture-terminal"
	if got := frame(overlap + newer); got != overlap+newer {
		t.Fatalf("history from a different terminal was reused:\n%s", got)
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
	if err := os.WriteFile(filepath.Join(base, "rollout-demo-approved.jsonl"), []byte(data.String()), 0600); err != nil {
		t.Fatal(err)
	}
	status := herdr.AgentStatus{PaneID: "one", TerminalID: "original", CodexActivity: true, Output: "› " + long[:35] + "…\n\n• " + reply}
	key := herdr.ActivitySessionID(status)
	srv := New(Config{HistoryLinks: map[string]string{key: "approved"}})
	snapshot := srv.sessionSnapshot(status, "")
	if snapshot.Activity == nil || !snapshot.Activity.Recovered || snapshot.Activity.Earlier != 3 || snapshot.Activity.Messages == nil || snapshot.Activity.Session != key || snapshot.AttachmentSession != key || len(snapshot.Captured) != 0 || len(snapshot.Files) != 0 {
		t.Fatal("incorrect history scope")
	}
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
	status.Output = "• " + reply
	status.TerminalID = "other"
	if got := srv.historyReader.RecoverHistory(status, srv.cfg.HistoryLinks); got != nil {
		t.Fatal("reused pane inherited history")
	}
}
