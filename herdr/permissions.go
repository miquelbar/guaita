package herdr

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Only server-defined arguments may reach an agent launcher.
type PermissionMode struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
	Risk   bool   `json:"risk,omitempty"`
	args   string
}

var permissionModes = map[string][]PermissionMode{
	"codex": {
		{"ask", "Ask for approval", "Work in the workspace and ask for broader access.", false, "--sandbox workspace-write --ask-for-approval on-request"},
		{"review", "Approve for me", "Review requests automatically and ask about risky actions.", false, "--approve-for-me"},
		{"read", "Read only", "Ask before editing files.", false, "--sandbox read-only --ask-for-approval on-request"},
		{"full", "Full access", "Allow commands outside the sandbox without approval.", true, "--sandbox danger-full-access --ask-for-approval never"},
	},
	"agy": {
		{"plan", "Plan", "Review a plan before implementation.", false, "--mode plan"},
		{"edits", "Accept edits", "Allow file edits automatically.", false, "--mode accept-edits"},
		{"auto", "Auto", "Allow edits and safe commands when supported by the account.", false, "--mode auto"},
	},
	"claude": {
		{"manual", "Manual", "Ask before changes that require permission.", false, "--permission-mode manual"},
		{"plan", "Plan", "Inspect the project and propose a plan.", false, "--permission-mode plan"},
		{"edits", "Accept edits", "Allow file edits automatically.", false, "--permission-mode acceptEdits"},
		{"auto", "Auto", "Use automatic review when available.", false, "--permission-mode auto"},
		{"deny", "Deny on prompt", "Deny actions that would need approval.", false, "--permission-mode dontAsk"},
	},
	"vibe": {
		{"ask", "Ask", "Ask before running tools that need permission.", false, "--agent ask"},
		{"edits", "Accept edits", "Allow file edits automatically.", false, "--agent accept-edits"},
		{"smart", "Smart approve", "Run safe tools and ask about risky actions.", false, "--agent smart-approve"},
		{"auto", "Auto approve", "Allow all tool calls without asking.", true, "--agent auto-approve"},
	},
	"kimi": {
		{"plan", "Plan", "Start in planning mode.", false, "--plan"},
		{"yolo", "YOLO", "Approve regular tool calls automatically.", true, "--yolo"},
		{"auto", "Auto", "Allow autonomous execution without questions.", true, "--auto"},
	},
	"opencode": {
		{"auto", "Auto approve", "Approve permissions unless explicitly denied.", true, "--auto"},
	},
}

func ModesForAgent(agent string) []PermissionMode { return permissionModes[agent] }

func permissionArgs(agent, mode string, confirmed bool) ([]string, error) {
	if mode == "" {
		return nil, nil
	}
	for _, option := range permissionModes[agent] {
		if mode == option.ID && (!option.Risk || confirmed) {
			return strings.Fields(option.args), nil
		}
	}
	return nil, ErrAgentKind
}

// PermissionControl describes the native interaction visible in this exact pane.
type PermissionControl struct {
	Version string   `json:"version"`
	Action  string   `json:"action"`
	Choices []string `json:"choices,omitempty"`
	Cursor  int      `json:"cursor"`
}

var codexModeLine = regexp.MustCompile(`(?m)^[ \t]*(›?)[ \t]*([1-9])\.\s+(Ask for approval|Approve for me|Full Access|Read Only)([ \t]+\(current\))?([ \t]{2,}|\r?$)`)
var kimiInput = regexp.MustCompile(`(?m)^[ \t]*│[ \t]*>[ \t]*│[ \t]*\r?\n[ \t]*╰─`)
var paletteTitle = regexp.MustCompile(`(?mi)^[ \t]*Commands[ \t]+esc[ \t]*\r?$`)
var nativeInput = regexp.MustCompile(`(?m)^[ \t]*│?[ \t]*[›>❯][ \t]+(/permissions?|/model)[ \t]*│?[ \t]*\r?$`)

