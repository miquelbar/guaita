package herdr

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type multipleChoice struct {
	prompt  string
	options []PromptOption
	focus   int
	mode    string
}

var (
	checkboxLine = regexp.MustCompile(`^(?:([>❯›»])\s*)?(\d+)\.\s+\[([ xX✓✔])\]\s+(.+)$`)
	choiceLabel  = regexp.MustCompile(`^(?:([>❯›»])\s*)?(\d+)\.\s+(.+)$`)
	vibeSubmit   = regexp.MustCompile(`(?i)^(?:submit|next)\s*→$`)
)

func choiceLines(output string) []string {
	var lines []string
	for _, row := range strings.Split(output, "\n") {
		row = strings.Trim(row, " \t\r│┃║▎")
		if row != "" {
			lines = append(lines, row)
		}
	}
	return lines
}

func mentionsMultipleChoice(output string) bool {
	lines := choiceLines(output)
	tail := strings.ToLower(strings.Join(lines[max(0, len(lines)-10):], " "))
	return strings.Contains(tail, "space/enter toggle") || strings.Contains(tail, "select all that apply") ||
		strings.Contains(tail, "space to toggle") || strings.Contains(tail, "enter toggle")
}

func openCodeChoiceReview(output, agent string) string {
	if !strings.EqualFold(agent, "opencode") {
		return ""
	}
	lines := choiceLines(output)
	footer := -1
	for i := len(lines) - 1; i >= max(0, len(lines)-3); i-- {
		line := strings.ToLower(lines[i])
		if strings.Contains(line, "enter submit") && strings.Contains(line, "esc dismiss") {
			footer = i
			break
		}
	}
	if footer < 2 {
		return ""
	}
	for i := footer - 1; i >= max(0, footer-18); i-- {
		if lines[i] == "Review" || (strings.HasPrefix(lines[i], "◆ ") && strings.HasSuffix(lines[i], " Review")) {
			if footer-i > 1 && strings.Contains(strings.Join(lines[i+1:footer], " "), ":") {
				return strings.Join(lines[i:footer], "\n")
			}
			break
		}
	}
	return ""
}

func claudeChoiceReview(output, agent string) (string, int) {
	if !strings.EqualFold(agent, "claude") {
		return "", -1
	}
	lines := choiceLines(output)
	for i := len(lines) - 1; i >= max(0, len(lines)-3); i-- {
		cancel := choiceLabel.FindStringSubmatch(lines[i])
		if i < 2 || cancel == nil || cancel[2] != "2" || cancel[3] != "Cancel" {
			continue
		}
		submit := choiceLabel.FindStringSubmatch(lines[i-1])
		if submit == nil || submit[2] != "1" || submit[3] != "Submit answers" ||
			lines[i-2] != "Ready to submit your answers?" || (submit[1] == "") == (cancel[1] == "") {
			return "", -1
		}
		for j := i - 3; j >= max(0, i-22); j-- {
			if lines[j] == "Review your answers" {
				focus := 0
				if cancel[1] != "" {
					focus = 1
				}
				return strings.Join(lines[j:i-2], "\n"), focus
			}
		}
	}
	return "", -1
}

func openCodePermission(output, agent string) bool {
	if !strings.EqualFold(agent, "opencode") {
		return false
	}
	lines := choiceLines(output)
	tail := strings.ToLower(strings.Join(lines[max(0, len(lines)-5):], " "))
	return strings.Contains(tail, "allow once") && strings.Contains(tail, "allow always") &&
		strings.Contains(tail, "reject") && strings.Contains(tail, "enter confirm")
}

func openCodeNumberedChoice(output, agent string) (string, []PromptOption) {
	if !strings.EqualFold(agent, "opencode") || mentionsMultipleChoice(output) {
		return "", nil
	}
	lines := choiceLines(output)
	for i := len(lines) - 1; i >= max(0, len(lines)-3); i-- {
		footer := strings.ToLower(lines[i])
		if !strings.Contains(footer, "↑↓ select") || !strings.Contains(footer, "esc dismiss") ||
			!(strings.Contains(footer, "enter submit") || strings.Contains(footer, "enter confirm") || strings.Contains(footer, "enter choose")) {
			continue
		}
		rows := numberedChoiceRows(lines[:i], choiceLabel)
		if len(rows) < 2 || rows[0] == 0 {
			return "", nil
		}
		options := make([]PromptOption, 0, len(rows))
		for _, row := range rows {
			part := choiceLabel.FindStringSubmatch(lines[row])
			if !customAnswerLabel(part[3]) {
				options = append(options, PromptOption{Key: part[2], Label: part[3]})
			}
		}
		return lines[rows[0]-1], options
	}
	return "", nil
}

