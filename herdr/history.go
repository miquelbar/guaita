package herdr

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"

	"guaita/internal/questionreply"
)

// HistoryReader holds only text for approved links. It has no image index or
// ability to change the destination used by the terminal or its controls.
type HistoryReader struct {
	mu    sync.Mutex
	cache map[string]historyWindow
}

type historyWindow struct {
	file     os.FileInfo
	messages []ActivityMessage
}

// Busy tools can produce many megabytes between two consecutive chat rows.
// Apply the transcript budget to conversation events, not tool output.
func (reader *HistoryReader) read(id string) []ActivityMessage {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	base, name := activityFile("codex", NativeSession{Kind: "id", Value: id})
	if name == "" {
		return nil
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil
	}
	defer root.Close()
	st, err := root.Lstat(name)
	if err != nil || !st.Mode().IsRegular() {
		return nil
	}
	cached := reader.cache[id]
	if cached.file != nil && os.SameFile(cached.file, st) && cached.file.Size() == st.Size() && cached.file.ModTime().Equal(st.ModTime()) {
		return cached.messages
	}
	f, err := root.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	const scanLimit = 64 << 20
	start := max(0, st.Size()-scanLimit)
	rows := bufio.NewReaderSize(io.NewSectionReader(f, start, st.Size()-start), 64<<10)
	// Treat a partial row at the start like any other skipped record.
	skip := false
	if start > 0 {
		var prev [1]byte
		if _, err := f.ReadAt(prev[:], start-1); err != nil {
			return nil
		}
		skip = prev[0] != '\n'
	}
	var events bytes.Buffer
	// JSON property order is unspecified. Check the complete record, even
	// when its type follows a message larger than the reader's buffer.
	var line []byte
	for {
		part, err := rows.ReadSlice('\n')
		if len(line)+len(part) > activityRead {
			skip = true
		}
		if !skip {
			line = append(line, part...)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil && err != io.EOF {
			return nil
		}
		if !skip && bytes.Contains(line, []byte(`"event_msg"`)) && (bytes.Contains(line, []byte(`"item_completed"`)) ||
			bytes.Contains(line, []byte(`"user_message"`)) || bytes.Contains(line, []byte(`"agent_message"`)) || bytes.Contains(line, []byte(`"task_complete"`))) {
			for events.Len()+len(line) > activityRead {
				events.Next(bytes.IndexByte(events.Bytes(), '\n') + 1)
			}
			events.Write(line)
		}
		if err == io.EOF {
			break
		}
		line = line[:0]
		skip = false
	}
	messages := parseActivityLines("codex", events.Bytes(), 0)
	text := messages[:0]
	for _, m := range messages {
		if strings.TrimSpace(m.Text) != "" {
			m.Images, m.attachments = nil, nil
			text = append(text, m)
		}
	}
	bounded := limitActivity(text)
	if reader.cache == nil {
		reader.cache = make(map[string]historyWindow)
	}
	if len(reader.cache) >= 32 && cached.file == nil {
		for old := range reader.cache {
			delete(reader.cache, old)
			break
		}
	}
	reader.cache[id] = historyWindow{file: st, messages: bounded}
	return bounded
}

// ReadThread returns a text-only window. Callers must authorize the thread
// separately. The returned slice is shared and must remain immutable.
func (reader *HistoryReader) ReadThread(id string) []ActivityMessage {
	if !nativeSessionID.MatchString(id) {
		return nil
	}
	return reader.read(id)
}

func (reader *HistoryReader) RecoverHistory(status AgentStatus, links map[string]string) *ActivitySnapshot {
	if len(links) == 0 {
		return nil
	}
	return reader.VerifyThread(status, links[ActivitySessionID(status)])
}

// VerifyThread checks a host-selected candidate against the actual terminal.
// The caller remains responsible for authorization and session scoping.
func (reader *HistoryReader) VerifyThread(status AgentStatus, id string) *ActivitySnapshot {
	return reader.verify(status, id, false, false)
}

// VerifyLoadedThread requires a unique active daemon thread matching the
// workspace and title. Only this additional evidence permits a full reply
// to restore a conversation when the question has scrolled off the screen.
func (reader *HistoryReader) VerifyLoadedThread(status AgentStatus, id string, previouslyVerified bool) *ActivitySnapshot {
	return reader.verify(status, id, true, previouslyVerified)
}

func (reader *HistoryReader) verify(status AgentStatus, id string, loaded, previouslyVerified bool) *ActivitySnapshot {
	if !status.CodexActivity || status.NativeSession.Value != "" || status.TerminalID == "" || status.PaneID == "" {
		return nil
	}
	key := ActivitySessionID(status)
	if !nativeSessionID.MatchString(id) {
		return nil
	}
	messages := reader.read(id)
	first, ok := historyBoundary(messages, status.Output)
	if !ok && loaded && len(messages) > 0 {
		ok = MatchesFinalReply(messages, status.Output)
		if !ok && previouslyVerified {
			agrees, observed := CodexActivityAgrees(messages, status.Output)
			ok = !observed || agrees
		}
	}
	if !ok {
		return nil
	}
	return &ActivitySnapshot{Session: key, Terminal: terminalDigest(status.TerminalID), Messages: &messages, Earlier: first, Recovered: true}
}

// MatchesFinalReply is additional evidence only for a unique, loaded
// daemon thread with a matching workspace and title. A collapsed turn can
// leave just the final answer. Require the complete latest answer, with
// distinct substantive lines, and never rely on a matching prefix.
func MatchesFinalReply(messages []ActivityMessage, output string) bool {
	if len(messages) < 2 || messages[len(messages)-1].Role != "agent" {
		return false
	}
	rows := captureRows(output, true)
	if len(rows) != 1 || rows[0].hint != "agent" {
		return false
	}
	body := strings.TrimSpace(rows[0].text)
	if replyBody(body) != body {
		return false
	}
	original := messages[len(messages)-1].Text
	return historyLines(terminalMarkdown(original), body) && historyReply(original, body)
}

// A terminal can change threads without changing its ID. Require two ordered
// observations from the approved source, including the latest visible turn.
func historyBoundary(messages []ActivityMessage, output string) (int, bool) {
	rows := captureRows(output, true)
	if len(messages) < 2 || len(rows) == 0 {
		return 0, false
	}
	start := max(0, len(messages)-activityCount)
	first := len(messages)
	last := -1
	latestUser := -1
	for i := len(messages) - 1; i >= start; i-- {
		if messages[i].Role == "user" {
			latestUser = i
			break
		}
	}
	evidence := map[string]bool{}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		line, _, _ := strings.Cut(row.text, "\n")
		line = codexActivityText(line)
		if row.hint == "user" {
			if latestUser < start || (last >= 0 && last <= latestUser) {
				return 0, false
			}
			for j := min(latestUser, first-1); j >= start; j-- {
				if messages[j].Role != "user" {
					continue
				}
				full := codexActivityText(messages[j].Text)
				visible := codexActivityText(row.text)
				if full == visible {
					// A short "ok" or "done" may corroborate a substantive
					// adjacent message, but never identify a thread alone.
					if j == latestUser && last > j && first > j && full != codexActivityText(messages[last].Text) &&
						(len(full) >= 24 || len(evidence) > 0) {
						return j, true
					}
					if len(full) >= 24 {
						evidence[full] = true
					}
					if len(evidence) >= 2 {
						return j, true
					}
					// When both sides are brief, require a preceding confirmed
					// exchange in this same frame instead of trusting "ok" alone.
					if j == latestUser && j >= 2 && i >= 2 && first == j+1 &&
						rows[i-2].hint == "user" && rows[i-1].hint == "agent" &&
						messages[j-2].Role == "user" && messages[j-1].Role == "agent" {
						prompt := codexActivityText(messages[j-2].Text)
						answer := codexActivityText(messages[j-1].Text)
						if len(prompt) >= 24 && len(answer) >= 24 && prompt != answer &&
							codexActivityText(rows[i-2].text) == prompt && historyReply(messages[j-1].Text, rows[i-1].text) {
							return j - 2, true
						}
					}
					return 0, false
				}
				if last < 0 && j == latestUser && j < len(messages)-1 && matchesSplitView(full, line, row.text, messages[len(messages)-1]) {
					return len(messages), true
				}
				if last < 0 && j == latestUser && j < len(messages)-1 && full == line && len(full) >= 24 {
					_, tail, _ := strings.Cut(row.text, "\n")
					if historyParagraphs(messages[len(messages)-1].Text, tail) {
						return len(messages), true
					}
				}
				prefix, short := strings.CutSuffix(line, "…")
				// The pinned line for an async answer quotes the question.
				// Only corroborate it with distinct, ordered replies through
				// the latest agent message in this exact history.
				if short && i == 0 && j == latestUser && last == len(messages)-1 && len(evidence) >= 2 && matchesPinnedQuestion(messages[j].Text, prefix) {
					return first, true
				}
				if short && len(prefix) >= 24 && strings.HasPrefix(full, prefix) {
					if len(evidence) > 0 {
						return first, true
					}
					// A pinned abbreviated prompt may be followed by the middle of
					// a long reply, with the original bullet already above the viewport.
					_, tail, _ := strings.Cut(row.text, "\n")
					if len(prefix) >= 96 && j == latestUser && j < len(messages)-1 && historyParagraphs(messages[len(messages)-1].Text, tail) {
						return len(messages), true
					}
					return 0, false
				}
				if last < 0 {
					break
				}
			}
			return 0, false
		}
		matched := -1
		for j := first - 1; j >= start; j-- {
			if messages[j].Role != "agent" {
				continue
			}
			if historyReply(messages[j].Text, row.text) {
				expected := codexActivityText(replyBody(row.text))
				matched = j
				if len(expected) >= 24 {
					evidence[expected] = true
				}
				break
			}
		}
		if matched < 0 {
			return 0, false
		}
		first = matched
		last = max(last, first)
	}
	if len(evidence) >= 2 && last > latestUser {
		return first, true
	}
	// When the user marker has scrolled out, check complete lines above
	// the first bullet against the original long prompt.
	if len(evidence) == 1 && first > latestUser && latestUser >= start {
		head, _, _ := strings.Cut(output, "\n• ")
		if !strings.HasPrefix(output, "• ") && historyLines(messages[latestUser].Text, head) {
			return first, true
		}
	}
	return 0, false
}

