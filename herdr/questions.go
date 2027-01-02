package herdr

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var codexQuestionHint = regexp.MustCompile(`(?i)^(?:tab (?:or esc )?to (?:add|clear) notes|option \d+/\d+|←/→ to navigate questions)\b`)
var asyncOptionCount = regexp.MustCompile(`(?i)\boption \d+/(\d+)\b`)
var codexReplySubmit = regexp.MustCompile(`(?i)(?:^|\|\s*)enter (?:submit\b|to submit (?:answer|all)\b)`)
var codexApprovalTitle = regexp.MustCompile(`(?i)^(?:would you like to (?:run|make|apply|allow|execute|grant|send input)\b|do you want to approve network access\b)`)

const asyncQuestionReadHint = "Scroll to read the entire option"

func readPane(bin, id string) string {
	return readPaneContext(context.Background(), bin, id)
}

func readPaneContext(ctx context.Context, bin, id string) string {
	// Both sources are passive and leave the active viewport untouched.
	raw, err := terminalExecContext(ctx, bin, "pane", "read", id, "--source", "detection").Output()
	if err != nil || len(raw) == 0 {
		raw, err = terminalExecContext(ctx, bin, "pane", "read", id, "--source", "visible").Output()
		if err != nil {
			return ""
		}
	}
	return string(raw)
}

func promptLines(output string) ([]string, []bool) {
	raw := strings.Split(output, "\n")
	lines := make([]string, 0, len(raw))
	blockStarts := make([]bool, 0, len(raw))
	startsBlock := true
	for _, row := range raw {
		line := strings.TrimSpace(row)
		if line == "" {
			startsBlock = true
			continue
		}
		lines = append(lines, line)
		blockStarts = append(blockStarts, startsBlock)
		startsBlock = false
	}
	return lines, blockStarts
}

func parseQuestionChoices(lines []string, blockStarts []bool, footer []string, asynchronous bool) (string, []PromptOption, bool) {
	canSubmit := false
	for _, line := range footer {
		canSubmit = canSubmit || codexReplySubmit.MatchString(line)
	}
	for len(lines) > 1 && codexQuestionHint.MatchString(lines[len(lines)-1]) {
		footer = append([]string{lines[len(lines)-1]}, footer...)
		lines = lines[:len(lines)-1]
	}
	lines = append([]string(nil), lines...)
	lines[0], _, _ = strings.Cut(lines[0], " · auto-resolves in ")
	full := strings.Join(lines, "\n")

	// Codex renders a blank row before the option list. Use the block with the
	// picker cursor so numbered instructions above it remain part of the question.
	firstOption := 1
	blockStart := 0
	for i := 1; i < len(lines); i++ {
		if blockStarts[i] {
			blockStart = i
		}
		if blockStart > 1 && strings.HasPrefix(lines[i], "› ") &&
			numberedOptionLineRegex.MatchString(lines[i]) && numberedOptionLineRegex.MatchString(lines[blockStart]) {
			firstOption = blockStart
		}
	}
	var options []PromptOption
	start := len(lines)
	previous := 0
	selected := 0
	for i, line := range lines[firstOption:] {
		if match := numberedOptionLineRegex.FindStringSubmatch(line); match != nil {
			key := match[1] + match[2]
			number, _ := strconv.Atoi(key)
			if number <= previous || len(key) != 1 {
				return full, nil, false
			}
			previous = number
			if menuCursorPrefixRegex.MatchString(line) {
				selected = number
			}
			if len(options) == 0 {
				start = i + firstOption
			}
			options = append(options, PromptOption{Key: key, Label: match[3]})
		} else if len(options) > 0 {
			options[len(options)-1].Label += "\n" + line
		}
	}
	if len(options) == 0 {
		for i, line := range lines[1:] {
			placeholder := strings.TrimSpace(strings.TrimLeft(line, "›❯ "))
			if placeholder == "Type your answer (optional)" || placeholder == "Type your answer" {
				return strings.Join(lines[:i+1], "\n"), nil, canSubmit
			}
		}
		return full, nil, false
	}
	footerText := strings.Join(footer, " ")
	if asynchronous {
		total := previous
		if match := asyncOptionCount.FindStringSubmatch(footerText); match != nil {
			total, _ = strconv.Atoi(match[1])
		}
		last := &options[len(options)-1]
		label, _, _ := strings.Cut(last.Label, "\n")
		if previous == total && (customAnswerLabel(label) || label == "Other" || label == "None of the above") {
			if selected == total {
				return strings.Join(lines[:start], "\n"), nil, canSubmit
			}
			last.Manual = true
		}
	}
	// The older question form routes numeric keys to its notes field when active.
	if !asynchronous {
		if strings.Contains(footerText, "to clear notes") {
			return strings.Join(lines[:start], "\n"), nil, canSubmit
		}
		if selected > 0 && canSubmit && strings.Contains(footerText, "tab to add notes") {
			options = append(options, PromptOption{Key: "notes", Label: "Add notes", Manual: true})
		}
	}
	return strings.Join(lines[:start], "\n"), options, false
}

