package herdr

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func vibeBindingPath(terminalID string) string {
	root := activityRoot("XDG_CONFIG_HOME", ".config")
	if root == "" || terminalID == "" {
		return ""
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(terminalID)))
	return filepath.Join(root, "guaita", "vibe-sessions", key)
}

func vibeSession(terminalID string) NativeSession {
	path := vibeBindingPath(terminalID)
	if path == "" {
		return NativeSession{}
	}
	data, _, ok := readActivityFile(filepath.Dir(path), filepath.Base(path))
	id := strings.TrimSpace(string(data))
	if !ok || !nativeSessionID.MatchString(id) {
		return NativeSession{}
	}
	return NativeSession{Agent: "vibe", Kind: "id", Value: id}
}

// ReportVibeActivity connects a Vibe hook to its Herdr pane. Only identity and
// lifecycle metadata are retained; the Activity reader uses Vibe's own journal.
func ReportVibeActivity(input io.Reader) error {
	pane := os.Getenv("HERDR_PANE_ID")
	if pane == "" || os.Getenv("HERDR_SOCKET_PATH") == "" {
		return nil
	}
	var event struct {
		Name         string `json:"hook_event_name"`
		Session      string `json:"session_id"`
		Parent       string `json:"parent_session_id"`
		Notification string `json:"notification_type"`
	}
	if err := json.NewDecoder(io.LimitReader(input, 1<<20)).Decode(&event); err != nil {
		return fmt.Errorf("invalid hook event")
	}
	if event.Parent != "" || !nativeSessionID.MatchString(event.Session) {
		return nil
	}
	var state string
	switch event.Name {
	case "session_start", "post_agent":
		state = "idle"
	case "pre_agent":
		state = "working"
	case "notification":
		switch event.Notification {
		case "question_asked", "approval_requested":
			state = "blocked"
		case "turn_completed", "turn_failed":
			state = "idle"
		}
	case "session_end":
		state = "end"
	}
	if state == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	bin := FindHerdrBinary()
	data, err := exec.CommandContext(ctx, bin, "pane", "get", pane).Output()
	if err != nil {
		return fmt.Errorf("could not read Herdr pane")
	}
	var info struct {
		Result struct {
			Pane struct {
				TerminalID string `json:"terminal_id"`
			} `json:"pane"`
		} `json:"result"`
	}
	_ = json.Unmarshal(data, &info)
	file := vibeBindingPath(info.Result.Pane.TerminalID)
	if file == "" {
		return fmt.Errorf("Herdr pane has no terminal identity")
	}
	source := []string{"--source", "custom:guaita-vibe", "--agent", "vibe"}
	if state == "end" {
		if vibeSession(info.Result.Pane.TerminalID).Value != event.Session {
			return nil
		}
		_ = os.Remove(file)
		args := append([]string{"pane", "release-agent", pane}, source...)
		return exec.CommandContext(ctx, bin, args...).Run()
	}

	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("could not create local session directory")
	}
	temp, err := os.CreateTemp(dir, ".session-")
	if err != nil {
		return fmt.Errorf("could not create a local session reference")
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.WriteString(event.Session)
	closeErr := temp.Close()
	if writeErr != nil || closeErr != nil || os.Rename(temp.Name(), file) != nil {
		return fmt.Errorf("could not save the local session reference")
	}
	args := append([]string{"pane", "report-agent", pane, "--state", state}, source...)
	return exec.CommandContext(ctx, bin, args...).Run()
}

type vibeEntry struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Role      string          `json:"role"`
	SessionID string          `json:"sessionId"`
	CreatedAt int64           `json:"createdAt"`
	Content   json.RawMessage `json:"content"`
}

func parseVibeJournal(data []byte, id string, messages []ActivityMessage) []ActivityMessage {
	indices := make(map[string]int, len(messages))
	for i, item := range messages {
		indices[item.ID] = i
	}
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		var record struct {
			Type    string `json:"type"`
			Payload struct {
				Delta json.RawMessage `json:"delta"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &record) != nil || record.Type != "projection_delta" {
			continue
		}
		type delta struct {
			Op    string    `json:"op"`
			Entry vibeEntry `json:"entry"`
		}
		var deltas []delta
		if json.Unmarshal(record.Payload.Delta, &deltas) != nil {
			var one delta
			if json.Unmarshal(record.Payload.Delta, &one) != nil {
				continue
			}
			deltas = []delta{one}
		}
		for _, change := range deltas {
			entry := change.Entry
			if (change.Op != "append_entry" && change.Op != "replace_entry") ||
				entry.Type != "message" || entry.ID == "" || entry.SessionID != id {
				continue
			}
			stamp := ""
			if entry.CreatedAt > 0 {
				stamp = time.UnixMilli(entry.CreatedAt).UTC().Format(time.RFC3339Nano)
			}
			item, ok := newActivityMessage(entry.ID, entry.Role, transcriptText(entry.Content), stamp, transcriptImages(entry.Content)...)
			if !ok {
				continue
			}
			if i, replaced := indices[item.ID]; replaced {
				messages[i] = item
			} else {
				indices[item.ID] = len(messages)
				messages = append(messages, item)
			}
		}
	}
	return messages
}

func readVibeJournal(id string) ([]ActivityMessage, bool) {
	if !nativeSessionID.MatchString(id) {
		return nil, false
	}
	base := filepath.Join(activityRoot("VIBE_HOME", ".vibe"), "logs", "session", "unified", id)
	if !filepath.IsAbs(base) {
		return nil, false
	}
	files, _ := filepath.Glob(filepath.Join(base, "journal", "*.jsonl"))
	var messages []ActivityMessage
	for _, file := range files[max(0, len(files)-4):] {
		name, err := filepath.Rel(base, file)
		if err != nil {
			continue
		}
		data, _, ok := readActivityFile(base, name)
		if ok {
			messages = parseVibeJournal(data, id, messages)
		}
	}
	return messages, len(messages) != 0
}