func matchesPinnedQuestion(text, prefix string) bool {
	quote, ok := strings.CutPrefix(prefix, "> ")
	if !ok || len(quote) < 96 {
		return false
	}
	replies := questionreply.Parse(text)
	if len(replies) != 1 {
		return false
	}
	_, _, valid := replies[0].Field()
	return valid &&
		strings.HasPrefix(codexActivityText(replies[0].Question), quote)
}

// Lifecycle rows and queued input may follow the answer. Compare the entire
// remaining body, including every continuation after the first matching line.
func replyBody(body string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if i == 0 {
			continue
		}
		text := strings.TrimSpace(line)
		if strings.HasPrefix(text, "↳ ") || strings.HasPrefix(text, "▸ ") {
			return strings.Join(lines[:i], "\n")
		}
	}
	return body
}

func historyReply(original, body string) bool {
	visible := codexActivityText(replyBody(body))
	expected := codexActivityText(original)
	if visible == expected {
		return true
	}
	// Hidden link targets and fence labels cannot supply evidence.
	if len(visible) >= 24 && strings.ContainsAny(original, "-*[`") && visible == terminalMarkdown(original) {
		return true
	}
	// Tables use borders instead of Markdown separators in the terminal.
	first, _, _ := strings.Cut(body, "\n")
	if !strings.HasPrefix(expected, codexActivityText(first)) || !strings.Contains(expected, "|") || !strings.ContainsAny(visible, "━─│") {
		return false
	}
	// A reply may contain both a Markdown list and a table. Compare the
	// rendered bullets as well as the complete table and its conclusion.
	cells := tableContents(visible)
	return tableContents(expected) == cells || tableContents(terminalMarkdown(original)) == cells
}