func SessionPermissions(s AgentStatus) *PermissionControl {
	var agent string
	for _, p := range s.Panes {
		if p.PaneID == s.PaneID && p.Backend != "core" && !p.CaptureMissing {
			agent = p.Agent
			break
		}
	}
	if agent == "" || s.AgentState == "working" || s.NativeRequest || s.TerminalID == "" || strings.TrimSpace(s.Output) == "" {
		return nil
	}
	text := withoutCodexSidebar(s.Output)
	c := &PermissionControl{Cursor: -1}
	picker := modelPicker(strings.TrimSpace(text))
	switch {
	case agent == "codex" && picker != nil:
		c = picker
	case agent == "codex" && strings.Contains(text, "Update Model Permissions") && strings.HasSuffix(strings.TrimSpace(text), "enter select · esc back"):
		menu := text[strings.LastIndex(text, "Update Model Permissions"):]
		for _, m := range codexModeLine.FindAllStringSubmatch(menu, -1) {
			if m[2] != fmt.Sprint(len(c.Choices)+1) {
				return nil
			}
			if m[1] != "" {
				if c.Cursor >= 0 {
					return nil
				}
				c.Cursor = len(c.Choices)
			}
			c.Choices = append(c.Choices, strings.Join(strings.Fields(m[3]+m[4]), " "))
		}
		if c.Cursor < 0 || len(c.Choices) < 2 {
			return nil
		}
		c.Action = "select"
	case agent == "kimi" && strings.Contains(text, "Select permission mode") && strings.Contains(text, "Manual") && strings.Contains(text, "Auto"):
		c.Action = "picker"
	case agent == "opencode" && (strings.Contains(text, "Enable auto-approve permissions") || strings.Contains(text, "Disable auto-approve permissions")) && paletteTitle.MatchString(text):
		c.Action = "toggle"
		if strings.Contains(text, "Enable auto-approve permissions") {
			c.Choices = []string{"Enable auto-approve permissions"}
		} else {
			c.Choices = []string{"Disable auto-approve permissions"}
		}
	case s.Waiting || s.AgentState == "blocked":
		return nil
	case agent == "codex":
		f := observeCodexSubmission(text, "")
		if !f.hasComposer || (strings.TrimSpace(f.draft) != "" && strings.TrimSpace(f.draft) != "Ask Codex to do anything") {
			return nil
		}
		c.Action = "open"
	case agent == "kimi" && kimiInput.MatchString(text):
		c.Action = "open"
	case agent == "agy" || agent == "claude" || agent == "vibe":
		c.Action = "cycle"
	case agent == "opencode" && !paletteTitle.MatchString(text) && !strings.Contains(text, "Update Available"):
		c.Action = "palette"
	default:
		return nil
	}
	c.Version = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{s.PaneID, s.TerminalID, agent, s.NativeSession.Value, c.Action, text}, "\x00"))))[:32]
	return c
}

// Validate every action against a fresh snapshot. Never accept arbitrary CLI text or keys.
func ChangePermissions(s AgentStatus, version, action string) error {
	c := SessionPermissions(s)
	if c == nil || c.Version != version {
		return ErrQuestionChanged
	}
	activePaneMu.RLock()
	meta, ok := knownPanes[s.PaneID]
	activePaneMu.RUnlock()
	if !ok || !meta.isAgent || (meta.backend != "tmux" && meta.backend != "herdr") {
		return ErrQuestionChanged
	}
	for _, p := range s.Panes {
		if p.PaneID == s.PaneID && (p.Agent != meta.agent || p.Backend != meta.backend) {
			return ErrQuestionChanged
		}
	}
	key := func(k, t string) error { return dispatchTerminalKey(s.PaneID, k, t) }
	switch c.Action {
	case "cycle":
		if action == "cycle" {
			return key("shift+tab", "BTab")
		}
	case "palette":
		if action != "palette" {
			return ErrQuestionChanged
		}
		if err := key("ctrl+p", "C-p"); err != nil {
			return err
		}
		time.Sleep(220 * time.Millisecond)
		if !paletteTitle.MatchString(permissionScreen(s.PaneID, meta)) {
			return ErrQuestionChanged
		}
		return permissionText(s.PaneID, meta, "auto-approve permissions")
	case "model", "effort":
		return selectModel(s, meta, c, action)
	case "open":
		if action != "open" && !(action == "model" && meta.agent == "codex") {
			return ErrQuestionChanged
		}
		command := "/permissions"
		if action == "model" {
			command = "/model"
		}
		if meta.agent == "kimi" {
			command = "/permission"
		}
		if err := permissionText(s.PaneID, meta, command); err != nil {
			return err
		}
		time.Sleep(250 * time.Millisecond)
		screen := permissionScreen(s.PaneID, meta)
		matches := nativeInput.FindAllStringSubmatch(screen, -1)
		if len(matches) > 0 && matches[len(matches)-1][1] == command {
			return SendTerminalKey(s.PaneID, "enter")
		}
	case "toggle":
		if action == "enter" || action == "esc" {
			return SendTerminalKey(s.PaneID, action)
		}
	case "picker":
		switch action {
		case "up", "down", "enter", "esc":
			return SendTerminalKey(s.PaneID, action)
		}
	case "select":
		if action == "esc" {
			return SendTerminalKey(s.PaneID, action)
		}
		for i := range c.Choices {
			if action != fmt.Sprint(i+1) {
				continue
			}
			for _, k := range cursorKeys(nil, c.Cursor, i) {
				if err := SendTerminalKey(s.PaneID, k); err != nil {
					return err
				}
			}
			if i != c.Cursor {
				time.Sleep(160 * time.Millisecond)
			}
			s.Output = permissionScreen(s.PaneID, meta)
			next := SessionPermissions(s)
			if next == nil || next.Action != "select" || next.Cursor != i || i >= len(next.Choices) || next.Choices[i] != c.Choices[i] {
				return ErrQuestionChanged
			}
			return SendTerminalKey(s.PaneID, "enter")
		}
	}
	return ErrQuestionChanged
}

func permissionScreen(id string, meta paneMeta) string {
	if meta.backend == "herdr" {
		return readPane(FindHerdrBinary(), id)
	}
	out, _ := terminalExec("tmux", "capture-pane", "-p", "-t", id).Output()
	return string(out)
}

func permissionText(id string, meta paneMeta, text string) error {
	if meta.backend == "herdr" {
		return terminalExec(FindHerdrBinary(), "pane", "send-text", id, text).Run()
	}
	// Only fixed strings from the native controls above reach tmux.
	return dispatchTerminalKey(id, "", "-l '"+text+"'")
}
