package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	ErrUnknownSession = errors.New("unknown Herdr session")
	ErrAgentKind      = errors.New("unsupported agent kind")
	ErrAgentMissing   = errors.New("agent executable is not installed")
	herdrPaneID       = regexp.MustCompile(`^w[0-9A-Za-z]+:p[0-9A-Za-z]+$`)
	herdrWorkspaceID  = regexp.MustCompile(`^w[0-9A-Za-z]+$`)
)

// AgentTool identifies an installed agent that Guaita can start in a Herdr pane.
type AgentTool struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var agentTools = []AgentTool{
	{"codex", "Codex"},
	{"agy", "Antigravity"},
	{"amp", "Amp"},
	{"claude", "Claude Code"},
	{"cline", "Cline"},
	{"copilot", "Copilot CLI"},
	{"cursor", "Cursor"},
	{"devin", "Devin"},
	{"droid", "Droid"},
	{"gemini", "Gemini CLI"},
	{"grok", "Grok"},
	{"hermes", "Hermes"},
	{"kilo", "Kilo"},
	{"kimi", "Kimi"},
	{"kiro", "Kiro"},
	{"letta", "Letta"},
	{"maki", "Maki"},
	{"mastracode", "Mastra Code"},
	{"muse", "Muse"},
	{"omp", "Oh My Pi"},
	{"opencode", "OpenCode"},
	{"pi", "Pi"},
	{"qodercli", "Qoder CLI"},
	{"qwen", "Qwen Code"},
	{"vibe", "Vibe"},
}

func installedAgent(kind string) string {
	names := []string{kind}
	switch kind {
	case "cursor":
		names = []string{"cursor-agent"}
	case "kiro":
		names = []string{"kiro-cli"}
	case "kilo":
		names = []string{"kilo", "kilocode"}
	}
	locations := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home, err := os.UserHomeDir(); err == nil {
		locations = append([]string{filepath.Join(home, ".local", "bin")}, locations...)
	}
	for _, name := range names {
		if path, err := lookPath(name); err == nil && filepath.IsAbs(path) {
			return path
		}
		for _, location := range locations {
			path := filepath.Join(location, name)
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
				return path
			}
		}
	}
	return ""
}

// AvailableAgentTools lists the supported tools present on the Guaita host.
func AvailableAgentTools() []AgentTool {
	available := make([]AgentTool, 0)
	for _, tool := range agentTools {
		if installedAgent(tool.ID) != "" {
			available = append(available, tool)
		}
	}
	return available
}

func sessionPanes(bin string) (paneListOutput, error) {
	var panes paneListOutput
	raw, err := terminalExec(bin, "pane", "list").Output()
	if err != nil {
		return panes, err
	}
	return panes, json.Unmarshal(raw, &panes)
}

// CreateSession opens a Herdr tab with a supported agent in the selected workspace.
// If the pane was created but the agent did not become ready, the pane ID is still returned.
func CreateSession(kind, sourcePane string) (string, error) {
	return CreateSessionWithMode(kind, sourcePane, "", false)
}

func CreateSessionWithMode(kind, sourcePane, mode string, confirmed bool) (string, error) {
	return CreateSessionWithModel(kind, sourcePane, mode, confirmed, "")
}
func CreateSessionWithModel(kind, sourcePane, mode string, confirmed bool, model string) (string, error) {
	return CreateWorkspaceSession(kind, sourcePane, mode, confirmed, model, "")
}

