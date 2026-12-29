package herdr

import (
	"errors"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestCodexQuestionnaireKeepsNumberedInstructionsOutOfChoices(t *testing.T) {
	const pane = "w1:questionnaire"
	knownPanes[pane] = paneMeta{isAgent: true, backend: "herdr", agent: "codex"}
	t.Cleanup(func() { delete(knownPanes, pane) })
	original := execCommand
	t.Cleanup(func() { execCommand = original })

	step := 1
	var sent []string
	execCommand = func(_ string, args ...string) *exec.Cmd {
		if args[1] == "send-keys" {
			sent = append(sent, args[3:]...)
			step++
			return exec.Command("true")
		}
		if step > 4 {
			return exec.Command("printf", "%s", "Questionnaire complete.")
		}
		question := fmt.Sprintf("Question %d/4 (%d unanswered)\nChoose a color.", step, 5-step)
		choices := "\n\n› 1. Blue\n  2. Green"
		if step == 2 {
			question += "\n1. Keep the border.\n2. Keep the background."
			choices = "\n\n  1. Blue\n› 2. Green"
		}
		footer := "enter to submit answer"
		if step == 4 {
			footer = "enter to submit all"
		}
		return exec.Command("printf", "%s", question+choices+"\n\n"+footer+" | ←/→ to navigate questions")
	}

	var previousID string
	for index := 1; index <= 4; index++ {
		output := readPane("", pane)
		waiting, kind, prompt, options := observeTerminalPrompt(output, "codex", "blocked", "herdr", 1, true)
		if !waiting || kind != PromptCodexChoice {
			t.Fatalf("question %d fell back to %q", index, kind)
		}
		if index == 2 && !strings.HasSuffix(prompt, "1. Keep the border.\n2. Keep the background.") {
			t.Fatalf("question lost its instructions: %q", prompt)
		}
		want := []PromptOption{{Key: "1", Label: "Blue"}, {Key: "2", Label: "Green"}}
		if !reflect.DeepEqual(options, want) {
			t.Fatalf("question %d options = %+v, want %+v", index, options, want)
		}
		id := QuestionActionID(kind, prompt, options)
		if previousID != "" {
			if err := SendQuestionAction(pane, previousID, "1"); !errors.Is(err, ErrQuestionChanged) {
				t.Fatalf("previous question was accepted at step %d: %v", index, err)
			}
		}
		if err := SendQuestionAction(pane, id, "2"); err != nil {
			t.Fatalf("answering question %d: %v", index, err)
		}
		previousID = id
	}
	if !reflect.DeepEqual(sent, []string{"2", "2", "2", "2"}) {
		t.Fatalf("terminal received %+v", sent)
	}
}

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
	want := []PromptOption{{Key: "2", Label: "Staging\nUse the testing server."}, {Key: "3", Label: "Production"}, {Key: "notes", Label: "Add notes", Manual: true}}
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

func TestCodexQuestionNotesEditor(t *testing.T) {
	const screen = "Question 1/1 (1 unanswered)\nWhich environment?\n› 1. Staging     Use a staging deployment.\n" +
		"  2. Production  Use a production deployment.\n"
	_, kind, question, options := analyzePrompt(screen+"tab to add notes | enter to submit answer | esc to interrupt", "working", false)
	if kind != PromptCodexChoice || len(options) != 3 || options[2] != (PromptOption{Key: "notes", Label: "Add notes", Manual: true}) {
		t.Fatalf("expected the notes action alongside the options, got %s %+v", kind, options)
	}
	_, kind, prompt, options := analyzePrompt(screen+"› Add notes\ntab or esc to clear notes | enter to submit answer", "working", false)
	if kind != PromptCodexReply || prompt != question || len(options) != 0 {
		t.Fatalf("expected the same question with the notes editor active, got %s %q %+v", kind, prompt, options)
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
	want := []PromptOption{{Key: "1", Label: "Staging"}, {Key: "2", Label: "Production"}, {Key: "3", Label: "Other", Manual: true}}
	if kind != PromptCodexChoice || text != "Which environment should be selected?" || !reflect.DeepEqual(options, want) {
		t.Fatalf("unexpected async question: %s %q %+v", kind, text, options)
	}
	edit := strings.Replace(form, "› 1. Staging\n    2. Production\n    3. Other", "  1. Staging\n    2. Production\n  › 3. Other", 1)
	_, kind, text, options = analyzePrompt(edit, "working", false)
	if kind != PromptCodexReply || text != "Which environment should be selected?" || len(options) != 0 {
		t.Fatalf("unexpected write-in editor: %s %q %+v", kind, text, options)
	}
}

func TestCodexWriteInUsesTheObservedEditor(t *testing.T) {
	const pane = "w1:write-in"
	const form = "• Queued follow-up inputs\nWhich environment?\n› 1. Staging\n  2. Production\n  3. Other\n" +
		"enter submit   ⌃] skip   ⇧→ main prompt"
	const reply = "open\n  Café with indentation"
	output := form
	knownPanes[pane] = paneMeta{isAgent: true, backend: "herdr", agent: "codex"}
	t.Cleanup(func() { delete(knownPanes, pane) })
	original := execCommand
	t.Cleanup(func() { execCommand = original })
	var sent [][]string
	execCommand = func(_ string, args ...string) *exec.Cmd {
		switch args[1] {
		case "send-keys":
			sent = append(sent, args)
			output = strings.NewReplacer("› 1.", "  1.", "  3.", "› 3.").Replace(form)
		case "run":
			sent = append(sent, args)
			output = "Codex is working."
		default:
			return exec.Command("printf", "%s", output)
		}
		return exec.Command("true")
	}
	_, kind, prompt, options := analyzePanePrompt(output, "codex", "working", false)
	menuID := QuestionActionID(kind, prompt, options)
	if err := SendQuestionReply(pane, menuID, reply); !errors.Is(err, ErrQuestionChanged) {
		t.Fatalf("reply to an unfocused editor returned %v", err)
	}
	if err := SendQuestionAction(pane, menuID, "3"); err != nil {
		t.Fatal(err)
	}
	_, kind, prompt, options = analyzePanePrompt(output, "codex", "working", false)
	if kind != PromptCodexReply {
		t.Fatalf("expected a reply editor, got %q", kind)
	}
	if err := SendQuestionReply(pane, QuestionActionID(kind, prompt, options), reply); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"pane", "send-keys", pane, "down", "down"}, {"pane", "run", pane, reply}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent %q, want %q", sent, want)
	}
}

