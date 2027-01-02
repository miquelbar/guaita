package herdr

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var tmuxPaneID = regexp.MustCompile(`^%[0-9]+$`)
var tmuxPID = regexp.MustCompile(`^[1-9][0-9]*$`)
var codexProcess = regexp.MustCompile(`^codex(?:[-_][a-zA-Z0-9_-]+)?$`)

const tmuxActivityOption = "@guaita_activity"

func tmuxAgent(command string) string {
	switch command {
	case "claude", "claude-code":
		return "claude"
	case "agy", "hermes", "opencode", "vibe":
		return command
	default:
		if codexProcess.MatchString(command) {
			return "codex"
		}
		return ""
	}
}

func tmuxForegroundGroup(panePID string) string {
	if !tmuxPID.MatchString(panePID) {
		return ""
	}
	out, err := terminalExec("ps", "-p", panePID, "-o", "tpgid=").Output()
	group := strings.TrimSpace(string(out))
	if err != nil || !tmuxPID.MatchString(group) {
		return ""
	}
	return group
}

func tmuxNativeSession(agent, marker, panePID string) NativeSession {
	provider, value, _ := strings.Cut(marker, ":")
	id, group, _ := strings.Cut(value, ":")
	if agent == "" || provider != agent || !nativeSessionID.MatchString(id) ||
		!tmuxPID.MatchString(group) || tmuxForegroundGroup(panePID) != group {
		return NativeSession{}
	}
	return NativeSession{Agent: provider, Kind: "id", Value: id}
}

// ReportTmuxActivity handles a conversation lifecycle hook inside a tmux pane.
func ReportTmuxActivity(agent string, input io.Reader) error {
	paneID := os.Getenv("TMUX_PANE")
	if !tmuxPaneID.MatchString(paneID) || os.Getenv("TMUX") == "" {
		return nil
	}
	switch agent {
	case "codex", "claude", "vibe":
	default:
		return errors.New("unsupported tmux agent hook")
	}
	var event struct {
		Name   string `json:"hook_event_name"`
		ID     string `json:"session_id"`
		Parent string `json:"parent_session_id"`
	}
	if err := json.NewDecoder(io.LimitReader(input, 1<<20)).Decode(&event); err != nil {
		return errors.New("invalid tmux hook event")
	}
	if event.Parent != "" || !nativeSessionID.MatchString(event.ID) {
		return nil
	}
	if agent == "codex" {
		if inherited := os.Getenv("CODEX_THREAD_ID"); inherited != "" && inherited != event.ID {
			return nil
		}
	}
	bin, err := lookPath("tmux")
	if err != nil {
		return errors.New("tmux executable not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	marker := agent + ":" + event.ID + ":"
	var args []string
	switch event.Name {
	case "SessionStart", "session_start":
		pid, err := exec.CommandContext(ctx, bin, "display-message", "-p", "-t", paneID, "#{pane_pid}").Output()
		if err != nil {
			return errors.New("could not identify the tmux pane")
		}
		group := tmuxForegroundGroup(strings.TrimSpace(string(pid)))
		if group == "" {
			return errors.New("could not identify the tmux foreground process")
		}
		args = []string{"set-option", "-p", "-t", paneID, tmuxActivityOption, marker + group}
	case "SessionEnd", "session_end":
		// An older session can finish after a replacement session has started.
		condition := "#{m:" + marker + "*,#{" + tmuxActivityOption + "}}"
		unset := "set-option -pu -t " + paneID + " " + tmuxActivityOption
		args = []string{"if-shell", "-F", "-t", paneID, condition, unset}
	default:
		return nil
	}
	if err := exec.CommandContext(ctx, bin, args...).Run(); err != nil {
		return errors.New("could not update the tmux conversation reference")
	}
	return nil
}

// GetTmuxStatus selects tmux explicitly even while Herdr is available.
func GetTmuxStatus(preferredPane string) (AgentStatus, []AgentStatus, error) {
	status, waiting, ok := getTmuxStatus(preferredPane)
	if !ok {
		return AgentStatus{Output: "tmux offline or inactive"}, nil, errors.New("no active tmux panes")
	}
	return status, waiting, nil
}

func sendTmuxMessage(paneID, message string, meta paneMeta) error {
	multiline := strings.ContainsRune(message, '\n')
	if multiline && meta.blocked {
		return ErrAgentBlocked
	}
	if multiline && (!tmuxPaneID.MatchString(paneID) || tmuxAgent(meta.command) == "" ||
		!tmuxPID.MatchString(meta.panePID) || !tmuxPID.MatchString(meta.serverPID)) {
		return ErrMultilineUnsupported
	}
	bin, err := lookPath("tmux")
	if err != nil {
		return err
	}
	buffer := "guaita-" + rand.Text()
	load := terminalExec(bin, "load-buffer", "-b", buffer, "-")
	load.Stdin = strings.NewReader(message)
	if err := load.Run(); err != nil {
		return err
	}
	pasted := false
	defer func() {
		if !pasted {
			_ = terminalExec(bin, "delete-buffer", "-b", buffer).Run()
		}
	}()
	if !multiline {
		if err := terminalExec(bin, "paste-buffer", "-d", "-b", buffer, "-t", paneID).Run(); err != nil {
			return err
		}
		pasted = true
		return terminalExec(bin, "send-keys", "-t", paneID, "Enter").Run()
	}

	// Evaluate the current foreground and paste mode in the same tmux queue as paste and Enter.
	samePane := fmt.Sprintf("#{&&:#{==:#{pid},%s},#{==:#{pane_pid},%s}}", meta.serverPID, meta.panePID)
	ready := fmt.Sprintf("#{&&:#{bracket_paste_flag},#{&&:#{==:#{pane_in_mode},0},#{==:#{pane_current_command},%s}}}", meta.command)
	condition := "#{&&:" + samePane + "," + ready + "}"
	paste := "paste-buffer -dpr -b " + buffer + " -t " + paneID
	submit := paste + " ; send-keys -t " + paneID + " Enter ; display-message -p guaita-submitted"
	out, err := terminalExec(bin, "if-shell", "-F", "-t", paneID, condition, submit).Output()
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) != "guaita-submitted" {
		return ErrMultilineUnsupported
	}
	pasted = true
	return nil
}
