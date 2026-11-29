package herdr

import (
	"os/exec"
	"reflect"
	"testing"
)

func TestMultipleChoiceSubmitsOnlyAfterCheckingTheSelectedOptions(t *testing.T) {
	const pane = "w1:example"
	const menu = "Which demo checks should run?\n› 1. [ ] Linter\n  2. [x] Build\n  3. [ ] Example smoke test\nSubmit →\n↑↓ navigate  Space/Enter toggle  Esc cancel"
	const selected = "Which demo checks should run?\n  1. [x] Linter\n  2. [ ] Build\n› 3. [x] Example smoke test\nSubmit →\n↑↓ navigate  Space/Enter toggle  Esc cancel"
	knownPanes[pane] = paneMeta{isAgent: true, backend: "herdr", agent: "vibe"}
	t.Cleanup(func() { delete(knownPanes, pane) })
	original := execCommand
	t.Cleanup(func() { execCommand = original })
	out := menu
	var keys [][]string
	execCommand = func(_ string, args ...string) *exec.Cmd {
		if args[1] == "send-keys" {
			keys = append(keys, append([]string(nil), args[3:]...))
			if len(keys) == 1 {
				out = selected
			} else {
				out = "Submitted the example checks."
			}
			return exec.Command("true")
		}
		return exec.Command("printf", "%s", out)
	}
	waiting, kind, prompt, options := analyzePanePrompt(menu, "vibe", "blocked", true)
	if !waiting || kind != PromptMultipleChoice || len(options) != 3 {
		t.Fatalf("incorrect prompt: %t %s %+v", waiting, kind, options)
	}
	id := QuestionActionID(kind, prompt, options)
	if err := SendQuestionAction(pane, id, "1,3"); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"1", "2", "3"}, {"down", "enter"}}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
}

func TestOpenCodeMultipleChoiceReview(t *testing.T) {
	const form = "◆ Choose demo checks 1/1\nWhich checks? (select all that apply)\n1. [ ] Linter\n2. [x] Build\n↑↓ select  enter choose  tab next  esc dismiss"
	const review = "◆ Choose demo checks Review\nChecks: Build\nenter submit  esc dismiss"
	waiting, kind, prompt, options := analyzePanePrompt(form, "opencode", "blocked", true)
	if !waiting || kind != PromptMultipleChoice || prompt != "Which checks? (select all that apply)" ||
		len(options) != 2 || !options[1].Selected {
		t.Fatalf("incorrect first screen: %t %s %q %+v", waiting, kind, prompt, options)
	}
	waiting, kind, _, options = analyzePanePrompt(review, "opencode", "blocked", true)
	if !waiting || kind != PromptChoiceReview || len(options) != 1 || options[0].Key != "submit" {
		t.Fatalf("incorrect review: %t %s %+v", waiting, kind, options)
	}
}