func TestCodexApprovalActionsTrackConsecutiveRequests(t *testing.T) {
	const pane = "w1:permissions"
	const first = "⣻ Working\nWould you like to grant these permissions?\nReason: Read fixture A\n" +
		"› 1. Yes, grant for this turn\n  2. Yes, allow for this session and\n     remember the choice\n" +
		"  3. No, deny\nPress enter to confirm or esc to cancel"
	second := strings.Replace(first, "fixture A", "fixture B", 1)
	output := first
	knownPanes[pane] = paneMeta{isAgent: true, backend: "herdr", agent: "codex"}
	t.Cleanup(func() { delete(knownPanes, pane) })
	original := execCommand
	t.Cleanup(func() { execCommand = original })
	var sent []string
	execCommand = func(_ string, args ...string) *exec.Cmd {
		if args[1] == "send-keys" {
			sent = append(sent, args[3:]...)
			output = second
			return exec.Command("true")
		}
		return exec.Command("printf", "%s", output)
	}
	waiting, kind, prompt, options := analyzePanePrompt(output, "codex", "working", false)
	if !waiting || kind != PromptCodexApproval || len(options) != 3 ||
		options[1].Label != "Yes, allow for this session and remember the choice" {
		t.Fatalf("unexpected approval: %t %s %q %+v", waiting, kind, prompt, options)
	}
	firstID := QuestionActionID(kind, prompt, options)
	if err := SendQuestionAction(pane, firstID, "3"); err != nil {
		t.Fatal(err)
	}
	_, kind, prompt, options = analyzePanePrompt(output, "codex", "working", false)
	if QuestionActionID(kind, prompt, options) == firstID {
		t.Fatal("consecutive approval reused the previous ID")
	}
	if err := SendQuestionAction(pane, firstID, "1"); !errors.Is(err, ErrQuestionChanged) {
		t.Fatalf("stale approval returned %v", err)
	}
	if want := []string{"down", "down", "enter"}; !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent %q, want %q", sent, want)
	}
}

