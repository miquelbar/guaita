package herdr

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestSessionLaunchPermissions(t *testing.T) {
	for _, tc := range []struct{ agent, id, want string }{
		{"codex", "review", "--approve-for-me"}, {"agy", "auto", "--mode auto"},
		{"kimi", "auto", "--auto"}, {"vibe", "smart", "--agent smart-approve"},
		{"claude", "auto", "--permission-mode auto"}, {"opencode", "auto", "--auto"},
	} {
		flags, err := permissionArgs(tc.agent, tc.id, true)
		if err != nil || strings.Join(flags, " ") != tc.want {
			t.Fatalf("%s flags: %v %v", tc.agent, flags, err)
		}
	}
	for _, pair := range [][2]string{{"vibe", "--agent x"}, {"agy", "review"}, {"codex", "full"}, {"opencode", "auto"}, {"codex", "ask; echo x"}} {
		if _, err := CreateSessionWithMode(pair[0], "", pair[1], false); !errors.Is(err, ErrAgentKind) {
			t.Fatalf("invalid mode accepted: %v", pair)
		}
	}
	oldExec, oldLookPath := execCommand, lookPath
	t.Cleanup(func() { execCommand, lookPath = oldExec, oldLookPath })
	t.Setenv("TEST_HERDR_MODE", "session_lifecycle")
	lookPath = func(name string) (string, error) { return "/fixture/bin/" + name, nil }
	var last string
	execCommand = func(bin string, args ...string) *exec.Cmd {
		last = strings.Join(args, " ")
		return fakeExecCommand(bin, args...)
	}
	if _, err := CreateSessionWithMode("codex", "wA:p1", "review", false); err != nil || !strings.HasSuffix(last, "--pane wA:pB -- --approve-for-me") {
		t.Fatalf("launch %q: %v", last, err)
	}
}

func TestSessionPermissionScreen(t *testing.T) {
	s := AgentStatus{PaneID: "w1:p1", TerminalID: "t1", Panes: []PaneSummary{{PaneID: "w1:p1", Backend: "herdr"}}}
	for _, tc := range []struct{ agent, screen, want string }{
		{"codex", "› Ask Codex to do anything\n  GPT-6 · ~/example", "open"},
		{"codex", "› unsent text\n  GPT-6 · ~/example", ""},
		{"codex", "Update Model Permissions\n› 1. Ask for approval (current)  Details\n  2. Approve for me  Review actions\n  enter select · esc back", "select"},
		{"codex", "Update Model Permissions\n› 1. Custom option\n  enter select · esc back", ""},
		{"kimi", "│ >         │\n╰───────────╯", "open"},
		{"kimi", "│ > draft   │\n╰───────────╯", ""},
		{"kimi", "Select permission mode\n Manual\n YOLO\n Auto", "picker"},
		{"opencode", "Commands     esc\n  Enable auto-approve permissions", "toggle"},
		{"opencode", "Update Available", ""},
		{"opencode", "ctrl+p commands", "palette"},
		{"vibe", "Ask", "cycle"}, {"claude", "Manual", "cycle"}, {"agy", "Auto mode", "cycle"},
		{"unknown", "Prompt", ""},
	} {
		s.Panes[0].Agent = tc.agent
		s.Output = tc.screen
		c := SessionPermissions(s)
		if tc.want == "" {
			if c != nil {
				t.Errorf("unexpected control for %s", tc.screen)
			}
			continue
		}
		if c == nil || c.Action != tc.want {
			t.Errorf("%s: got %+v, want %s", tc.agent, c, tc.want)
			continue
		}
		if tc.want == "select" && (len(c.Choices) != 2 || c.Cursor != 0 || c.Choices[0] != "Ask for approval (current)") {
			t.Errorf("choices %+v", c)
		}
		changed := s
		changed.TerminalID = "replacement"
		if SessionPermissions(changed).Version == c.Version || !errors.Is(ChangePermissions(changed, c.Version, "enter"), ErrQuestionChanged) {
			t.Fatal("stale control accepted")
		}
		if tc.want == "cycle" || tc.want == "open" || tc.want == "palette" {
			changed.Waiting = true
			if SessionPermissions(changed) != nil {
				t.Fatal("sent shortcut during approval")
			}
		}
	}
}
