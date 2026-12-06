package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"guaita/herdr"
)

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
