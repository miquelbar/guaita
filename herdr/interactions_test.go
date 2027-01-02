package herdr

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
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

func TestQuestionMenuKeepsAgentChoicesAndSeparatesTerminalControls(t *testing.T) {
	const question = "Which destination should I choose?"
	const screen = "☐ Destination\n\n" + question + "\n\n" +
		"  1. Staging\n     Keep the sandbox isolated.\n" +
		"  2. Preview\n     Send a fictional preview.\n" +
		"  3. Type something.\n────────────────────\n❯ 4. Chat about this\n\n" +
		"Enter to select · ↑/↓ to navigate · Esc to cancel"
	menu, ok := claudeQuestionMenu(screen, "claude")
	if !ok || menu.prompt != question || menu.focus != 3 || len(menu.options) != 2 ||
		menu.options[0].Label != "Staging\nKeep the sandbox isolated." {
		t.Fatalf("unexpected menu: %+v", menu)
	}
	_, kind, prompt, options := observeTerminalPrompt(screen, "claude", "blocked", "herdr", 2, true)
	if kind != PromptCursorChoice || prompt != question || !slices.Equal(options, menu.options) {
		t.Fatalf("unexpected interaction: %q, %q, %+v", kind, prompt, options)
	}
	_, kind, _, options = observeTerminalPrompt(screen, "claude", "tmux", "tmux", 0, false)
	if kind != PromptTerminalReview || len(options) != 0 {
		t.Fatalf("unverified transport advertised choices: %q, %+v", kind, options)
	}
}

func TestNumberedQuestionWithBoxAndFooterUsesExplicitOptions(t *testing.T) {
	const question = "Which destination should I choose?"
	const screen = "User input required…\n┌───────┐\n│ " + question + " │\n" +
		"│ 1. Staging - use the test service. │\n│ 2. Preview - use a preview. │\n" +
		"│ 3. Type your answer... │\n│ ↑↓/jk navigate  Enter select  Esc cancel │\n└───────┘\nfixture  ctx ▏ 98/200k"
	_, kind, prompt, options := observeTerminalPrompt(screen, "vibe", "unknown", "herdr", 6, false)
	want := []PromptOption{{Key: "1", Label: "Staging - use the test service."}, {Key: "2", Label: "Preview - use a preview."}}
	if kind != PromptNumberedChoice || prompt != question || !slices.Equal(options, want) {
		t.Fatalf("unexpected numbered question: %q, %q, %+v", kind, prompt, options)
	}
	_, kind, _, options = observeTerminalPrompt(screen, "vibe", "tmux", "tmux", 0, false)
	if kind != PromptTerminalReview || len(options) != 0 {
		t.Fatalf("unverified transport advertised choices: %q, %+v", kind, options)
	}
	_, kind, prompt, options = observeTerminalPrompt(screen, "", "unknown", "herdr", 0, false)
	if kind != PromptTerminalReview || prompt != question || len(options) != 0 {
		t.Fatalf("unregistered process advertised choices: %q, %q, %+v", kind, prompt, options)
	}
	if waiting, _, _, _ := observeTerminalPrompt(screen+"\noperator@workstation ~ %", "vibe", "idle", "herdr", 6, false); waiting {
		t.Fatal("a completed terminal frame was still actionable")
	}
}

func TestIdleComposerWithSidebar(t *testing.T) {
	const footer = "\n  │\n› Ask Codex to do anything  │\n  │\n  GPT-example medium · Main\n  ← for agents · ? for shortcuts\n⚠ 1 warning · f2 to view │ focus sidebar"
	const screen = "› Check totals  │\n• Totals match.  │" + footer
	if waiting, _, prompt, _ := observeTerminalPrompt(screen, "codex", "blocked", "herdr", 1, true); waiting {
		t.Fatalf("idle composer requested review: %q", prompt)
	}
	if frame := observeCodexSubmission(screen, "Check totals"); !frame.hasComposer || frame.accepted != 1 {
		t.Fatalf("missed submission: %+v", frame)
	}
	if waiting, kind, _, _ := observeTerminalPrompt("? 1 question\n⇧← to answer"+footer, "codex", "blocked", "herdr", 1, true); !waiting || kind != PromptPendingQuestion {
		t.Fatalf("lost queued question: %v %q", waiting, kind)
	}
}

func TestCompletedQuestionDoesNotOwnComposer(t *testing.T) {
	const form = "Question 1/1 (1 unanswered)\nWhich color?\n› 1. Blue\n  2. Green\nenter to submit all | ←/→ to navigate questions"
	const footer = "\n› Ask Codex to do anything\n  GPT-example medium · Main"
	for _, state := range []string{"working", "idle", "blocked"} {
		for _, tail := range []string{"\n• Blue selected.", "\n• Blue selected.\n" + footer, footer, "\n• Finished.\n› Ask Codex to do anything\n─────\n  GPT-example medium · Main"} {
			wait, kind, _, _ := observeTerminalPrompt(form+tail, "codex", state, "herdr", 2, state == "blocked")
			wantReview := state == "blocked" && !strings.Contains(tail, "Ask Codex")
			if wait != wantReview || wait && kind != PromptTerminalReview {
				t.Errorf("state %s tail %q retained %s", state, tail, kind)
			}
		}
		_, kind, _, _ := observeTerminalPrompt(form+"\n• Done.\n? 1 question\n⇧← to answer"+footer, "codex", state, "herdr", 2, state == "blocked")
		if kind != PromptPendingQuestion {
			t.Errorf("new queue hidden by %s", kind)
		}
	}
}

func TestAnsweredFormRejectsLateChoice(t *testing.T) {
	const pane = "sample:choice"
	const form = "Question 1/1 (1 unanswered)\nWhich color?\n› 1. Blue\n  2. Green\nenter to submit all | ←/→ to navigate questions"
	_, kind, prompt, options := observeTerminalPrompt(form, "codex", "working", "herdr", 1, false)
	if kind != PromptCodexChoice {
		t.Fatal("missing initial form")
	}
	original := execCommand
	knownPanes[pane] = paneMeta{backend: "herdr", agent: "codex", isAgent: true}
	t.Cleanup(func() { execCommand = original; delete(knownPanes, pane) })
	execCommand = func(_ string, args ...string) *exec.Cmd {
		if args[1] != "read" {
			t.Fatal("attempted a write after the form closed")
		}
		return exec.Command("printf", "%s", form+"\n• Blue selected.")
	}
	if err := SendQuestionAction(pane, QuestionActionID(kind, prompt, options), "1"); !errors.Is(err, ErrQuestionChanged) {
		t.Fatal(err)
	}
}
