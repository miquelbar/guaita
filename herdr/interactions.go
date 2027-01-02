package herdr

import (
	"fmt"
	"regexp"
	"strings"
)

const PromptTerminalContinue = "terminal_continue"

// InteractionInput describes the controls a backend can offer for an observed request.
type InteractionInput string

const (
	InteractionReview      InteractionInput = "review"
	InteractionReply       InteractionInput = "reply"
	InteractionOpen        InteractionInput = "open"
	InteractionChoice      InteractionInput = "choice"
	InteractionMultiChoice InteractionInput = "multi_choice"
)

func terminalInteractionInput(kind string) InteractionInput {
	switch {
	case kind == PromptTerminalReview:
		return InteractionReview
	case kind == PromptCodexReply:
		return InteractionReply
	case kind == PromptPendingQuestion:
		return InteractionOpen
	case kind == PromptMultipleChoice:
		return InteractionMultiChoice
	case UsesQuestionAction(kind):
		return InteractionChoice
	default:
		return ""
	}
}

// Interaction describes the controls supplied by the backend, including legacy terminal snapshots.
func (s AgentStatus) Interaction() InteractionInput {
	if s.PromptInput != "" {
		return s.PromptInput
	}
	return terminalInteractionInput(s.PromptType)
}

var terminalYesNo = regexp.MustCompile(`(?i)(?:\[y/n\]|\(y/n\))\s*[:?]?$`)
var terminalContinue = regexp.MustCompile(`(?i)^(?:press )?(?:enter|return) to continue(?:[.!…:]|\.\.\.)?$`)
var terminalMenuFooter = regexp.MustCompile(`(?i)\benter to (?:confirm|select|submit)\b`)
var terminalCommand = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

func observeTerminalPrompt(output, agent, state, backend string, stateSeq uint64, blocked bool) (bool, string, string, []PromptOption) {
	waiting, kind, prompt, options := analyzePanePrompt(output, agent, state, blocked)
	lastLine := lastNonEmptyLines(output, 1)
	if (!waiting || kind == "confirm" && len(options) == 0) && terminalContinue.MatchString(lastLine) {
		if prompt == "" {
			prompt = lastLine
		}
		if backend == "herdr" && agent != "" && blocked && stateSeq != 0 {
			return true, PromptTerminalContinue, prompt, []PromptOption{{Key: "continue", Label: "Continue"}}
		}
		return true, PromptTerminalReview, prompt, nil
	}
	if !waiting {
		return false, "", "", nil
	}
	if UsesQuestionAction(kind) {
		if backend == "herdr" && agent != "" && (!IsCodexQuestion(kind) || strings.EqualFold(agent, "codex")) {
			return waiting, kind, prompt, options
		}
		return true, PromptTerminalReview, prompt, nil
	}
	if kind == PromptTerminalReview {
		return true, kind, prompt, nil
	}
	if blocked || (kind == "confirm" && terminalYesNo.MatchString(lastLine)) ||
		(len(options) > 0 && terminalMenuFooter.MatchString(lastLine)) ||
		(kind == "question" && len(options) == 0 && IsExplicitInputPrompt(prompt)) {
		return true, PromptTerminalReview, prompt, nil
	}
	return false, "", "", nil
}

// SendTerminalKey forwards one explicit key selected while viewing the terminal.
func SendTerminalKey(paneID, key string) error {
	var tmuxKey string
	switch key {
	case "enter":
		tmuxKey = "Enter"
	case "esc":
		tmuxKey = "Escape"
	case "left", "right", "up", "down":
		tmuxKey = strings.ToUpper(key[:1]) + key[1:]
	case "y", "n":
		tmuxKey = key
	default:
		return ErrQuestionChanged
	}
	return dispatchTerminalKey(paneID, key, tmuxKey)
}

func dispatchTerminalKey(paneID, key, tmuxKey string) error {
	activePaneMu.RLock()
	meta, ok := knownPanes[paneID]
	activePaneMu.RUnlock()
	if !ok {
		return ErrQuestionChanged
	}
	if meta.backend == "herdr" {
		return sendQuestionKeys(FindHerdrBinary(), paneID, []string{key})
	}
	if meta.backend != "tmux" || !tmuxPaneID.MatchString(paneID) || !tmuxPID.MatchString(meta.panePID) ||
		!tmuxPID.MatchString(meta.serverPID) || !terminalCommand.MatchString(meta.command) {
		return ErrQuestionChanged
	}
	bin, err := lookPath("tmux")
	if err != nil {
		return err
	}
	samePane := fmt.Sprintf("#{&&:#{==:#{pid},%s},#{==:#{pane_pid},%s}}", meta.serverPID, meta.panePID)
	ready := fmt.Sprintf("#{&&:#{==:#{pane_in_mode},0},#{==:#{pane_current_command},%s}}", meta.command)
	condition := "#{&&:" + samePane + "," + ready + "}"
	send := "send-keys -t " + paneID + " " + tmuxKey + " ; display-message -p guaita-key-sent"
	out, err := terminalExec(bin, "if-shell", "-F", "-t", paneID, condition, send).Output()
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) != "guaita-key-sent" {
		return ErrQuestionChanged
	}
	return nil
}