// CreateWorkspaceSession preserves the host workspace. With a profile the
// launcher owns the inner PTY and Herdr retains the outer terminal controls.
func CreateWorkspaceSession(kind, sourcePane, mode string, confirmed bool, model, profile string) (string, error) {
	flags, err := permissionArgs(kind, mode, confirmed)
	if model != "" {
		if !slices.Contains(ModelsForAgent(kind), model) {
			return "", ErrAgentKind
		}
		flags = append(flags, "--model", model)
	}
	if err != nil {
		return "", err
	}
	var matched bool
	for _, tool := range agentTools {
		if tool.ID == kind {
			matched = true
			break
		}
	}
	if !matched {
		return "", ErrAgentKind
	}
	executable := installedAgent(kind)
	if executable == "" {
		return "", ErrAgentMissing
	}
	if sourcePane != "" && !herdrPaneID.MatchString(sourcePane) {
		return "", ErrUnknownSession
	}
	sourceWorkspace, _, _ := strings.Cut(sourcePane, ":")
	bin := FindHerdrBinary()
	panes, err := sessionPanes(bin)
	if err != nil {
		return "", err
	}
	var workspace, directory string
	for _, pane := range panes.Result.Panes {
		if sourceWorkspace != "" && pane.WorkspaceID != sourceWorkspace {
			continue
		}
		if workspace == "" || pane.Focused || pane.PaneID == sourcePane {
			workspace, directory = pane.WorkspaceID, pane.Directory
		}
		if pane.PaneID == sourcePane {
			break
		}
	}
	if sourcePane != "" && !herdrWorkspaceID.MatchString(workspace) {
		return "", ErrUnknownSession
	}

	var args []string
	if workspace == "" {
		args = []string{"workspace", "create", "--label", "Guaita", "--no-focus"}
	} else {
		args = []string{"tab", "create", "--workspace", workspace, "--label", kind, "--no-focus"}
	}
	if filepath.IsAbs(directory) {
		args = append(args, "--cwd", directory)
	}
	raw, err := terminalExec(bin, args...).Output()
	if err != nil {
		return "", err
	}
	var created struct {
		Result struct {
			RootPane struct {
				ID       string `json:"pane_id"`
				Terminal string `json:"terminal_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		return "", err
	}
	id := created.Result.RootPane.ID
	if !herdrPaneID.MatchString(id) {
		return "", errors.New("Herdr did not return the new pane")
	}
	if profile != "" {
		terminal := created.Result.RootPane.Terminal
		if terminal == "" {
			return id, ErrUnknownSession
		}
		self, err := os.Executable()
		if err != nil {
			return id, err
		}
		config, err := filepath.Abs(profile)
		if err != nil {
			return id, err
		}
		args := append([]string{self, "run", "-config", config, "-share", "-pane", id, "-terminal", terminal, "-agent", kind, "--", executable}, flags...)
		for i, v := range args {
			if strings.ContainsAny(v, "\r\n\x00") {
				return id, ErrAgentKind
			}
			args[i] = "'" + strings.ReplaceAll(v, "'", "'\\''") + "'"
		}
		return id, terminalExec(bin, "pane", "run", id, "exec "+strings.Join(args, " ")).Run()
	}
	if kind == "vibe" {
		// Herdr does not offer a native agent-start kind for Vibe.
		quoted := "'" + strings.ReplaceAll(executable, "'", "'\"'\"'") + "'"
		if len(flags) > 0 {
			quoted += " " + strings.Join(flags, " ")
		}
		if err := terminalExec(bin, "pane", "run", id, quoted).Run(); err != nil {
			return id, err
		}
		// Its startup hook reports readiness after any workspace trust prompt has been handled.
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			current, err := sessionPanes(bin)
			if err != nil {
				return id, err
			}
			for _, pane := range current.Result.Panes {
				if pane.PaneID == id && pane.Agent == "vibe" && pane.AgentStatus == "idle" {
					return id, nil
				}
			}
			time.Sleep(150 * time.Millisecond)
		}
		return id, errors.New("Vibe has not reported readiness")
	}
	name := "guaita-" + strings.ToLower(strings.ReplaceAll(id, ":", "-"))
	args = []string{"agent", "start", name, "--kind", kind, "--pane", id}
	if len(flags) > 0 {
		args = append(append(args, "--"), flags...)
	}
	err = terminalExec(bin, args...).Run()
	return id, err
}

// CloseSession closes a specific, currently registered Herdr pane.
func CloseSession(id string) error {
	return closeSession(context.Background(), id, "")
}

// CloseObservedSession binds a browser close request to the listed terminal.
func CloseObservedSession(ctx context.Context, id, version string) error {
	if version == "" {
		return ErrUnknownSession
	}
	return closeSession(ctx, id, version)
}

func closeSession(ctx context.Context, id, version string) error {
	if !herdrPaneID.MatchString(id) {
		return ErrUnknownSession
	}
	bin := FindHerdrBinary()
	panes, err := sessionPanes(bin)
	if err != nil {
		return err
	}
	for _, pane := range panes.Result.Panes {
		if pane.PaneID == id {
			if version != "" && (pane.TerminalID == "" || terminalDigest(pane.TerminalID) != version) {
				return ErrUnknownSession
			}
			return terminalExecContext(ctx, bin, "pane", "close", id).Run()
		}
	}
	return ErrUnknownSession
}
