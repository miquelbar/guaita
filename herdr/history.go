package herdr

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"strings"
	"sync"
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
	if start > 0 {
		if _, err := rows.ReadBytes('\n'); err != nil {
			return nil
		}
	}
	var events bytes.Buffer
	for {
		head, err := rows.ReadSlice('\n')
		// Only conversation events can add text. Skip large tool rows without
		// allocating their contents or exposing the underlying response items.
		if bytes.Contains(head, []byte(`"event_msg"`)) && (bytes.Contains(head, []byte(`"item_completed"`)) ||
			bytes.Contains(head, []byte(`"user_message"`)) || bytes.Contains(head, []byte(`"agent_message"`)) || bytes.Contains(head, []byte(`"task_complete"`))) {
			size := events.Len()
			events.Write(head)
			if err == bufio.ErrBufferFull {
				var tail []byte
				tail, err = rows.ReadBytes('\n')
				events.Write(tail)
			}
			if events.Len()-size > activityRead {
				events.Truncate(size)
			}
			for events.Len() > activityRead {
				events.Next(bytes.IndexByte(events.Bytes(), '\n') + 1)
			}
		} else {
			for err == bufio.ErrBufferFull {
				_, err = rows.ReadSlice('\n')
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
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
	reader.cache[id] = historyWindow{file: st, messages: bounded}
	return bounded
}

func (reader *HistoryReader) RecoverHistory(status AgentStatus, links map[string]string) *ActivitySnapshot {
	if !status.CodexActivity || status.NativeSession.Value != "" || status.TerminalID == "" || status.PaneID == "" {
		return nil
	}
	key := ActivitySessionID(status)
	id := links[key]
	if !nativeSessionID.MatchString(id) {
		return nil
	}
	messages := reader.read(id)
	first, ok := historyBoundary(messages, status.Output)
	if !ok {
		return nil
	}
	return &ActivitySnapshot{Session: key, Terminal: terminalDigest(status.TerminalID), Messages: &messages, Earlier: first, Recovered: true}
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
				if full == codexActivityText(row.text) {
					if len(full) >= 24 {
						evidence[full] = true
					}
					return j, len(evidence) >= 2
				}
				prefix, short := strings.CutSuffix(line, "…")
				if short && len(prefix) >= 24 && strings.HasPrefix(full, prefix) {
					if len(evidence) > 0 {
						return first, true
					}
					// A pinned abbreviated prompt may be followed by the middle of
					// a long reply, with the original bullet already above the viewport.
					if len(prefix) >= 96 && j == latestUser && j < len(messages)-1 && historyParagraphs(messages[len(messages)-1].Text, row.text) {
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
			expected := codexActivityText(messages[j].Text)
			if !strings.HasPrefix(expected, line) {
				continue
			}
			if historyReply(expected, row.text) {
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
		if !strings.HasPrefix(output, "• ") && historyParagraphs(messages[latestUser].Text, head) {
			return first, true
		}
	}
	return 0, false
}

// Match through the end of a complete rendered line. A shared text prefix
// in the middle of a different sentence does not establish continuity.
func historyReply(expected, body string) bool {
	var visible strings.Builder
	for line := range strings.SplitSeq(body, "\n") {
		text := codexActivityText(line)
		if text == "" {
			continue
		}
		if visible.Len() > 0 {
			visible.WriteByte(' ')
		}
		visible.WriteString(text)
		if visible.Len() >= len(expected) {
			break
		}
	}
	if visible.String() == expected {
		return true
	}
	return len(expected) >= 160 && !strings.HasPrefix(visible.String(), expected+" ") && historyParagraphs(expected, body)
}

// Match independent lines in order across Markdown layout and wrapping.
// Never use individual words or a repeated line as a second observation.
func historyParagraphs(original, body string) bool {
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
