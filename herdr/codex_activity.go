package herdr

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var codexScreenBullet = regexp.MustCompile(`^[•●][ \t]+(\S.*)$`)
var codexScreenStatus = regexp.MustCompile(`^(?:(?:Started|Interacted with|Completed|Closed|Resumed|Stopped|Interrupted|Failed) \x60/root/|Queued follow-up inputs|Messages to be submitted after next tool call|Working \(|Worked for |Searched |Ran |Edited |Explored |Planning |Called |Reconnecting|Context compacted|Conversation compacted)`)
var codexProgressTimer = regexp.MustCompile(` \(([0-9]+h )?([0-9]+m )?[0-9]+s • esc to interrupt\)( · [0-9]+ background terminals? running · /ps to view · /stop to close)?$`)

// A changing task label is status only when the timer and adjacent UI
// hint agree. A reply can itself mention the interrupt shortcut.
func screenProgress(lines []string, i int, value string) bool {
	return i+1 < len(lines) && strings.HasPrefix(lines[i+1], "  └ Tip:") && codexProgressTimer.MatchString(value)
}

var codexScreenModel = regexp.MustCompile(`(?i)^(?:(?:gpt-|codex)\S*[^·]*·|←\s+for agents\b)`)
var codexTranscriptMarkup = strings.NewReplacer("`", "", "**", "", "__", "")

var codexSidebarBlank = regexp.MustCompile(`(?m)^[ \t]*│[ \t]*$`)
var codexSidebarEdge = regexp.MustCompile(`(?m)[ \t]*│[ \t]*$`)

func withoutCodexSidebar(output string) string {
	if codexSidebarBlank.MatchString(output) {
		return codexSidebarEdge.ReplaceAllString(output, "")
	}
	return output
}

func codexToolOutput(line string) bool {
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, "└ ") && !strings.HasPrefix(line, "└ Tip:")
}

// CodexActivityAgrees reports whether the most recent visible assistant message
// also appears near the end of the reported transcript. A terminal without a
// visible assistant message provides no evidence about the transcript.
func CodexActivityAgrees(messages []ActivityMessage, capture string) (agrees, observed bool) {
	// A familiar assistant answer cannot validate a different user turn.
	// Ignore the unsent composer and menus before checking the newest user.
	rows := captureRows(capture, false)
	for _, row := range slices.Backward(rows) {
		if row.hint != "user" || strings.HasPrefix(row.text, "[Pasted Content ") {
			continue
		}
		visible := codexActivityText(row.text)
		for _, message := range slices.Backward(messages) {
			if message.Role != "user" {
				continue
			}
			native := codexActivityText(message.Text)
			if visible != native && !strings.HasPrefix(native, visible+" ") {
				return false, true
			}
			break
		}
		break
	}
	lines := strings.Split(withoutCodexSidebar(capture), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		bullet := codexScreenBullet.FindStringSubmatch(lines[i])
		if bullet == nil || codexScreenStatus.MatchString(bullet[1]) || screenProgress(lines, i, bullet[1]) {
			continue
		}
		if i+1 < len(lines) && codexToolOutput(lines[i+1]) {
			continue
		}
		visible := codexActivityText(bullet[1])
		for _, line := range lines[i+1 : min(i+4, len(lines))] {
			continuation := strings.TrimSpace(line)
			if strings.HasPrefix(continuation, "└ Tip:") || continuation == "" || !strings.HasPrefix(line, "  ") ||
				codexScreenModel.MatchString(continuation) || codexScreenStatus.MatchString(continuation) {
				break
			}
			visible += " " + codexActivityText(continuation)
		}
		count := 0
		for _, message := range slices.Backward(messages) {
			if message.Role != "agent" || strings.TrimSpace(message.Text) == "" {
				continue
			}
			native := codexActivityText(message.Text)
			if native == visible || (len(visible) >= 24 && strings.HasPrefix(native, visible+" ")) {
				return true, true
			}
			count++
			if count == 6 {
				break
			}
		}
		return false, true
	}
	return false, false
}

func codexActivityText(text string) string {
	return strings.Join(strings.Fields(codexTranscriptMarkup.Replace(text)), " ")
}

func hasCodexImageReference(raw json.RawMessage) bool {
	var parts []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return false
	}
	for _, part := range parts {
		if part.Type == "local_image" || part.Type == "image" {
			return true
		}
	}
	return false
}

// Codex records inline attachment bytes in response items alongside its visible user events.
func parseCodexImageRow(row transcriptLine, offset int64) (ActivityMessage, bool) {
	if !bytes.Contains(row.Payload, []byte(`"input_image"`)) && !bytes.Contains(row.Payload, []byte(`"image_generation_call"`)) {
		return ActivityMessage{}, false
	}
	var item struct {
		ID      string          `json:"id"`
		Type    string          `json:"type"`
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
		Result  string          `json:"result"`
	}
	if json.Unmarshal(row.Payload, &item) != nil {
		return ActivityMessage{}, false
	}
	switch {
	case item.Type == "message" && item.Role == "user":
		images := transcriptImages(item.Content)
		if len(images) != 0 {
			// Remove image envelope markers used by the provider around an inline image.
			var parts []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			_ = json.Unmarshal(item.Content, &parts)
			var text []string
			for _, part := range parts {
				marker := strings.TrimSpace(part.Text)
				if part.Type != "input_text" || marker == "<image>" || marker == "</image>" ||
					(strings.HasPrefix(marker, "<image ") && strings.HasSuffix(marker, ">")) {
					continue
				}
				text = append(text, part.Text)
			}
			return newActivityMessage("attachment-"+strconv.FormatInt(offset, 10), "user", strings.Join(text, "\n\n"), row.Timestamp, images...)
		}
	case item.Type == "image_generation_call":
		if attachment, ok := decodeActivityImage("data:image/png;base64," + item.Result); ok {
			if item.ID == "" {
				item.ID = strconv.FormatInt(offset, 10)
			}
			return newActivityMessage("generated-"+item.ID, "assistant", "", row.Timestamp, attachment)
		}
	}
	return ActivityMessage{}, false
}
