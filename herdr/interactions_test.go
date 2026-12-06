package herdr

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"testing"
)

func TestTerminalInteractionCapabilities(t *testing.T) {
	const question = "Which environment?\n  1. Staging\n❯ 2. Production\nEnter to confirm · Esc to cancel"
	const continuation = "Preflight checks completed.\nPress Enter to continue"
	tests := []struct {
		name, output, agent, backend, want string
		blocked                            bool
		sequence                           uint64
	}{
		{name: "plain conversation", output: "Should I continue?\n❯", agent: "claude", backend: "herdr"},
		{name: "scrollback", output: continuation + "\nFinished.", agent: "agy", backend: "herdr"},
		{name: "unrecognized block", output: "Select the next step", agent: "claude", backend: "herdr", blocked: true, want: PromptTerminalReview},
		{name: "agy menu", output: question, agent: "agy", backend: "herdr", want: PromptAgyChoice},
		{name: "claude menu", output: question, agent: "claude", backend: "herdr", want: PromptCursorChoice},
		{name: "unknown menu", output: question, backend: "herdr", want: PromptTerminalReview},
		{name: "tmux menu", output: question, agent: "claude", backend: "tmux", want: PromptTerminalReview},
		{name: "versioned continuation", output: continuation, agent: "claude", backend: "herdr", blocked: true, sequence: 10, want: PromptTerminalContinue},
		{name: "continuation without lifecycle", output: continuation, agent: "agy", backend: "herdr", blocked: true, want: PromptTerminalReview},
		{name: "tmux continuation", output: "Return to continue...", agent: "agy", backend: "tmux", want: PromptTerminalReview},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			waiting, kind, _, options := observeTerminalPrompt(tt.output, tt.agent, "idle", tt.backend, tt.sequence, tt.blocked)
			if waiting != (tt.want != "") || kind != tt.want || (kind == PromptTerminalReview && len(options) != 0) {
				t.Fatalf("waiting=%t, kind=%q, options=%+v", waiting, kind, options)
			}
		})
	}
}

func TestObservedContinuationChecksVersionAndSendsOneEnter(t *testing.T) {
	const pane = "fixture-pane"
	const first = "Preflight checks completed.\nPress Enter to continue"
	const next = "Finished."
	knownPanes[pane] = paneMeta{agent: "claude", backend: "herdr", isAgent: true}
	original := execCommand
	t.Cleanup(func() {
		delete(knownPanes, pane)
		execCommand = original
	})
	frame, sequence := first, uint64(11)
	var sent []string
	execCommand = func(_ string, args ...string) *exec.Cmd {
		switch args[1] {
		case "read":
			return exec.Command("printf", "%s", frame)
		case "get":
			return exec.Command("printf", "%s", fmt.Sprintf(`{"result":{"agent":{"terminal_id":"fixture-terminal","state_change_seq":%d}}}`, sequence))
		case "send-keys":
			sent = append(sent, args[3:]...)
			frame, sequence = next, sequence+1
			return exec.Command("true")
		default:
			t.Fatalf("unexpected adapter command %q", args)
			return nil
		}
	}
	_, kind, prompt, options := observeTerminalPrompt(first, "claude", "blocked", "herdr", 10, true)
	id := QuestionActionID(kind, prompt, options)
	observed := AgentStatus{PaneID: pane, TerminalID: "fixture-terminal", StateSeq: 10, AgentState: "blocked", PromptType: kind}
	if err := SendObservedQuestion(pane, id, "continue", false, observed); !errors.Is(err, ErrQuestionChanged) || len(sent) != 0 {
		t.Fatalf("a stale request must send nothing, err=%v keys=%v", err, sent)
	}
	observed.StateSeq = sequence
	if err := SendObservedQuestion(pane, id, "continue", false, observed); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sent, []string{"enter"}) {
		t.Fatalf("continuation sent %v", sent)
	}
}
