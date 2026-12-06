package server

import (
	"errors"
	"regexp"
	"strings"

	"guaita/herdr"
)

var promptStatusSuffix = regexp.MustCompile(`\s+\[\d{1,2}:\d{2}\]\s+·\s+\d+\s*tokens$`)
var promptOptionCursor = regexp.MustCompile(`^[❯›»]\s*(\d+[.)]\s+)`)

type promptFingerprint struct {
	terminal    string
	completion  uint64
	stateChange uint64
	content     string
}

type observedPrompt struct {
	id          string
	fingerprint promptFingerprint
	status      herdr.AgentStatus
	used        bool
}

func (s *Server) pollStatus() (herdr.AgentStatus, []herdr.AgentStatus, string, error) {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	return s.pollStatusLocked()
}

func (s *Server) pollStatusLocked() (herdr.AgentStatus, []herdr.AgentStatus, string, error) {
	status, waiting, preferred, err := s.readStatus()
	if err != nil {
		s.prompts = nil
		return status, waiting, preferred, err
	}
	completion := make(map[string]uint64, len(status.Panes))
	for _, pane := range status.Panes {
		completion[pane.PaneID] = pane.CompletionSeq
	}
	next := make(map[string]observedPrompt, len(waiting))
	for i, pane := range waiting {
		if pane.PaneID == "" || !isActionablePrompt(pane.PromptType, pane.PromptText, pane.AgentState, len(pane.PromptOptions)) {
			continue
		}
		fingerprint := promptFingerprint{
			terminal: pane.TerminalID, completion: completion[pane.PaneID],
			stateChange: pane.StateSeq, content: promptContent(pane),
		}
		prompt := s.prompts[pane.PaneID]
		if prompt.fingerprint != fingerprint || prompt.id == "" {
			prompt = observedPrompt{id: generateRandomHex(16), fingerprint: fingerprint}
		}
		pane.PromptID = prompt.id
		pane.PromptUsed = prompt.used
		waiting[i] = pane
		prompt.status = pane
		next[pane.PaneID] = prompt
	}
	s.prompts = next
	status.PromptID = next[status.PaneID].id
	status.PromptUsed = next[status.PaneID].used
	s.dispatchWaitingStatuses(waiting)
	return status, waiting, preferred, nil
}

func promptContent(status herdr.AgentStatus) string {
	if id := herdr.QuestionActionID(status.PromptType, status.PromptText, status.PromptOptions); id != "" {
		return id
	}
	var content strings.Builder
	content.WriteString(status.PromptType)
	content.WriteByte('\n')
	for _, line := range strings.Split(status.PromptText, "\n") {
		line = strings.TrimSpace(line)
		line = promptStatusSuffix.ReplaceAllString(line, "")
		line = promptOptionCursor.ReplaceAllString(line, "$1")
		content.WriteString(line)
		content.WriteByte('\n')
	}
	for _, choice := range status.PromptOptions {
		content.WriteByte('\n')
		content.WriteString(choice.Key)
		content.WriteByte(' ')
		content.WriteString(choice.Label)
	}
	return content.String()
}

func (s *Server) sendObservedQuestion(paneID, requestID, action string, reply bool) error {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	s.pollStatusLocked()
	prompt := s.prompts[paneID]
	if prompt.id != requestID || requestID == "" || prompt.used || !herdr.UsesQuestionAction(prompt.status.PromptType) {
		return herdr.ErrQuestionChanged
	}
	err := herdr.SendObservedQuestion(paneID, prompt.fingerprint.content, action, reply, prompt.status)
	if errors.Is(err, herdr.ErrQuestionChanged) {
		delete(s.prompts, paneID)
	} else {
		// A failed or unconfirmed send may have delivered input. Require a new observation before retrying.
		prompt.used = true
		s.prompts[paneID] = prompt
	}
	return err
}
