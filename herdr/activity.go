package herdr

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// NativeSession is the optional conversation reference reported by a Herdr integration.
type NativeSession struct {
	Agent string `json:"agent"`
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func sessionForAgent(ref NativeSession, agent string) NativeSession {
	if ref.Value == "" || agent == "" || (ref.Agent != "" && !strings.EqualFold(ref.Agent, agent)) {
		return NativeSession{}
	}
	ref.Agent = agent
	return ref
}

// ActivityMessage contains visible conversation content and its original time, when available.
type ActivityMessage struct {
	ID          string   `json:"id"`
	Role        string   `json:"role"`
	Text        string   `json:"text"`
	Timestamp   string   `json:"timestamp,omitempty"`
	Images      []string `json:"images,omitempty"`
	attachments []activityImage
}

// ActivitySnapshot is a bounded window for one session. A nil Messages value means
// the native source is unavailable. An empty, non-nil window is a valid transcript.
type ActivitySnapshot struct {
	Session  string             `json:"session"`
	Terminal string             `json:"terminal,omitempty"`
	Messages *[]ActivityMessage `json:"messages,omitempty"`

	Recovered     bool              `json:"recovered,omitempty"`
	Earlier       int               `json:"earlier,omitempty"`
	MatchedText   map[string]string `json:"-"`
	CapturedTimes map[string]string `json:"-"`
}

const (
	activityCount = 150
	activityBytes = 256 << 10
	activityRead  = 8 << 20
)

var nativeSessionID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)

type activityCache struct {
	messages    *[]ActivityMessage
	checked     time.Time
	imageSource NativeSession
	mismatched  bool
}

// ActivityReader shares bounded transcript snapshots across dashboard clients.
type ActivityReader struct {
	imageMu sync.Mutex
	mu      sync.Mutex
	cache   map[string]activityCache

	codexTimesMu sync.Mutex
	codexTimes   map[string]codexCaptureTimes
}

// ActivitySessionID binds a pane to the current terminal and native session.
func ActivitySessionID(status AgentStatus) string {
	ref := status.NativeSession
	if status.PaneID == "" || (ref.Value == "" && status.TerminalID == "") {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{
		status.PaneID, status.TerminalID, ref.Agent, ref.Kind, ref.Value,
	}, "\x00"))))[:32]
}

func terminalDigest(id string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(id)))[:32] }

func (reader *ActivityReader) Snapshot(status AgentStatus) *ActivitySnapshot {
	ref := status.NativeSession
	key := ActivitySessionID(status)
	if key == "" {
		return nil
	}
	snapshot := &ActivitySnapshot{Session: key}
	if status.TerminalID != "" {
		snapshot.Terminal = terminalDigest(status.TerminalID)
	}
	if ref.Value == "" {
		return snapshot
	}

	reader.mu.Lock()
	defer reader.mu.Unlock()
	now := time.Now()
	entry, cached := reader.cache[key]
	if cached && now.Sub(entry.checked) < 1250*time.Millisecond {
		snapshot.Messages = entry.messages
		return snapshot
	}

	if messages, ok := readNativeActivity(ref); ok {
		bounded := limitActivity(messages)
		if len(indexActivityImages(bounded)) > 0 {
			entry.imageSource = ref
		} else {
			entry.imageSource = NativeSession{}
		}
		bounded = slices.DeleteFunc(bounded, func(item ActivityMessage) bool {
			return strings.TrimSpace(item.Text) == "" && len(item.Images) == 0
		})
		entry.messages = &bounded
	} else {
		entry.messages = nil
		entry.imageSource = NativeSession{}
	}
	if reader.cache == nil {
		reader.cache = make(map[string]activityCache)
	}
	if len(reader.cache) >= 8 && !cached {
		var oldest string
		for session, item := range reader.cache {
			if oldest == "" || item.checked.Before(reader.cache[oldest].checked) {
				oldest = session
			}
		}
		delete(reader.cache, oldest)
	}
	entry.checked = now
	reader.cache[key] = entry
	snapshot.Messages = entry.messages
	return snapshot
}

// KeepCodexTranscript retains a disagreement while the terminal redraws or has no reply.
func (reader *ActivityReader) KeepCodexTranscript(session string, agrees, observed bool) bool {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	entry, ok := reader.cache[session]
	if !ok {
		return !observed || agrees
	}
	if observed {
		entry.mismatched = !agrees
		reader.cache[session] = entry
	}
	return !entry.mismatched
}

func activityRoot(env string, fallback string) string {
	if value := os.Getenv(env); filepath.IsAbs(value) {
		return value
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, fallback)
}

