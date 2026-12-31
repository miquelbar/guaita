package herdr

import (
	"crypto/sha256"
	"fmt"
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
	for _, line := range lines {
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
				if codexScreenStatus.MatchString(value) {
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

// A terminal can host several threads. Scrollback and repeated text
// cannot establish continuity. Never concatenate two acquisition windows.
func captureWindow(output, capture string) []captureRow {
	if output != "" {
		rows := captureRows(output, false)
		// A pinned, abbreviated prompt can be the only marker left above
		// an unmarked answer. Retain the visible tail as terminal text.
		if len(rows) == 1 && rows[0].hint == "user" {
			first, _, _ := strings.Cut(rows[0].text, "\n")
			if strings.HasSuffix(first, "…") {
				logical := captureRows(output, true)
				if len(logical) == 1 {
					if tail, ok := strings.CutPrefix(logical[0].text, first+"\n"); ok {
						return []captureRow{{hint: "user", text: first}, {hint: "terminal", text: strings.TrimSpace(tail)}}
					}
				}
			}
		}
		return rows
	}
	return captureRows(capture, true)
}

func (s *ActivitySnapshot) ProjectCapture(output, capture string) []ActivityMessage {
	rows := captureWindow(output, capture)
	// Expand a paragraph only when its entire text is corroborated in
	// this same frame. Keep the conservative parser for unattributed rows.
	if output != "" && len(s.MatchedText) > 0 {
		expanded := make(map[string]string)
		for _, row := range captureRows(output, true) {
			if row.hint != "user" {
				continue
			}
			first, _, _ := strings.Cut(row.text, "\n")
			key := "user:" + codexActivityText(first)
			if expected := s.MatchedText[key]; expected != "" && codexActivityText(row.text) == expected {
				expanded[key] = row.text
			}
		}
		for i, row := range rows {
			first, _, _ := strings.Cut(row.text, "\n")
			if text := expanded[row.hint+":"+codexActivityText(first)]; text != "" {
				rows[i].text = text
			}
		}
	}
	counts := make(map[string]int)
	keys := make([]string, len(rows))
	for i, row := range rows {
		first, _, _ := strings.Cut(row.text, "\n")
		keys[i] = row.hint + ":" + codexActivityText(first)
		counts[keys[i]]++
	}
	var messages []ActivityMessage
	for i, row := range rows {
		key := keys[i]
		expected := s.MatchedText[key]
		rest := row.text
		if expected != "" && counts[key] == 1 {
			var normalized strings.Builder
			for line := range strings.SplitSeq(row.text, "\n") {
				part := codexActivityText(line)
				if part != "" {
					if normalized.Len() > 0 {
						normalized.WriteByte(' ')
					}
					normalized.WriteString(part)
				}
				rest = strings.TrimPrefix(strings.TrimPrefix(rest, line), "\n")
				if normalized.Len() >= len(expected) {
					break
				}
			}
			if normalized.String() == expected {
				messages = append(messages, ActivityMessage{Role: row.hint, Text: strings.TrimSuffix(row.text[:len(row.text)-len(rest)], "\n"), Timestamp: s.CapturedTimes[key]})
			} else {
				rest = row.text
			}
		}
		if text := strings.TrimSpace(rest); text != "" {
			messages = append(messages, ActivityMessage{Role: "terminal", Text: text})
		}
	}
	occurrences := make(map[[32]byte]int)
	for i := len(messages) - 1; i >= 0; i-- {
		m := &messages[i]
		hash := sha256.Sum256([]byte(strings.Join([]string{s.Session, m.Role, m.Text, m.Timestamp}, "\x00")))
		occurrences[hash]++
		m.ID = fmt.Sprintf("capture-%x-%d", hash[:16], occurrences[hash])
	}
	return limitActivity(messages)
}