func customAnswerLabel(text string) bool {
	text = strings.TrimRight(strings.TrimSpace(strings.TrimSuffix(text, " ✓")), ".…")
	return strings.EqualFold(text, "Type your own answer") || strings.EqualFold(text, "Type something") ||
		strings.EqualFold(text, "Type your answer")
}

func vibeNumberedChoice(output string) (string, []PromptOption) {
	lines := choiceLines(output)
	if len(lines) > 0 && strings.Contains(lines[len(lines)-1], " ctx ") {
		lines = lines[:len(lines)-1]
	}
	if len(lines) < 6 || !strings.HasPrefix(lines[len(lines)-1], "└") {
		return "", nil
	}
	footerIndex := len(lines) - 2
	footer := strings.ToLower(lines[footerIndex])
	if !strings.Contains(footer, "↑↓/jk navigate") || !strings.Contains(footer, "enter select") ||
		!strings.Contains(footer, "esc cancel") {
		return "", nil
	}
	rows := numberedChoiceRows(lines[:footerIndex], choiceLabel)
	if len(rows) < 3 || rows[0] < 2 || !strings.HasPrefix(lines[rows[0]-2], "┌") ||
		!customAnswerLabel(choiceLabel.FindStringSubmatch(lines[rows[len(rows)-1]])[3]) {
		return "", nil
	}
	return lines[rows[0]-1], numberedOptionLabels(lines, rows)
}

func numberedOptionLabels(lines []string, rows []int) []PromptOption {
	options := make([]PromptOption, 0, len(rows)-1)
	for i, row := range rows[:len(rows)-1] {
		match := choiceLabel.FindStringSubmatch(lines[row])
		label := strings.Join(append([]string{match[3]}, lines[row+1:rows[i+1]]...), "\n")
		options = append(options, PromptOption{Key: match[2], Label: label})
	}
	return options
}

func claudeQuestionMenu(output, agent string) (multipleChoice, bool) {
	if !strings.EqualFold(agent, "claude") || mentionsMultipleChoice(output) {
		return multipleChoice{}, false
	}
	lines := choiceLines(output)
	if len(lines) == 0 {
		return multipleChoice{}, false
	}
	footer := strings.ToLower(lines[len(lines)-1])
	if !strings.Contains(footer, "enter to select") || !strings.Contains(footer, "↑/↓ to navigate") ||
		!strings.Contains(footer, "esc to cancel") {
		return multipleChoice{}, false
	}
	rows := numberedChoiceRows(lines[:len(lines)-1], choiceLabel)
	if len(rows) < 3 || rows[0] == 0 {
		return multipleChoice{}, false
	}
	menu := multipleChoice{prompt: lines[rows[0]-1], focus: -1}
	manualRow := -1
	for index, row := range rows {
		match := choiceLabel.FindStringSubmatch(lines[row])
		if match[1] != "" {
			if menu.focus >= 0 {
				return multipleChoice{}, false
			}
			menu.focus = index
		}
		switch {
		case manualRow >= 0:
			// Footer controls come after the native free-text option.
			if !strings.EqualFold(match[3], "Chat about this") {
				return multipleChoice{}, false
			}
		case customAnswerLabel(match[3]):
			manualRow = index
		}
	}
	if menu.focus < 0 || manualRow < 2 {
		return multipleChoice{}, false
	}
	menu.options = numberedOptionLabels(lines, rows[:manualRow+1])
	return menu, true
}

func numberedChoiceRows(lines []string, pattern *regexp.Regexp) []int {
	var rows []int
	next := 0
	for i := len(lines) - 1; i >= max(0, len(lines)-40); i-- {
		parts := pattern.FindStringSubmatch(lines[i])
		if parts == nil {
			continue
		}
		key, _ := strconv.Atoi(parts[2])
		if key == 0 || key > 9 || (next != 0 && key != next-1) {
			return nil
		}
		rows = append(rows, i)
		if key == 1 {
			for left, right := 0, len(rows)-1; left < right; left, right = left+1, right-1 {
				rows[left], rows[right] = rows[right], rows[left]
			}
			return rows
		}
		next = key
	}
	return nil
}