func readNativeActivity(ref NativeSession) ([]ActivityMessage, bool) {
	agent := strings.ToLower(ref.Agent)
	switch agent {
	case "opencode":
		if ref.Kind != "id" || !nativeSessionID.MatchString(ref.Value) {
			return nil, false
		}
		return readOpenCodeActivity(ref.Value)
	case "claude", "codex", "agy", "vibe", "mistral-vibe":
		if (agent == "vibe" || agent == "mistral-vibe") && ref.Kind == "id" {
			if messages, ok := readVibeJournal(ref.Value); ok {
				return messages, true
			}
		}
		base, file := activityFile(agent, ref)
		if base == "" || file == "" {
			return nil, false
		}
		data, offset, ok := readActivityFile(base, file)
		if !ok {
			return nil, false
		}
		return parseActivityLines(agent, data, offset), true
	default:
		return nil, false
	}
}

func activityFile(agent string, ref NativeSession) (string, string) {
	var base string
	var patterns []string
	id := ref.Value
	switch agent {
	case "claude":
		base = filepath.Join(activityRoot("CLAUDE_CONFIG_DIR", ".claude"), "projects")
		patterns = []string{filepath.Join("*", id+".jsonl")}
	case "codex":
		base = filepath.Join(activityRoot("CODEX_HOME", ".codex"), "sessions")
		patterns = []string{filepath.Join("*", "*", "*", "rollout-*-"+id+".jsonl")}
	case "agy":
		base = filepath.Join(activityRoot("GEMINI_DIR", ".gemini"), "antigravity-cli", "brain")
		patterns = []string{filepath.Join(id, "*", "*", "transcript_full.jsonl"), filepath.Join(id, "*", "*", "transcript.jsonl")}
	default:
		base = filepath.Join(activityRoot("VIBE_HOME", ".vibe"), "logs", "session")
		patterns = []string{filepath.Join(id, "messages.jsonl"), filepath.Join("session_*_"+id, "messages.jsonl")}
	}
	if !filepath.IsAbs(base) {
		return "", ""
	}
	if ref.Kind == "path" {
		relative, err := filepath.Rel(base, ref.Value)
		name := filepath.Base(relative)
		if err != nil || !filepath.IsLocal(relative) || filepath.Ext(relative) != ".jsonl" ||
			(agent == "agy" && name != "transcript.jsonl" && name != "transcript_full.jsonl") ||
			((agent == "vibe" || agent == "mistral-vibe") && name != "messages.jsonl") {
			return "", ""
		}
		return base, relative
	}
	if ref.Kind != "id" || !nativeSessionID.MatchString(id) {
		return "", ""
	}
	var newest string
	var updated time.Time
	for _, pattern := range patterns {
		// Only the constant path components are glob patterns.
		files, _ := filepath.Glob(filepath.Join(base, pattern))
		for _, file := range files {
			info, err := os.Lstat(file)
			if err == nil && info.Mode().IsRegular() && info.ModTime().After(updated) {
				newest, updated = file, info.ModTime()
			}
		}
		if newest != "" {
			relative, err := filepath.Rel(base, newest)
			if err == nil && filepath.IsLocal(relative) {
				return base, relative
			}
		}
	}
	return "", ""
}

func readActivityFile(base, name string) ([]byte, int64, bool) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, 0, false
	}
	defer root.Close()
	// Check before opening so reported FIFO or device paths cannot block a poll.
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, 0, false
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, 0, false
	}
	defer file.Close()
	start := max(0, info.Size()-activityRead)
	if start != 0 {
		if _, err := file.Seek(start, io.SeekStart); err != nil {
			return nil, 0, false
		}
	}
	data, err := io.ReadAll(io.LimitReader(file, activityRead))
	if err != nil {
		return nil, 0, false
	}
	if start > 0 {
		index := bytes.IndexByte(data, '\n')
		if index < 0 {
			return nil, 0, true
		}
		data, start = data[index+1:], start+int64(index+1)
	}
	return data, start, true
}

type transcriptLine struct {
	Type      string          `json:"type"`
	Role      string          `json:"role"`
	ID        string          `json:"uuid"`
	MessageID string          `json:"message_id"`
	Timestamp string          `json:"timestamp"`
	CreatedAt string          `json:"created_at"`
	Source    string          `json:"source"`
	Sidechain bool            `json:"isSidechain"`
	Meta      bool            `json:"isMeta"`
	Injected  bool            `json:"injected"`
	Step      *int            `json:"step_index"`
	Content   json.RawMessage `json:"content"`
	Message   json.RawMessage `json:"message"`
	Payload   json.RawMessage `json:"payload"`
}