// codexApproval reads the active picker, where an option may wrap over several rows.
func codexApproval(output string) (string, []PromptOption, int) {
	lines := choiceLines(output)
	if len(lines) < 4 || !strings.HasPrefix(strings.ToLower(lines[len(lines)-1]), "press enter to confirm") {
		return "", nil, -1
	}
	for heading := len(lines) - 2; heading >= 0; heading-- {
		if !codexApprovalTitle.MatchString(lines[heading]) {
			continue
		}
		rows := numberedChoiceRows(lines[heading+1:len(lines)-1], choiceLabel)
		if len(rows) < 2 {
			return strings.Join(lines[heading:len(lines)-1], "\n"), nil, -1
		}
		start := heading + 1
		focus := -1
		options := make([]PromptOption, 0, len(rows))
		for i, row := range rows {
			line := start + row
			match := choiceLabel.FindStringSubmatch(lines[line])
			if match[1] != "" {
				if focus >= 0 {
					return strings.Join(lines[heading:len(lines)-1], "\n"), nil, -1
				}
				focus = i
			}
			end := len(lines) - 1
			if i+1 < len(rows) {
				end = start + rows[i+1]
			}
			label := strings.Join(append([]string{match[3]}, lines[line+1:end]...), " ")
			options = append(options, PromptOption{Key: match[2], Label: label, Style: detectOptionStyle(label, match[2])})
		}
		if focus < 0 {
			return strings.Join(lines[heading:len(lines)-1], "\n"), nil, -1
		}
		return strings.Join(lines[heading:start+rows[0]], "\n"), options, focus
	}
	return "", nil, -1
}

// UsesQuestionAction reports whether a prompt is controlled through validated question actions.
func UsesQuestionAction(kind string) bool {
	return IsCodexQuestion(kind) || kind == PromptCodexApproval || kind == PromptAgyChoice || kind == PromptCursorChoice || kind == PromptMultipleChoice ||
		kind == PromptChoiceReview || kind == PromptNumberedChoice || kind == PromptTerminalContinue
}

// IsCodexQuestion reports whether an interactive question uses Codex's question form.
func IsCodexQuestion(kind string) bool {
	return kind == PromptPendingQuestion || kind == PromptCodexChoice || kind == PromptCodexReply
}

func idleCodexComposer(lines []string) bool {
	model := false
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		switch {
		case line == "› Ask Codex to do anything":
			return model
		case codexScreenModel.MatchString(line):
			model = true
		case tuiBorderRegex.MatchString(line), codexQuestionFooter.MatchString(line), tuiFooterHintRegex.MatchString(line):
		default:
			return false
		}
	}
	return false
}

