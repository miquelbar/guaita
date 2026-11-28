package herdr

import (
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestCodexQuestionActions(t *testing.T) {
	const pane = "w1:test-question"
	const collapsed = "? 1 question\n⇧← to answer\n› Ask Codex to do anything"
	const expanded = "Question 1/2 (2 unanswered)\nWhich environment?\n› 1. Staging\n     Use the test environment.\n  2. Production\nenter to submit answer | ←/→ to navigate questions"
	knownPanes[pane] = paneMeta{isAgent: true, backend: "herdr", agent: "codex"}
	t.Cleanup(func() { delete(knownPanes, pane) })

	original := execCommand
	t.Cleanup(func() { execCommand = original })
	output := collapsed
	var sent [][]string
	execCommand = func(_ string, args ...string) *exec.Cmd {
		if args[1] == "send-keys" {
			sent = append(sent, args)
			if args[3] == "shift+left" {
				output = expanded
			} else {
				output = "Codex is working."
			}
			return exec.Command("true")
		}
		return exec.Command("printf", "%s", output)
	}

	_, kind, prompt, options := analyzePrompt(output, "working", false)
	closedID := QuestionActionID(kind, prompt, options)
	if kind != PromptPendingQuestion || closedID == "" {
		t.Fatalf("collapsed question not identified: %q %q", kind, prompt)
	}
	if err := SendQuestionAction(pane, closedID, "open"); err != nil {
		t.Fatal(err)
	}
	if err := SendQuestionAction(pane, closedID, "open"); !errors.Is(err, ErrQuestionChanged) {
		t.Fatalf("duplicate open returned %v", err)
	}

	output = expanded
	_, kind, prompt, options = analyzePrompt(output, "blocked", true)
	wantOptions := []PromptOption{{Key: "1", Label: "Staging\nUse the test environment."}, {Key: "2", Label: "Production"}}
	if kind != PromptCodexChoice || !reflect.DeepEqual(options, wantOptions) {
		t.Fatalf("unexpected choices: %s, %q, %+v", kind, prompt, options)
	}
	if err := SendQuestionAction(pane, closedID, "open"); !errors.Is(err, ErrQuestionChanged) {
		t.Fatalf("stale open returned %v", err)
	}
	activeID := QuestionActionID(kind, prompt, options)
	if err := SendQuestionAction(pane, activeID, "9"); !errors.Is(err, ErrQuestionChanged) {
		t.Fatalf("unknown choice returned %v", err)
	}
	if err := SendQuestionAction(pane, activeID, "2"); err != nil {
		t.Fatal(err)
	}
	wantKeys := [][]string{{"pane", "send-keys", pane, "shift+left"}, {"pane", "send-keys", pane, "2"}}
	if !reflect.DeepEqual(sent, wantKeys) {
		t.Fatalf("sent %+v, expected %+v", sent, wantKeys)
	}
}

func TestCodexQuestionWithClippedOptionsAndWrappedFooter(t *testing.T) {
	screen := "Question 1/2 (2 unanswered) · auto-resolves in 9s\nWhich environment?\n" +
		"› 2. Staging\n     Use the testing server.\n  3. Production\n" +
		"option 2/3 | tab to add notes\nenter to submit answer\n←/→ to navigate questions"
	_, kind, text, options := analyzePrompt(screen, "blocked", true)
	want := []PromptOption{{Key: "2", Label: "Staging\nUse the testing server."}, {Key: "3", Label: "Production"}}
	if kind != PromptCodexChoice || !reflect.DeepEqual(options, want) {
		t.Fatalf("unexpected question: %s %q %+v", kind, text, options)
	}
	if text != "Question 1/2 (2 unanswered)\nWhich environment?" {
		t.Fatalf("unexpected question text: %q", text)
	}
	_, nextKind, nextText, nextOptions := analyzePrompt(strings.Replace(screen, "in 9s", "in 8s", 1), "blocked", true)
	if QuestionActionID(kind, text, options) != QuestionActionID(nextKind, nextText, nextOptions) {
		t.Fatal("the countdown changed the question identifier")
	}
}

func TestCodexAsyncQuestionUsesItsInlineForm(t *testing.T) {
	const collapsed = "• Queued follow-up inputs\n  ? 1 question\n    ⇧← to answer\n\n" +
		"› Ask Codex to do anything\n\n  Fixture default · /tmp\n  ← for agents · ? for shortcuts"
	_, kind, pending, _ := analyzePrompt(collapsed, "working", false)
	if kind != PromptPendingQuestion {
		t.Fatalf("collapsed async question detection = %q", kind)
	}
	_, countdownKind, countdownText, _ := analyzePrompt(strings.Replace(collapsed, "1 question", "1 question · 19s", 1), "working", false)
	if countdownKind != kind || countdownText != pending {
		t.Fatalf("countdown changed the pending question: %s %q", countdownKind, countdownText)
	}

	const form = "• Working (2s • esc to interrupt)\n\n• Queued follow-up inputs\n\n" +
		"  Which environment should be selected?\n\n  › 1. Staging\n    2. Production\n    3. Other\n\n" +
		"  enter submit   ⌃] skip   ⇧→ main prompt"
	_, kind, text, options := analyzePrompt(form, "working", false)
	want := []PromptOption{{Key: "1", Label: "Staging"}, {Key: "2", Label: "Production"}, {Key: "3", Label: "Other"}}
	if kind != PromptCodexChoice || text != "Which environment should be selected?" || !reflect.DeepEqual(options, want) {
		t.Fatalf("unexpected async question: %s %q %+v", kind, text, options)
	}
	edit := strings.Replace(form, "› 1. Staging\n    2. Production\n    3. Other", "  1. Staging\n    2. Production\n  › 3. Other", 1)
	_, kind, text, options = analyzePrompt(edit, "working", false)
	if kind != "question" || text != "Which environment should be selected?" || len(options) != 0 {
		t.Fatalf("unexpected write-in editor: %s %q %+v", kind, text, options)
	}
}

func TestAgyQuestionChoiceUsesCursorAndEnter(t *testing.T) {
	const pane = "w1:agy-question"
	const menu = "Which environment?\n  1. Staging\n❯ 2. Production\n  3. Review only\nEnter to confirm · Esc to cancel"
	for _, agent := range []string{"agy", "claude"} {
		_, kind, _, _ := analyzePanePrompt(menu, agent, "blocked", true)
		if (kind == PromptAgyChoice) != (agent == "agy") {
			t.Fatalf("agent %q classified as %q", agent, kind)
		}
	}
	knownPanes[pane] = paneMeta{isAgent: true, backend: "herdr", agent: "agy"}
	t.Cleanup(func() { delete(knownPanes, pane) })
	original := execCommand
	t.Cleanup(func() { execCommand = original })
	output := menu
	var sent []string
	execCommand = func(_ string, args ...string) *exec.Cmd {
		if args[1] == "send-keys" {
			sent = append([]string(nil), args...)
			output = "Choice accepted."
			return exec.Command("true")
		}
		return exec.Command("printf", "%s", output)
	}
	_, kind, question, options := analyzePanePrompt(menu, "agy", "blocked", true)
	id := QuestionActionID(kind, question, options)
	if err := SendQuestionAction(pane, id, "1"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"pane", "send-keys", pane, "up", "enter"}; !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent %q, want %q", sent, want)
	}
}