func parseActivityLines(agent string, data []byte, offset int64) []ActivityMessage {
	messages := make([]ActivityMessage, 0)
	var previousLegacy, paired bool
	var pending *ActivityMessage
	rows := bufio.NewReader(bytes.NewReader(data))
	for {
		line, err := rows.ReadBytes('\n')
		lineOffset := offset
		offset += int64(len(line))
		var row transcriptLine
		if len(line) != 0 && json.Unmarshal(line, &row) == nil {
			if item, ok := parseActivityLine(agent, row, lineOffset); ok {
				if agent == "codex" && row.Type == "response_item" && item.Role == "user" {
					pending = nil
					if len(messages) > 0 && sameActivityUser(messages[len(messages)-1], item) {
						last := &messages[len(messages)-1]
						last.attachments = append(last.attachments, item.attachments...)
					} else {
						pending = &item
					}
					if err != nil {
						break
					}
					continue
				}
				if pending != nil {
					if sameActivityUser(item, *pending) {
						item.attachments = append(item.attachments, pending.attachments...)
					}
					pending = nil
				}
				legacy := agent == "codex" && item.ID == strconv.FormatInt(lineOffset, 10)
				duplicate := false
				completion := agent == "codex" && strings.HasPrefix(item.ID, "completion-")
				if agent == "codex" && len(messages) > 0 && (completion || !paired && legacy != previousLegacy) {
					last := &messages[len(messages)-1]
					if last.Role == item.Role && strings.TrimSpace(last.Text) == strings.TrimSpace(item.Text) {
						if !legacy && !completion {
							item.attachments = append(item.attachments, last.attachments...)
							*last = item
						} else {
							last.attachments = append(last.attachments, item.attachments...)
						}
						duplicate = true
					}
				}
				if !duplicate {
					messages = append(messages, item)
					previousLegacy = legacy
				}
				paired = duplicate
			}
		}
		if err != nil {
			break
		}
	}
	return messages
}

func sameActivityUser(a, b ActivityMessage) bool {
	if a.Role != "user" || b.Role != "user" || strings.TrimSpace(a.Text) != strings.TrimSpace(b.Text) {
		return false
	}
	at, _ := time.Parse(time.RFC3339Nano, a.Timestamp)
	bt, _ := time.Parse(time.RFC3339Nano, b.Timestamp)
	return at.IsZero() || bt.IsZero() || at.Sub(bt).Abs() < 5*time.Second
}

func parseActivityLine(agent string, row transcriptLine, offset int64) (ActivityMessage, bool) {
	var id, role, text string
	var images []activityImage
	stamp := row.Timestamp
	switch agent {
	case "claude":
		if row.Sidechain || row.Meta || (row.Type != "user" && row.Type != "assistant") {
			return ActivityMessage{}, false
		}
		var message struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(row.Message, &message) != nil || message.Role != row.Type {
			return ActivityMessage{}, false
		}
		id, role, text = row.ID, row.Type, transcriptText(message.Content)
		images = transcriptImages(message.Content)
	case "codex":
		if row.Type == "response_item" {
			return parseCodexImageRow(row, offset)
		}
		if row.Type != "event_msg" {
			return ActivityMessage{}, false
		}
		var event struct {
			Type             string `json:"type"`
			LastAgentMessage string `json:"last_agent_message"`
			Message          string `json:"message"`
			Item             struct {
				ID      string          `json:"id"`
				Type    string          `json:"type"`
				Content json.RawMessage `json:"content"`
			} `json:"item"`
		}
		if json.Unmarshal(row.Payload, &event) != nil {
			return ActivityMessage{}, false
		}
		if event.Type == "item_completed" && event.Item.ID != "" {
			id, text = event.Item.ID, transcriptText(event.Item.Content)
			images = transcriptImages(event.Item.Content)
			switch event.Item.Type {
			case "UserMessage":
				role = "user"
				if strings.TrimSpace(text) == "" && len(images) == 0 && hasCodexImageReference(event.Item.Content) {
					return ActivityMessage{ID: id, Role: role, Timestamp: activityTimestamp(stamp)}, true
				}
			case "AgentMessage":
				role = "assistant"
			}
		} else if event.Type == "user_message" {
			role = "user"
			text = event.Message
		} else if event.Type == "task_complete" {
			role, text = "assistant", event.LastAgentMessage
			id = "completion-" + strconv.FormatInt(offset, 10)
		} else if event.Type == "agent_message" {
			role = "assistant"
			text = event.Message
		}
	case "agy":
		if row.Type == "USER_INPUT" && row.Source == "USER_EXPLICIT" {
			role = "user"
		} else if row.Type == "PLANNER_RESPONSE" && row.Source == "MODEL" {
			role = "assistant"
		}
		if row.Step != nil {
			id = strconv.Itoa(*row.Step)
		}
		text, stamp = transcriptText(row.Content), row.CreatedAt
		images = transcriptImages(row.Content)
	default:
		if row.Injected {
			return ActivityMessage{}, false
		}
		id, role, text = row.MessageID, row.Role, transcriptText(row.Content)
		images = transcriptImages(row.Content)
	}
	if id == "" {
		id = strconv.FormatInt(offset, 10)
	}
	return newActivityMessage(id, role, text, stamp, images...)
}