var historyLink = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)]+)\)`)

func tableContents(text string) string {
	text = historyLink.ReplaceAllString(text, "$1 ($2)")
	var parts []string
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("|━─│", r) }) {
		for _, field := range strings.Fields(word) {
			if strings.Trim(field, ":-") != "" {
				parts = append(parts, field)
			}
		}
	}
	return strings.Join(parts, " ")
}

var (
	historyFence    = regexp.MustCompile(`^\x60{3,}[a-zA-Z0-9_+#.-]*$`)
	historyWebLink  = regexp.MustCompile(`\[([^\]\n]+)\]\((https?://[^()\s]+)\)`)
	historyFileLink = regexp.MustCompile(`\[([^\]\n]+)\]\([^():\s]+\)`)
)

// Project only the transcript for comparison. Keep the actual message, code
// and link targets intact for the reader. A visible change in the conclusion
// must still invalidate the entire match.
func terminalMarkdown(original string) string {
	var out strings.Builder
	var fence string
	for line := range strings.SplitSeq(original, "\n") {
		line = strings.TrimSpace(line)
		if fence != "" {
			if line == fence {
				fence = ""
				continue
			}
		} else if historyFence.MatchString(line) {
			fence = line[:len(line)-len(strings.TrimLeft(line, "`"))]
			continue
		} else {
			if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
				line = "• " + line[2:]
			}
			// The terminal renders web links with a visible destination.
			// Compare both the label and URL, preserving the original transcript.
			line = historyWebLink.ReplaceAllString(line, "$1 ($2)")
			line = historyFileLink.ReplaceAllString(line, "$1")
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return codexActivityText(out.String())
}

func historyParagraphs(original, body string) bool {
	body = replyBody(body)
	visible := codexActivityText(body)
	raw := codexActivityText(original)
	if strings.HasSuffix(raw, visible) {
		return historyLines(raw, body)
	}
	rendered := terminalMarkdown(original)
	if !historyLines(rendered, body) {
		return false
	}
	if strings.HasSuffix(rendered, visible) {
		return true
	}
	// The pinned question can remain visible after the response marker
	// scrolls off. Check the entire rendered suffix, including table cells.
	return strings.Contains(rendered, "|") && strings.ContainsAny(visible, "━─│") &&
		strings.HasSuffix(tableContents(rendered), tableContents(visible))
}

func historyLines(original, body string) bool {
	source := codexActivityText(original)
	seen := map[string]bool{}
	size := 0
	for line := range strings.SplitSeq(body, "\n") {
		text := codexActivityText(line)
		if len(text) < 30 || seen[text] {
			continue
		}
		_, rest, ok := strings.Cut(source, text)
		if !ok {
			continue
		}
		source = rest
		seen[text] = true
		size += len(text)
		if len(seen) >= 2 && size >= 140 {
			return true
		}
	}
	return false
}

// In a split view the pinned prompt shares a line with the tab strip.
// A table can occupy the middle of the visible reply. Require the exact
// latest prompt and a substantial, contiguous ending of the final answer.
func matchesSplitView(prompt, line, body string, last ActivityMessage) bool {
	if last.Role != "agent" || len(prompt) < 24 || !strings.HasPrefix(line, prompt+" │‹ ") || !strings.HasSuffix(line, " ›") {
		return false
	}
	_, tail, ok := strings.Cut(body, "\n")
	if !ok {
		return false
	}
	tail = replyBody(backgroundFooter.ReplaceAllString(tail, ""))
	lines := strings.Split(strings.TrimSpace(tail), "\n")
	if len(lines) < 2 {
		return false
	}
	end := codexActivityText(strings.Join(lines[len(lines)-2:], " "))
	return len(end) >= 140 && strings.HasSuffix(terminalMarkdown(last.Text), end)
}

var backgroundFooter = regexp.MustCompile(`\n[ \t]*[0-9]+ background terminals? running · /ps to view · /stop to close[ \t]*$`)
