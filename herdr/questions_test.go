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