func analyzePanePrompt(output, agent, state string, blocked bool) (bool, string, string, []PromptOption) {
	if strings.EqualFold(agent, "codex") {
		output = withoutCodexSidebar(output)
		if prompt, options, focus := codexApproval(output); prompt != "" {
			if focus < 0 {
				return true, PromptTerminalReview, prompt, nil
			}
			return true, PromptCodexApproval, prompt, options
		}
	}
	if menu, ok := parseMultipleChoice(output, agent); ok {
		return true, PromptMultipleChoice, menu.prompt, menu.options
	}
	if review := openCodeChoiceReview(output, agent); review != "" {
		return true, PromptChoiceReview, review, []PromptOption{{Key: "submit", Label: "Submit answers"}}
	}
	if review, _ := claudeChoiceReview(output, agent); review != "" {
		return true, PromptChoiceReview, review, []PromptOption{{Key: "submit", Label: "Submit answers"}}
	}
	if menu, ok := claudeQuestionMenu(output, agent); ok {
		return true, PromptCursorChoice, menu.prompt, menu.options
	}
	if prompt, options := openCodeNumberedChoice(output, agent); len(options) != 0 {
		return true, PromptNumberedChoice, prompt, options
	}
	switch strings.ToLower(agent) {
	case "", "vibe", "mistral-vibe":
		if prompt, options := vibeNumberedChoice(output); len(options) != 0 {
			if agent == "" {
				return true, PromptTerminalReview, prompt, nil
			}
			return true, PromptNumberedChoice, prompt, options
		}
	}
	// The main composer replaces expanded controls. A collapsed queue
	// can still be active directly above it, even while work continues.
	if strings.EqualFold(agent, "codex") {
		lines := strings.Split(lastNonEmptyLines(output, 10), "\n")
		if idleCodexComposer(lines) {
			if pending := pendingQuestionText(lines); pending != "" {
				return true, PromptPendingQuestion, pending, nil
			}
			return false, "", "", nil
		}
	}
	waiting, kind, prompt, options := analyzePrompt(output, state, blocked)
	if kind == "question" && strings.EqualFold(agent, "codex") && questionFormVisible(output) {
		return true, PromptTerminalReview, prompt, nil
	}
	// Generic prompt extraction can include the preceding user turn as context.
	// Only expose the following response as an agent question.
	if waiting && strings.EqualFold(agent, "codex") && len(options) == 0 && (kind == "question" || kind == "confirm") {
		lines := strings.Split(prompt, "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			if !strings.HasPrefix(lines[i], "› ") {
				continue
			}
			response := lines[i+1:]
			if start := slices.IndexFunc(response, codexScreenBullet.MatchString); start >= 0 {
				prompt = strings.Join(response[start:], "\n")
				break
			}
			if blocked {
				return true, PromptTerminalReview, "", nil
			}
			return false, "", "", nil
		}
	}
	if waiting && len(options) > 0 && agySelectedOption(output, options) >= 0 {
		switch strings.ToLower(agent) {
		case "agy":
			return true, PromptAgyChoice, extractQuestionBlock(strings.Split(prompt, "\n")), options
		case "claude", "vibe", "mistral-vibe", "opencode":
			if !mentionsMultipleChoice(output) {
				return true, PromptCursorChoice, extractQuestionBlock(strings.Split(prompt, "\n")), options
			}
		}
	}
	if waiting && (mentionsMultipleChoice(output) || openCodePermission(output, agent)) {
		return true, PromptTerminalReview, prompt, nil
	}
	return waiting, kind, prompt, options
}