func transcriptText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []struct {
		Type      string `json:"type"`
		Text      string `json:"text"`
		Synthetic bool   `json:"synthetic"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	texts := make([]string, 0, len(parts))
	for _, part := range parts {
		if (part.Type == "text" || part.Type == "Text" || part.Type == "input_text" || part.Type == "output_text") && !part.Synthetic {
			texts = append(texts, part.Text)
		}
	}
	return strings.Join(texts, "\n\n")
}

func newActivityMessage(id, role, text, stamp string, attachments ...activityImage) (ActivityMessage, bool) {
	if (strings.TrimSpace(text) == "" && len(attachments) == 0) || (role != "user" && role != "assistant") {
		return ActivityMessage{}, false
	}
	if role == "assistant" {
		role = "agent"
	}
	return ActivityMessage{ID: id, Role: role, Text: text, Timestamp: activityTimestamp(stamp), attachments: attachments}, true
}

func activityTimestamp(stamp string) string {
	if parsed, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
		return parsed.UTC().Format(time.RFC3339Nano)
	}
	return ""
}

func limitActivity(messages []ActivityMessage) []ActivityMessage {
	out := make([]ActivityMessage, 0, min(len(messages), activityCount))
	remaining := activityBytes
	seen := make(map[string]bool)
	// Keep the newest turn intact even when it crosses the ordinary
	// snapshot budget. The source read remains bounded by activityRead.
	latestTurn := len(messages) - 1
	for i := latestTurn; i >= 0; i-- {
		if messages[i].Role == "user" {
			latestTurn = i
			break
		}
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if i < latestTurn && (len(out) >= activityCount || remaining <= 0) {
			break
		}
		item := messages[i]
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		if len(item.Text) > remaining && i < latestTurn {
			break
		}
		if activityBytes-remaining+len(item.Text) > activityRead {
			break
		}
		out = append(out, item)
		remaining -= len(item.Text)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func readOpenCodeActivity(id string) ([]ActivityMessage, bool) {
	path := filepath.Join(activityRoot("XDG_DATA_HOME", ".local/share"), "opencode", "opencode.db")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	// Read ordered rows without relying on aggregate ORDER BY support in SQLite.
	query := fmt.Sprintf(`WITH recent AS (
		SELECT id, time_created, json_extract(data,'$.role') AS role
		FROM message WHERE session_id = '%s' ORDER BY time_created DESC, id DESC LIMIT 250
	)
	SELECT recent.id, recent.time_created, recent.role,
		substr(json_extract(part.data,'$.text'),1,32768) AS text
	FROM recent JOIN part ON part.message_id = recent.id AND part.session_id = '%s'
	WHERE recent.role IN ('user','assistant') AND json_extract(part.data,'$.type')='text'
		AND COALESCE(json_extract(part.data,'$.synthetic'),0)=0
	ORDER BY recent.time_created DESC, recent.id DESC, part.id DESC LIMIT 600`, id, id)
	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	defer cancel()
	command := exec.CommandContext(ctx, "sqlite3", "-batch", "-readonly", "-json", path, query)
	data, err := command.Output()
	if err != nil {
		return nil, false
	}
	var rows []struct {
		ID   string `json:"id"`
		Time int64  `json:"time_created"`
		Role string `json:"role"`
		Text string `json:"text"`
	}
	if len(bytes.TrimSpace(data)) != 0 && json.Unmarshal(data, &rows) != nil {
		return nil, false
	}
	messages := make([]ActivityMessage, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		stamp := ""
		if row.Time > 0 {
			stamp = time.UnixMilli(row.Time).UTC().Format(time.RFC3339Nano)
		}
		if item, ok := newActivityMessage(row.ID, row.Role, row.Text, stamp); ok {
			if length := len(messages); length > 0 && messages[length-1].ID == item.ID {
				messages[length-1].Text += "\n\n" + item.Text
			} else {
				messages = append(messages, item)
			}
		}
	}
	return messages, true
}
