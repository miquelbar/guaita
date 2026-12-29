package herdr

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The catalog is only a launch allowlist. The running client owns its picker.
var modelSlug = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,95}$`)

func ModelsForAgent(agent string) []string {
	switch agent {
	case "claude":
		return []string{"sonnet", "opus", "haiku", "fable"}
	case "opencode":
		root := activityRoot("XDG_STATE_HOME", ".local/state")
		if root == "" {
			return nil
		}
		f, err := os.Open(filepath.Join(root, "opencode", "model.json"))
		if err != nil {
			return nil
		}
		defer f.Close()
		type model struct{ ProviderID, ModelID string }
		var cache struct{ Recent, Favorite []model }
		if json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&cache) != nil {
			return nil
		}
		var models []string
		for _, m := range append(cache.Favorite, cache.Recent...) {
			name := m.ProviderID + "/" + m.ModelID
			if modelSlug.MatchString(m.ProviderID) && modelSlug.MatchString(m.ModelID) && !slices.Contains(models, name) {
				models = append(models, name)
			}
			if len(models) == 128 {
				break
			}
		}
		return models
	case "codex":
	default:
		return nil
	}
	root := activityRoot("CODEX_HOME", ".codex")
	if root == "" {
		return nil
	}
	f, err := os.Open(filepath.Join(root, "models_cache.json"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var cache struct {
		Models []struct{ Slug, Visibility string }
	}
	if json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(&cache) != nil {
		return nil
	}
	var models []string
	for _, m := range cache.Models {
		if m.Visibility == "list" && modelSlug.MatchString(m.Slug) && !slices.Contains(models, m.Slug) {
			models = append(models, m.Slug)
		}
		if len(models) == 128 {
			break
		}
	}
	return models
}

var pickerLine = regexp.MustCompile(`(?m)^[ \t]*(›?)[ \t]*[0-9]+\.\s+([^\n]+)`)

func modelPicker(text string) *PermissionControl {
	var title, action string
	switch {
	case strings.HasSuffix(text, "enter select · esc back"):
		title, action = "Select Model and Effort", "model"
	case strings.HasSuffix(text, "enter default · s session · esc back"):
		title, action = "Select Reasoning Level for ", "effort"
	default:
		return nil
	}
	start := strings.LastIndex(text, title)
	if start < 0 {
		return nil
	}
	c := &PermissionControl{Action: action, Cursor: -1}
	for _, m := range pickerLine.FindAllStringSubmatch(text[start:], -1) {
		if m[1] != "" {
			if c.Cursor != -1 {
				return nil
			}
			c.Cursor = len(c.Choices)
		}
		label, _, _ := strings.Cut(strings.TrimSpace(m[2]), "  ")
		c.Choices = append(c.Choices, label)
	}
	if c.Cursor < 0 {
		return nil
	}
	return c
}

func selectModel(s AgentStatus, meta paneMeta, c *PermissionControl, action string) error {
	switch action {
	case "esc", "up", "down":
		return SendTerminalKey(s.PaneID, action)
	}
	for i, label := range c.Choices {
		if action != strconv.Itoa(i+1) {
			continue
		}
		for _, key := range cursorKeys(nil, c.Cursor, i) {
			if err := SendTerminalKey(s.PaneID, key); err != nil {
				return err
			}
		}
		if i != c.Cursor {
			time.Sleep(180 * time.Millisecond)
		}
		s.Output = permissionScreen(s.PaneID, meta)
		next := SessionPermissions(s)
		if next == nil || next.Action != c.Action || next.Cursor < 0 || next.Choices[next.Cursor] != label {
			return ErrQuestionChanged
		}
		if c.Action == "effort" && !strings.Contains(label, "…") {
			// Enter would change the default for other sessions.
			return dispatchTerminalKey(s.PaneID, "s", "s")
		}
		return SendTerminalKey(s.PaneID, "enter")
	}
	return ErrQuestionChanged
}