func TestObservedQuestionChecksHerdrStateBeforeSending(t *testing.T) {
	const pane = "fixture-pane"
	const menu = "Would you like to grant these permissions?\n› 1. Yes, grant for this turn\n  2. No, deny\nPress enter to confirm or esc to cancel"
	knownPanes[pane] = paneMeta{isAgent: true, backend: "herdr", agent: "codex"}
	original := execCommand
	t.Cleanup(func() {
		delete(knownPanes, pane)
		execCommand = original
	})
	execCommand = func(_ string, args ...string) *exec.Cmd {
		switch args[1] {
		case "read":
			return exec.Command("printf", "%s", menu)
		case "get":
			return exec.Command("printf", "%s", `{"result":{"agent":{"terminal_id":"fixture-terminal","state_change_seq":12}}}`)
		default:
			t.Fatalf("unexpected dispatch for an outdated request: %q", args)
			return nil
		}
	}
	_, kind, prompt, options := analyzePanePrompt(menu, "codex", "blocked", true)
	observed := AgentStatus{PaneID: pane, TerminalID: "fixture-terminal", StateSeq: 11}
	if err := SendObservedQuestion(pane, QuestionActionID(kind, prompt, options), "2", false, observed); !errors.Is(err, ErrQuestionChanged) {
		t.Fatalf("expected the new lifecycle marker to invalidate an identical menu: %v", err)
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

func TestCodexQuestionRespectsSpeakerBoundary(t *testing.T) {
	const request = "› Should we review the sample report?"
	const reply = "• Which section should I check?"
	for _, blocked := range []bool{false, true} {
		waiting, _, prompt, _ := analyzePanePrompt(request+"\n\n"+reply+"\n\n? for shortcuts", "codex", "idle", blocked)
		if !waiting || prompt != reply {
			t.Errorf("blocked=%v, waiting=%v, prompt=%q", blocked, waiting, prompt)
		}
	}
	if waiting, kind, prompt, _ := analyzePanePrompt(request+"\n\n? for shortcuts", "codex", "idle", true); !waiting || kind != PromptTerminalReview || prompt != "" {
		t.Errorf("ambiguous blocked prompt: waiting=%v kind=%q prompt=%q", waiting, kind, prompt)
	}
	if waiting, _, prompt, _ := analyzePanePrompt(request+"\n\n? for shortcuts", "codex", "idle", false); waiting {
		t.Errorf("user question surfaced as agent prompt: %q", prompt)
	}
}

func TestFreeTextAndCollapsedQuestionVariants(t *testing.T) {
	for _, tc := range []struct{ screen, want string }{
		{"• Queued follow-up inputs\n\n  Which color?\n\n  Type your answer\n\n  enter submit   ⌃] skip   ⇧→ main prompt", PromptCodexReply},
		{"• Queued follow-up inputs\n  Which color?\n  › Type your answer\n  enter submit ⇧→ main prompt", PromptCodexReply},
		{"• Queued follow-up inputs\n  Which color?\n  › Type your answer (optional)\n  enter submit ⇧→ main prompt", PromptCodexReply},
		{"• Queued follow-up inputs\n  Which color?\n  › Draft in progress\n  enter submit ⇧→ main prompt", PromptTerminalReview},
		{"• Queued follow-up inputs\n  ? 1 question · 7s\n    ⇧← to answer\n  Other status", PromptPendingQuestion},
		{"• Queued follow-up inputs\n  ? 1 question\n    ⇧← to answer\n• Done.", ""},
		{"• Example\n  › Type your answer\n  enter submit ⇧→ main prompt", ""},
	} {
		_, kind, _, _ := observeTerminalPrompt(tc.screen, "codex", "working", "herdr", 1, false)
		if kind != tc.want {
			t.Errorf("%q got %q want %q", tc.screen, kind, tc.want)
		}
	}
}

func TestQuestionRejectsThreadSwitchWithIdenticalSequence(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = func(_ string, args ...string) *exec.Cmd {
		return exec.Command("printf", "%s", `{"result":{"agent":{"agent":"codex","terminal_id":"terminal","state_change_seq":7,"agent_session":{"kind":"id","value":"current"}}}}`)
	}
	status := AgentStatus{PaneID: "pane", TerminalID: "terminal", StateSeq: 7, NativeSession: NativeSession{Agent: "codex", Kind: "id", Value: "previous"}}
	if MatchesPromptVersion(status) {
		t.Fatal("accepted different thread")
	}
	status.NativeSession.Value = "current"
	if !MatchesPromptVersion(status) {
		t.Fatal("rejected matching thread")
	}
}
