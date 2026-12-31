package herdr

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// A marker suggests a boundary, never an author. Only corroborated rows
// become attributed messages. Captures cannot supply files or session IDs.
type captureRow struct{ hint, text string }

var (
	captureQuestion = regexp.MustCompile(`^(Question [0-9]+/[0-9]+|\? [0-9]+ questions?)`)
	captureMenu     = regexp.MustCompile(`^[0-9]+[.)]\s`)
	captureControls = regexp.MustCompile(`(?i)^(press enter to confirm|enter (select|submit|to submit)\b|↑↓ navigate.*toggle)`)
	captureDetails  = regexp.MustCompile(`(?i)^\+\s+(show details|[0-9]+ lines?\b)`)
)

func captureRows(output string, logical bool) []captureRow {
	lines := strings.Split(withoutCodexSidebar(boundCodexCapture(output)), "\n")
	width := 0
	end := len(lines)
	footer := false
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimRight(lines[i], " \r\t")
		lines[i] = line
		width = max(width, utf8.RuneCountInString(line))
		if !footer && codexScreenModel.MatchString(strings.TrimSpace(line)) {
			footer = true
			for j := i - 1; j >= 0; j-- {
				if strings.HasPrefix(lines[j], "› ") || strings.TrimSpace(lines[j]) == "›" {
					end = j
					break
				}
				if codexScreenBullet.MatchString(lines[j]) || captureQuestion.MatchString(strings.TrimSpace(lines[j])) {
					break
				}
			}
		}
	}
	lines = lines[:end]
	menu := -1
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "› "):
			menu = -1
			if captureMenu.MatchString(strings.TrimSpace(strings.TrimPrefix(line, "› "))) {
				menu = i
			}
		case codexScreenBullet.MatchString(line):
			menu = -1
		case menu >= 0 && captureControls.MatchString(strings.TrimSpace(line)):
			for menu > 0 && captureMenu.MatchString(strings.TrimSpace(lines[menu-1])) {
				menu--
			}
			clear(lines[menu : i+1])
			menu = -1
		}
	}
	var rows []captureRow
	var body strings.Builder
	hint := ""
	finish := func() {
		if hint != "" && body.Len() > 0 {
			rows = append(rows, captureRow{hint, body.String()})
		}
		body.Reset()
		hint = ""
	}
	blank := false
	previous := 0
	for i, line := range lines {
		text := strings.TrimSpace(line)
		if captureQuestion.MatchString(text) {
			break
		}
		user := strings.HasPrefix(line, "› ")
		switch {
		case user || codexScreenBullet.MatchString(line):
			finish()
			value := strings.TrimLeft(line[len("›"):], " \t")
			if user {
				if strings.HasPrefix(value, "Ask Codex to do anything") {
					continue
				}
				hint = "user"
			} else {
				if codexScreenStatus.MatchString(value) || screenProgress(lines, i, value) {
					continue
				}
				hint = "agent"
			}
			body.WriteString(value)
			blank = false
		case hint == "":
			continue
		case text == "":
			if !logical && hint == "user" {
				finish()
			}
			blank = true
			continue
		case strings.HasPrefix(text, "└ Tip:") || strings.HasPrefix(text, "Worked for ") || strings.HasPrefix(text, "Working (") || text == "Queued follow-up inputs" || captureDetails.MatchString(text) || codexScreenModel.MatchString(text):
			finish()
		case !blank && (strings.HasPrefix(line, "  └ ") || strings.HasPrefix(line, "  ├ ") || strings.HasPrefix(line, "  │ ")):
			hint = ""
			finish()
		case strings.HasPrefix(line, "  ") && (hint == "agent" || logical || (!strings.HasPrefix(line, "   ") && previous >= max(24, width-16))):
			if blank {
				body.WriteByte('\n')
			}
			body.WriteByte('\n')
			body.WriteString(line[2:])
			blank = false
		default:
			finish()
		}
		previous = utf8.RuneCountInString(line)
	}
	finish()
	return rows[max(0, len(rows)-activityCount):]
}