func agySelectedOption(output string, options []PromptOption) int {
	var lines []string
	for _, row := range strings.Split(output, "\n") {
		if line := strings.TrimSpace(row); line != "" {
			lines = append(lines, line)
		}
	}
	for len(lines) > 0 && isTUIChromeLine(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	menu, start, end := extractMenuOptions(lines)
	// Inline hotkeys have no cursor. They use the existing action path.
	if end-start != len(options) || len(menu) != len(options) {
		return -1
	}
	selected := -1
	for i, option := range menu {
		if option != options[i] {
			return -1
		}
		if menuCursorPrefixRegex.MatchString(lines[start+i]) {
			if selected >= 0 {
				return -1
			}
			selected = i
		}
	}
	return selected
}

// QuestionActionID binds a web action to the question and options shown in its snapshot.
func QuestionActionID(kind, prompt string, options []PromptOption) string {
	if !UsesQuestionAction(kind) {
		return ""
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "%q:%q", kind, strings.Join(strings.Fields(prompt), " "))
	for _, option := range options {
		fmt.Fprintf(hash, ":%q:%q:%t:%t", option.Key, strings.Join(strings.Fields(option.Label), " "), option.Selected, option.Manual)
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

var ErrQuestionChanged = errors.New("the question is no longer available")
var ErrQuestionUnchanged = errors.New("the agent did not advance the question")
var ErrQuestionOptionClipped = errors.New("Codex requires the entire option to be visible")

var questionActions sync.Map

// SendQuestionAction opens a collapsed form or applies a choice to the observed form.
func SendQuestionAction(paneID, expectedID, choice string) error {
	return SendObservedQuestion(paneID, expectedID, choice, false, AgentStatus{})
}

// SendQuestionReply answers the observed write-in editor with literal text.
func SendQuestionReply(paneID, expectedID, reply string) error {
	return SendObservedQuestion(paneID, expectedID, reply, true, AgentStatus{})
}

// MatchesPromptVersion checks Herdr's authoritative lifecycle marker when available.
func MatchesPromptVersion(observed AgentStatus) bool {
	if observed.StateSeq == 0 && observed.NativeSession.Value == "" {
		return true
	}
	current, ok := readPromptVersion(FindHerdrBinary(), observed.PaneID)
	return ok && current.TerminalID == observed.TerminalID && current.StateSeq == observed.StateSeq && current.NativeSession == observed.NativeSession
}

func readPromptVersion(binary, paneID string) (AgentStatus, bool) {
	var response struct {
		Result struct {
			Agent struct {
				Agent         string        `json:"agent"`
				NativeSession NativeSession `json:"agent_session"`
				TerminalID    string        `json:"terminal_id"`
				StateSeq      uint64        `json:"state_change_seq"`
			} `json:"agent"`
		} `json:"result"`
	}
	raw, err := terminalExec(binary, "agent", "get", paneID).Output()
	if err != nil || json.Unmarshal(raw, &response) != nil {
		return AgentStatus{}, false
	}
	agent := response.Result.Agent
	if agent.TerminalID == "" || (agent.StateSeq == 0 && agent.NativeSession.Value == "") {
		return AgentStatus{}, false
	}
	return AgentStatus{TerminalID: agent.TerminalID, StateSeq: agent.StateSeq, NativeSession: sessionForAgent(agent.NativeSession, agent.Agent)}, true
}

// SendObservedQuestion validates the form and its backend lifecycle before writing input.
func SendObservedQuestion(paneID, expectedID, choice string, reply bool, observed AgentStatus) error {
	return SendObservedQuestionContext(context.Background(), paneID, expectedID, choice, reply, observed)
}

func SendObservedQuestionContext(ctx context.Context, paneID, expectedID, choice string, reply bool, observed AgentStatus) error {
	activePaneMu.RLock()
	meta := knownPanes[paneID]
	activePaneMu.RUnlock()
	if meta.backend != "herdr" || expectedID == "" || !meta.isAgent {
		return ErrQuestionChanged
	}

	if _, busy := questionActions.LoadOrStore(paneID, struct{}{}); busy {
		return ErrQuestionChanged
	}
	defer questionActions.Delete(paneID)
	bin := FindHerdrBinary()
	output := readPaneContext(ctx, bin, paneID)
	_, kind, prompt, options := analyzePanePrompt(output, meta.agent, "", false)
	if observed.PromptType == PromptTerminalContinue {
		_, kind, prompt, options = observeTerminalPrompt(output, meta.agent, observed.AgentState, "herdr", observed.StateSeq, true)
	}
	if QuestionActionID(kind, prompt, options) != expectedID || reply != (kind == PromptCodexReply) ||
		((IsCodexQuestion(kind) || kind == PromptCodexApproval) && !strings.EqualFold(meta.agent, "codex")) {
		return ErrQuestionChanged
	}
	var keys []string
	openingEditor := false
	if kind == PromptTerminalContinue {
		if choice == "continue" {
			keys = []string{"enter"}
		}
	} else if kind == PromptCodexApproval {
		_, _, focus := codexApproval(output)
		for i, option := range options {
			if option.Key == choice {
				keys = append(cursorKeys(nil, focus, i), "enter")
				break
			}
		}
	} else if kind == PromptPendingQuestion && choice == "open" {
		keys = []string{"shift+left"}
	} else if kind == PromptCodexChoice || kind == PromptNumberedChoice {
		for _, option := range options {
			if option.Key == choice {
				if option.Key == "notes" {
					keys = []string{"tab"}
					openingEditor = true
				} else if kind == PromptCodexChoice && option.Manual {
					keys = codexWriteInKeys(output, options)
					openingEditor = true
				} else {
					keys = []string{option.Key}
				}
				break
			}
		}
	} else if kind == PromptAgyChoice || kind == PromptCursorChoice {
		selected := agySelectedOption(output, options)
		if menu, ok := claudeQuestionMenu(output, meta.agent); ok {
			selected = menu.focus
		}
		for target, option := range options {
			if option.Key != choice || selected < 0 {
				continue
			}
			for ; selected < target; selected++ {
				keys = append(keys, "down")
			}
			for ; selected > target; selected-- {
				keys = append(keys, "up")
			}
			keys = append(keys, "enter")
			break
		}
	} else if kind == PromptMultipleChoice {
		keys = []string{"enter"}
	} else if kind == PromptChoiceReview && choice == "submit" {
		_, focus := claudeChoiceReview(output, meta.agent)
		keys = append(cursorKeys(nil, max(0, focus), 0), "enter")
	}
	if len(keys) == 0 && !reply {
		return ErrQuestionChanged
	}
	if !MatchesPromptVersion(observed) || ctx.Err() != nil {
		return ErrQuestionChanged
	}

	if reply {
		// Herdr delivers a bracketed paste followed by Enter to this editor in one operation.
		if err := terminalExecContext(ctx, bin, "pane", "run", paneID, choice).Run(); err != nil {
			return err
		}
	} else if kind == PromptMultipleChoice {
		if err := sendMultipleChoice(ctx, bin, paneID, meta.agent, output, choice); err != nil {
			return err
		}
	} else if err := sendQuestionKeysContext(ctx, bin, paneID, keys); err != nil {
		return err
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for ctx.Err() == nil && time.Now().Before(deadline) {
		output := readPaneContext(ctx, bin, paneID)
		if output != "" {
			if kind == PromptCodexChoice && !openingEditor && strings.Contains(output, asyncQuestionReadHint) {
				return ErrQuestionOptionClipped
			}
			waiting, currentKind, currentPrompt, currentOptions := analyzePanePrompt(output, meta.agent, "", false)
			switch {
			case kind == PromptTerminalContinue:
				if current, ok := readPromptVersion(bin, paneID); ok &&
					current.TerminalID == observed.TerminalID && current.StateSeq > observed.StateSeq {
					_, nextKind, nextPrompt, nextOptions := observeTerminalPrompt(output, meta.agent, observed.AgentState, "herdr", current.StateSeq, true)
					if QuestionActionID(nextKind, nextPrompt, nextOptions) != expectedID {
						return nil
					}
				}
			case openingEditor:
				if currentKind == PromptCodexReply && currentPrompt == prompt {
					return nil
				}
			case kind == PromptPendingQuestion:
				if currentKind == PromptCodexChoice || currentKind == PromptCodexReply ||
					(currentKind == "question" && questionFormVisible(output)) {
					return nil
				}
			case reply:
				if !questionFormVisible(output) || (currentKind == PromptCodexReply && currentPrompt != prompt) ||
					(currentKind == PromptCodexChoice && currentPrompt != prompt) {
					return nil
				}
			case kind == PromptMultipleChoice:
				if !waiting || (UsesQuestionAction(currentKind) && currentKind != kind) ||
					(currentKind == PromptMultipleChoice && currentPrompt != prompt) {
					return nil
				}
			default:
				if !waiting || (UsesQuestionAction(currentKind) && currentKind != kind) ||
					(currentKind == "question" && questionFormVisible(output)) || (currentKind == kind &&
					QuestionActionID(currentKind, currentPrompt, currentOptions) != expectedID) {
					return nil
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return ErrQuestionUnchanged
}

func codexWriteInKeys(output string, options []PromptOption) []string {
	// The write-in row is the last option. Require the visible cursor and the
	// matching label so navigation never starts in the main composer.
	lines := choiceLines(output)
	for i := len(lines) - 1; i >= 0; i-- {
		match := numberedOptionLineRegex.FindStringSubmatch(lines[i])
		if match == nil || !menuCursorPrefixRegex.MatchString(lines[i]) {
			continue
		}
		for index, option := range options {
			label, _, _ := strings.Cut(option.Label, "\n")
			if option.Key == match[1]+match[2] && label == match[3] {
				return cursorKeys(nil, index, len(options)-1)
			}
		}
		return nil
	}
	return nil
}

func questionFormVisible(output string) bool {
	lines, blockStarts := promptLines(output)
	prompt, _, _ := questionOverlay(lines, blockStarts)
	return prompt != ""
}
