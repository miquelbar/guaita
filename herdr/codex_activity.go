package herdr

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var codexThreadID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$`)

// codexResumeSession binds a resumed local pane when Herdr has no session metadata.
func codexResumeSession(bin, paneID string) NativeSession {
	data, err := execCommand(bin, "pane", "process-info", "--pane", paneID).Output()
	if err != nil {
		return NativeSession{}
	}
	var response struct {
		Result struct {
			Info struct {
				Processes []struct {
					Argv []string `json:"argv"`
				} `json:"foreground_processes"`
			} `json:"process_info"`
		} `json:"result"`
	}
	if json.Unmarshal(data, &response) != nil {
		return NativeSession{}
	}
	var found string
	for _, proc := range response.Result.Info.Processes {
		id := codexResumeThread(proc.Argv)
		if id == "" {
			continue
		}
		if found != "" && found != id {
			return NativeSession{}
		}
		found = id
	}
	if found == "" {
		return NativeSession{}
	}
	return NativeSession{Agent: "codex", Kind: "id", Value: found}
}

func codexResumeThread(argv []string) string {
	if len(argv) < 3 || filepath.Base(argv[0]) != "codex" || argv[1] != "resume" || !codexThreadID.MatchString(argv[2]) {
		return ""
	}
	if slices.ContainsFunc(argv[3:], func(arg string) bool {
		return arg == "--last" || arg == "--remote" || strings.HasPrefix(arg, "--remote=")
	}) {
		return ""
	}
	return strings.ToLower(argv[2])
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
