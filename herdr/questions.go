package herdr

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var codexQuestionHint = regexp.MustCompile(`(?i)^(?:tab (?:or esc )?to (?:add|clear) notes|option \d+/\d+|←/→ to navigate questions)\b`)
var asyncOptionCount = regexp.MustCompile(`(?i)\boption \d+/(\d+)\b`)

const asyncQuestionReadHint = "Scroll to read the entire option"

func readPane(bin, id string) string {
	// Both sources are passive and leave the active viewport untouched.
	raw, err := execCommand(bin, "pane", "read", id, "--source", "detection").Output()
	if err != nil || len(raw) == 0 {
		raw, _ = execCommand(bin, "pane", "read", id, "--source", "visible").Output()
	}
	return string(raw)
}

func parseQuestionChoices(lines, footer []string, asynchronous bool) (string, []PromptOption) {
	for len(lines) > 1 && codexQuestionHint.MatchString(lines[len(lines)-1]) {
		footer = append([]string{lines[len(lines)-1]}, footer...)
		lines = lines[:len(lines)-1]
	}
	lines = append([]string(nil), lines...)
	lines[0], _, _ = strings.Cut(lines[0], " · auto-resolves in ")
	full := strings.Join(lines, "\n")
	var options []PromptOption
	start := len(lines)
	previous := 0
	selected := 0
	for i, line := range lines[1:] {
		if match := numberedOptionLineRegex.FindStringSubmatch(line); match != nil {
			key := match[1] + match[2]
			number, _ := strconv.Atoi(key)
			if number <= previous || len(key) != 1 {
				return full, nil
			}
			previous = number
			if menuCursorPrefixRegex.MatchString(line) {
				selected = number
			}
			if len(options) == 0 {
				start = i + 1
			}
			options = append(options, PromptOption{Key: key, Label: match[3]})
		} else if len(options) > 0 {
			options[len(options)-1].Label += "\n" + line
		}
	}
	if len(options) == 0 {
		return full, nil
	}
	footerText := strings.Join(footer, " ")
	if asynchronous {
		total := previous
		if match := asyncOptionCount.FindStringSubmatch(footerText); match != nil {
			total, _ = strconv.Atoi(match[1])
		}
		// Codex places its write-in editor in the last row and routes digits to that editor.
		if selected == total {
			return strings.Join(lines[:start], "\n"), nil
		}
	}
	// The older question form routes numeric keys to its notes field when active.
	if strings.Contains(footerText, "to clear notes") {
		return full, nil
	}
	return strings.Join(lines[:start], "\n"), options
}

// UsesQuestionAction reports whether a prompt is controlled through validated question actions.
func UsesQuestionAction(kind string) bool {
	return IsCodexQuestion(kind) || kind == PromptAgyChoice || kind == PromptCursorChoice || kind == PromptMultipleChoice ||
		kind == PromptChoiceReview || kind == PromptNumberedChoice
}

// IsCodexQuestion reports whether an interactive question uses Codex's question form.
func IsCodexQuestion(kind string) bool {
	return kind == PromptPendingQuestion || kind == PromptCodexChoice
}

func analyzePanePrompt(output, agent, state string, blocked bool) (bool, string, string, []PromptOption) {
	if menu, ok := parseMultipleChoice(output, agent); ok {
		return true, PromptMultipleChoice, menu.prompt, menu.options
	}
	if review := openCodeChoiceReview(output, agent); review != "" {
		return true, PromptChoiceReview, review, []PromptOption{{Key: "submit", Label: "Submit answers"}}
	}
	if review, _ := claudeChoiceReview(output, agent); review != "" {
		return true, PromptChoiceReview, review, []PromptOption{{Key: "submit", Label: "Submit answers"}}
	}
	if prompt, options := openCodeNumberedChoice(output, agent); len(options) != 0 {
		return true, PromptNumberedChoice, prompt, options
	}
	waiting, kind, prompt, options := analyzePrompt(output, state, blocked)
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
		fmt.Fprintf(hash, ":%q:%q:%t", option.Key, strings.Join(strings.Fields(option.Label), " "), option.Selected)
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

var ErrQuestionChanged = errors.New("the question is no longer available")
var ErrQuestionUnchanged = errors.New("the agent did not advance the question")
var ErrQuestionOptionClipped = errors.New("Codex requires the entire option to be visible")

var questionActions = struct {
	sync.Mutex
	sent map[string]time.Time
}{sent: make(map[string]time.Time)}

// SendQuestionAction opens a collapsed form or applies a numbered choice to the observed form.
func SendQuestionAction(paneID, expectedID, choice string) error {
	activePaneMu.RLock()
	meta := knownPanes[paneID]
	activePaneMu.RUnlock()
	if meta.backend != "herdr" || expectedID == "" || !meta.isAgent {
		return ErrQuestionChanged
	}

	questionActions.Lock()
	defer questionActions.Unlock()
	bin := FindHerdrBinary()
	output := readPane(bin, paneID)
	_, kind, prompt, options := analyzePanePrompt(output, meta.agent, "", false)
	if QuestionActionID(kind, prompt, options) != expectedID ||
		(IsCodexQuestion(kind) && !strings.EqualFold(meta.agent, "codex")) {
		return ErrQuestionChanged
	}
	var keys []string
	if kind == PromptPendingQuestion && choice == "open" {
		keys = []string{"shift+left"}
	} else if kind == PromptCodexChoice || kind == PromptNumberedChoice {
		for _, option := range options {
			if option.Key == choice {
				keys = []string{option.Key}
				break
			}
		}
	} else if kind == PromptAgyChoice || kind == PromptCursorChoice {
		selected := agySelectedOption(output, options)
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
	if len(keys) == 0 {
		return ErrQuestionChanged
	}

	now := time.Now()
	for id, sent := range questionActions.sent {
		if now.Sub(sent) >= 2*time.Second {
			delete(questionActions.sent, id)
		}
	}
	request := paneID + ":" + expectedID
	if _, exists := questionActions.sent[request]; exists {
		return ErrQuestionChanged
	}
	if kind == PromptMultipleChoice {
		if err := sendMultipleChoice(bin, paneID, meta.agent, output, choice); err != nil {
			return err
		}
	} else if err := sendQuestionKeys(bin, paneID, keys); err != nil {
		return err
	}
	questionActions.sent[request] = time.Now()
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		output := readPane(bin, paneID)
		if output != "" {
			if choice != "open" && strings.Contains(output, asyncQuestionReadHint) {
				return ErrQuestionOptionClipped
			}
			waiting, currentKind, currentPrompt, currentOptions := analyzePanePrompt(output, meta.agent, "", false)
			if choice == "open" {
				if currentKind == PromptCodexChoice ||
					(currentKind == "question" && questionFormVisible(output)) {
					return nil
				}
			} else if kind == PromptMultipleChoice {
				if !waiting || (UsesQuestionAction(currentKind) && currentKind != kind) ||
					(currentKind == PromptMultipleChoice && currentPrompt != prompt) {
					return nil
				}
			} else if !waiting || (UsesQuestionAction(currentKind) && currentKind != kind) ||
				(currentKind == "question" && questionFormVisible(output)) || (currentKind == kind &&
				QuestionActionID(currentKind, currentPrompt, currentOptions) != expectedID) {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return ErrQuestionUnchanged
}

func questionFormVisible(output string) bool {
	lines := strings.FieldsFunc(output, func(ch rune) bool { return ch == '\r' || ch == '\n' })
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	prompt, _ := questionOverlay(lines)
	return prompt != ""
}
