package herdr

import "strings"

// RecoverHistory reads only an explicitly approved transcript. Use a separate
// reader so its image index is never reachable from the attachment endpoint.
func (reader *ActivityReader) RecoverHistory(status AgentStatus, links map[string]string) *ActivitySnapshot {
	if !status.CodexActivity || status.NativeSession.Value != "" || status.TerminalID == "" || status.PaneID == "" {
		return nil
	}
	key := ActivitySessionID(status)
	id := links[key]
	if !nativeSessionID.MatchString(id) {
		return nil
	}
	status.NativeSession = NativeSession{Agent: "codex", Kind: "id", Value: id}
	source := reader.Snapshot(status)
	if source.Messages == nil {
		return nil
	}
	var messages []ActivityMessage
	for _, m := range *source.Messages {
		if (m.Role == "user" || m.Role == "agent") && strings.TrimSpace(m.Text) != "" {
			m.Images, m.attachments = nil, nil
			messages = append(messages, m)
		}
	}
	first, ok := historyBoundary(messages, status.Output)
	if !ok {
		return nil
	}
	return &ActivitySnapshot{Session: key, Terminal: source.Terminal, Messages: &messages, Earlier: first, Recovered: true}
}

// The grant identifies the source. Require fresh evidence on every frame
// because a terminal can be reused. An abbreviated prompt is never evidence
// on its own and stays in the earlier text so its full version is readable.
func historyBoundary(messages []ActivityMessage, output string) (int, bool) {
	rows := captureRows(output, true)
	first := len(messages)
	last := -1
	latestUser := -1
	start := max(0, len(messages)-12)
	texts := make([]string, len(messages)-start)
	for j := start; j < len(messages); j++ {
		texts[j-start] = codexActivityText(messages[j].Text)
		if messages[j].Role == "user" {
			latestUser = j
		}
	}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		visible := codexActivityText(row.text)
		if row.hint == "user" {
			// A hidden user turn is safe to skip only when a later reply is on screen.
			if latestUser < start || (last >= 0 && last <= latestUser) {
				return 0, false
			}
			for j := min(latestUser, first-1); j >= start; j-- {
				if messages[j].Role != "user" {
					continue
				}
				full := texts[j-start]
				if full == visible {
					if len(full) >= 24 {
						first = j
					}
					return first, first < len(messages)
				}
				prefix, shortened := strings.CutSuffix(visible, "…")
				if shortened && len(prefix) >= 24 && strings.HasPrefix(full, prefix) {
					return first, first < len(messages)
				}
				if first == len(messages) {
					break
				}
			}
			return 0, false
		}
		for j := first - 1; j >= start; j-- {
			text := texts[j-start]
			if messages[j].Role == row.hint && len(text) >= 24 && (text == visible || strings.HasPrefix(visible, text+" ")) {
				last = max(last, j)
				first = j
				break
			}
		}
	}
	return first, first < len(messages)
}
