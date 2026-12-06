package herdr

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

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