func parseMultipleChoice(output, agent string) (multipleChoice, bool) {
	lines := choiceLines(output)
	if len(lines) < 4 {
		return multipleChoice{}, false
	}
	footer := strings.ToLower(strings.Join(lines[max(0, len(lines)-3):], " "))
	menu := multipleChoice{focus: -1}
	switch strings.ToLower(agent) {
	case "vibe", "mistral-vibe":
		if !strings.Contains(footer, "space/enter toggle") {
			return menu, false
		}
		menu.mode = "vibe"
	case "opencode":
		if !strings.Contains(footer, "tab") ||
			!(strings.Contains(footer, "enter toggle") || strings.Contains(footer, "enter choose")) {
			return menu, false
		}
		menu.mode = "review"
	case "claude":
		if !strings.Contains(footer, "enter to select") || !strings.Contains(footer, "esc to cancel") ||
			!strings.Contains(output, "✔ Submit") {
			return menu, false
		}
		menu.mode = "claude"
	case "agy":
		if !(strings.Contains(footer, "space to toggle") || strings.Contains(footer, "space toggle")) ||
			!(strings.Contains(footer, "enter to submit") || strings.Contains(footer, "enter submit")) {
			return menu, false
		}
		menu.mode = "cursor"
	default:
		return menu, false
	}

	// Work back from the live controls. A new numbered block later in the
	// terminal must never reuse checkbox state from a previous question.
	rows := numberedChoiceRows(lines, checkboxLine)
	if len(rows) < 2 || rows[0] == 0 {
		return menu, false
	}
	if after := rows[len(rows)-1] + 1; menu.mode == "vibe" && (after >= len(lines) || !vibeSubmit.MatchString(lines[after])) {
		return menu, false
	}

	for i, row := range rows {
		match := checkboxLine.FindStringSubmatch(lines[row])
		if match[1] != "" {
			if menu.focus >= 0 {
				return menu, false
			}
			menu.focus = i
		}
		menu.options = append(menu.options, PromptOption{
			Key: match[2], Label: match[4], Selected: match[3] != " ", Manual: customAnswerLabel(match[4]),
		})
	}
	if menu.mode == "vibe" && menu.focus == -1 {
		menu.focus = len(menu.options)
	}
	if (menu.mode == "cursor" || menu.mode == "claude") && menu.focus < 0 {
		return menu, false
	}
	menu.prompt = lines[rows[0]-1]
	return menu, true
}

func sendQuestionKeys(bin, pane string, keys []string) error {
	return sendQuestionKeysContext(context.Background(), bin, pane, keys)
}

func sendQuestionKeysContext(ctx context.Context, bin, pane string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	return terminalExecContext(ctx, bin, append([]string{"pane", "send-keys", pane}, keys...)...).Run()
}

func cursorKeys(keys []string, from, to int) []string {
	for ; from < to; from++ {
		keys = append(keys, "down")
	}
	for ; from > to; from-- {
		keys = append(keys, "up")
	}
	return keys
}

func sendMultipleChoice(ctx context.Context, bin, pane, agent, output, selection string) error {
	menu, ok := parseMultipleChoice(output, agent)
	if !ok {
		return ErrQuestionChanged
	}
	wanted := make(map[string]bool)
	for _, key := range strings.Split(selection, ",") {
		number, err := strconv.Atoi(key)
		if err != nil || number < 1 || number > len(menu.options) || key != menu.options[number-1].Key || wanted[key] {
			return ErrQuestionChanged
		}
		if menu.options[number-1].Manual {
			return ErrQuestionChanged
		}
		wanted[key] = true
	}
	var keys []string
	focus := menu.focus
	for i, option := range menu.options {
		if option.Manual {
			wanted[option.Key] = option.Selected
			continue
		}
		if wanted[option.Key] == option.Selected {
			continue
		}
		if menu.mode == "cursor" || menu.mode == "claude" {
			keys = cursorKeys(keys, focus, i)
			if menu.mode == "claude" {
				keys = append(keys, "enter")
			} else {
				keys = append(keys, "space")
			}
			focus = i
		} else {
			keys = append(keys, option.Key)
		}
	}
	if err := sendQuestionKeysContext(ctx, bin, pane, keys); err != nil {
		return err
	}

	// Verify the exact visible selection again before pressing a submit key.
	deadline := time.Now().Add(time.Second)
	for ctx.Err() == nil && time.Now().Before(deadline) {
		current, ok := parseMultipleChoice(readPaneContext(ctx, bin, pane), agent)
		if !ok || current.prompt != menu.prompt || len(current.options) != len(menu.options) {
			return ErrQuestionUnchanged
		}
		matched := true
		for i, option := range current.options {
			if option.Label != menu.options[i].Label {
				return ErrQuestionUnchanged
			}
			matched = matched && option.Selected == wanted[option.Key]
		}
		if matched {
			switch menu.mode {
			case "vibe":
				return sendQuestionKeysContext(ctx, bin, pane, append(cursorKeys(nil, current.focus, len(menu.options)), "enter"))
			case "review":
				// OpenCode shows a separate review, or advances to the next field.
				// Let the user explicitly confirm the summary in its own frame.
				return sendQuestionKeysContext(ctx, bin, pane, []string{"tab"})
			case "claude":
				return sendQuestionKeysContext(ctx, bin, pane, []string{"right"})
			default:
				return sendQuestionKeysContext(ctx, bin, pane, []string{"enter"})
			}
		}
		time.Sleep(80 * time.Millisecond)
	}
	return ErrQuestionUnchanged
}
