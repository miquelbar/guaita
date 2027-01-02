package server

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"guaita/herdr"
	"guaita/notify"
	"guaita/request"
)

const approvalRedrawWindow = 4 * time.Second

var promptStatusSuffix = regexp.MustCompile(`\s+\[\d{1,2}:\d{2}\]\s+·\s+\d+\s*tokens$`)
var promptOptionCursor = regexp.MustCompile(`^[❯›»]\s*(\d+[.)]\s+)`)

type promptFingerprint struct {
	session     herdr.NativeSession
	terminal    string
	completion  uint64
	stateChange uint64
	content     string
	input       herdr.InteractionInput
}

type observedPrompt struct {
	id          string
	fingerprint promptFingerprint
	status      herdr.AgentStatus
	lastSeen    time.Time
	outcome     string
	unavailable bool
}

type interactionSnapshot struct {
	ID    string                 `json:"id"`
	Input herdr.InteractionInput `json:"input"`
	State string                 `json:"state"`
}

func snapshotInteraction(status herdr.AgentStatus) *interactionSnapshot {
	input := status.Interaction()
	if !status.Waiting || status.PromptID == "" || input == "" {
		return nil
	}
	state := status.PromptOutcome
	if state == "" {
		state = "pending"
	} else {
		input = herdr.InteractionReview
	}
	return &interactionSnapshot{ID: status.PromptID, Input: input, State: state}
}

func (s *Server) pollStatus() (herdr.AgentStatus, []herdr.AgentStatus, string, error) {
	return s.pollPane("")
}

func (s *Server) pollPane(preferred string) (herdr.AgentStatus, []herdr.AgentStatus, string, error) {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	return s.pollStatusLocked(preferred)
}

func (s *Server) pollStatusLocked(preferred string) (herdr.AgentStatus, []herdr.AgentStatus, string, error) {
	s.dashboard = dashboardObservation{}
	status, waiting, preferred, err := s.readStatus(preferred)
	if err != nil {
		return status, waiting, preferred, err
	}
	now := time.Now()
	completion := make(map[string]uint64, len(status.Panes))
	next := make(map[string]observedPrompt, len(waiting))
	notifications := make([]herdr.AgentStatus, 0, len(waiting))
	for _, pane := range status.Panes {
		completion[pane.PaneID] = pane.CompletionSeq
		old, ok := s.prompts[pane.PaneID]
		if !ok || old.fingerprint.terminal != pane.TerminalID || old.fingerprint.stateChange != pane.StateSeq ||
			old.fingerprint.completion != pane.CompletionSeq {
			continue
		}
		redrawingApproval := old.status.PromptType == herdr.PromptCodexApproval &&
			pane.TerminalID != "" && pane.StateSeq != 0 && !pane.Waiting &&
			now.Sub(old.lastSeen) <= approvalRedrawWindow
		if pane.CaptureMissing || redrawingApproval {
			// A terminal redraw can hide the picker without changing its lifecycle.
			// Keep its identity, but require a new matching capture before acting.
			old.unavailable = true
			next[pane.PaneID] = old
			if pane.CaptureMissing {
				notifications = append(notifications, old.status)
			}
		}
	}
	inbox := s.inboxBySession()
	// Ownership belongs to the source even when no browser has selected
	// the pane yet and the terminal has not entered the blocked state.
	if s.requests != nil {
		for i, summary := range status.Panes {
			status.Panes[i].Decision = ""
			pane, ok := summary.ObservedStatus()
			if !ok && summary.PaneID == status.PaneID {
				pane = status
				ok = true
			}
			if !ok {
				continue
			}
			items := inbox(pane.NativeSession)
			if len(items) == 0 {
				continue
			}
			for _, item := range items {
				if item.State != "pending" {
					continue
				}
				status.Panes[i].Decision = "question"
				if item.Permission {
					status.Panes[i].Decision = "permission"
					break
				}
			}
			if pane.Waiting {
				continue
			}
			pane.Waiting = true
			status.Panes[i].Waiting = true
			waiting = append(waiting, pane)
			if pane.PaneID == status.PaneID {
				status.Waiting = true
			}
		}
		if !status.Waiting && len(inbox(status.NativeSession)) > 0 {
			status.Waiting = true
			waiting = append(waiting, status)
		}
	}
	for i, pane := range waiting {
		if items := inbox(pane.NativeSession); len(items) > 0 {
			setNativeRequest(&pane, items)
		}
		if pane.PaneID == "" || !shouldNotifyInteraction(pane) {
			continue
		}
		if old := next[pane.PaneID]; old.unavailable && !pane.NativeRequest {
			continue
		}
		fingerprint := promptFingerprint{
			session: pane.NativeSession, terminal: pane.TerminalID, completion: completion[pane.PaneID],
			stateChange: pane.StateSeq, content: promptContent(pane), input: pane.Interaction(),
		}
		prompt := s.prompts[pane.PaneID]
		// The first blocked observation can populate a previously unknown
		// sequence. Revalidate all other fields and dispatch with the new version.
		if prompt.id != "" && !prompt.unavailable && prompt.outcome == "" &&
			prompt.fingerprint.stateChange == 0 && pane.StateSeq == 1 && pane.TerminalID != "" &&
			(prompt.status.AgentState == "" || prompt.status.AgentState == "unknown") &&
			pane.AgentState == "blocked" && herdr.IsCodexQuestion(pane.PromptType) {
			prompt.fingerprint.stateChange = pane.StateSeq
		}
		if prompt.fingerprint != fingerprint || prompt.id == "" {
			prompt = observedPrompt{id: generateRandomHex(16), fingerprint: fingerprint}
		}
		pane.PromptID = prompt.id
		pane.PromptOutcome = prompt.outcome
		waiting[i] = pane
		notifications = append(notifications, pane)
		prompt.status = pane
		prompt.lastSeen = now
		prompt.unavailable = false
		next[pane.PaneID] = prompt
	}
	s.prompts = next
	status = s.withPrompt(status)
	s.dispatchWaitingStatuses(notifications)
	return status, waiting, preferred, nil
}

func setNativeRequest(pane *herdr.AgentStatus, items []request.Request) {
	pane.NativeRequest = true
	pane.PromptType = herdr.PromptTerminalReview
	pane.PromptInput = herdr.InteractionReview
	var questions []string
	for _, item := range items {
		pane.NativeRequestIDs = append(pane.NativeRequestIDs, item.ID)
		for _, q := range item.Questions {
			if q.Text != "" {
				questions = append(questions, q.Text)
			}
		}
	}
	pane.PromptText = strings.Join(questions, "\n\n")
	if pane.PromptText == "" {
		pane.PromptText = "Open Requests to answer this request."
	}
	pane.PromptOptions = nil
}

func promptContent(status herdr.AgentStatus) string {
	if strings.HasPrefix(status.PaneID, "core:") {
		return request.ID(status.Output, status.PromptText)
	}
	if status.NativeRequest {
		return "inbox:" + strings.Join(status.NativeRequestIDs, ",")
	}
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

func (s *Server) sendObservedQuestion(ctx context.Context, paneID, requestID, action string, reply bool) error {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.paneSending[paneID] {
		return herdr.ErrSubmissionInProgress
	}
	if _, _, _, err := s.pollStatusLocked(paneID); err != nil {
		return herdr.ErrQuestionChanged
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.resolveInteractionLocked(paneID, requestID, action, reply)
}

func (s *Server) sendTerminalKey(ctx context.Context, paneID, requestID, key string) error {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.paneSending[paneID] {
		return herdr.ErrSubmissionInProgress
	}
	status, _, _, err := s.pollStatusLocked(paneID)
	if ctx.Err() != nil || err != nil || paneID == "" {
		return herdr.ErrQuestionChanged
	}
	prompt := s.prompts[paneID]
	if prompt.unavailable || prompt.status.NativeRequest {
		return herdr.ErrQuestionChanged
	}
	if interaction := snapshotInteraction(prompt.status); interaction != nil {
		if interaction.Input != herdr.InteractionReview || interaction.ID != requestID || (!strings.HasPrefix(paneID, "core:") && !herdr.MatchesPromptVersion(prompt.status)) {
			return herdr.ErrQuestionChanged
		}
	} else if requestID != "" {
		return herdr.ErrQuestionChanged
	}
	for _, pane := range status.Panes {
		if pane.PaneID == paneID && !pane.CaptureMissing {
			if pane.Backend == "core" {
				if status.PaneID != paneID {
					return herdr.ErrQuestionChanged
				}
				return s.withPaneWriteLocked(paneID, func() error { return s.cfg.Core.Input(status, key, true) })
			}
			return herdr.SendTerminalKey(paneID, key)
		}
	}
	return herdr.ErrQuestionChanged
}

func (s *Server) sendConversationMessage(ctx context.Context, paneID, session, revision, message string) error {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.paneSending[paneID] {
		return herdr.ErrSubmissionInProgress
	}
	status, _, _, err := s.pollStatusLocked(paneID)
	if err != nil {
		return err
	}
	if status.PaneID != paneID || herdr.ActivitySessionID(status) != session || status.Waiting || status.NativeRequest {
		return herdr.ErrAgentBlocked
	}
	if s.isNativeRequest(status.NativeSession) || !s.acceptsTerminalRevision(status, revision) {
		return herdr.ErrAgentBlocked
	}
	for _, pane := range status.Panes {
		if pane.PaneID != paneID {
			continue
		}
		if pane.Waiting || pane.CaptureMissing {
			return herdr.ErrAgentBlocked
		}
		if pane.Backend == "core" {
			return s.withPaneWriteLocked(paneID, func() error {
				if err := ctx.Err(); err != nil {
					return err
				}
				return s.cfg.Core.Input(status, message, false)
			})
		}
		return s.sendMessageLocked(ctx, status, message)
	}
	return herdr.ErrAgentBlocked
}

func (s *Server) resolveInteractionLocked(paneID, requestID, action string, reply bool) error {
	prompt := s.prompts[paneID]
	if s.isNativeRequest(prompt.status.NativeSession) || prompt.id != requestID || requestID == "" || prompt.unavailable || prompt.outcome != "" || !acceptsInteractionAction(prompt.status, action, reply) {
		return herdr.ErrQuestionChanged
	}
	dispatcher := s.cfg.Dispatcher
	var claim notify.Claim
	if dispatcher != nil {
		claim = dispatcher.ClaimPrompt(paneID, requestID)
	}
	if claim.Result == notify.ClaimConsumed {
		return herdr.ErrQuestionChanged
	}
	send := s.interactionSender
	if send == nil {
		send = herdr.SendObservedQuestion
	}
	err := send(paneID, prompt.fingerprint.content, action, reply, prompt.status)
	if !errors.Is(err, herdr.ErrQuestionChanged) {
		prompt.outcome = "advanced"
		if err != nil {
			prompt.outcome = "unconfirmed"
		}
		s.prompts[paneID] = prompt
	}
	if dispatcher != nil {
		result := action
		if reply {
			result = "answered"
		}
		if err != nil {
			result = "unconfirmed"
		}
		dispatcher.FinishWaiting(claim, result, prompt.outcome != "")
	}
	return err
}

func acceptsInteractionAction(status herdr.AgentStatus, action string, reply bool) bool {
	switch status.Interaction() {
	case herdr.InteractionReply:
		return reply && strings.TrimSpace(action) != ""
	case herdr.InteractionOpen:
		return !reply && action == "open"
	case herdr.InteractionChoice:
		return !reply && hasInteractionOption(status.PromptOptions, action, true)
	case herdr.InteractionMultiChoice:
		if !reply {
			seen := make(map[string]bool)
			for _, key := range strings.Split(action, ",") {
				if seen[key] || !hasInteractionOption(status.PromptOptions, key, false) {
					return false
				}
				seen[key] = true
			}
			return len(seen) > 0
		}
		return false
	default:
		return false
	}
}

func hasInteractionOption(options []herdr.PromptOption, key string, allowManual bool) bool {
	for _, option := range options {
		if option.Key == key && (allowManual || !option.Manual) {
			return true
		}
	}
	return false
}

func (s *Server) sendMessageLocked(ctx context.Context, status herdr.AgentStatus, message string) error {
	return s.withPaneWriteLocked(status.PaneID, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return s.messageSender(ctx, status, message)
	})
}

// Reserve this destination before releasing the inventory lock. Confirmation
// can take several seconds and must not starve other sessions or the monitor.
func (s *Server) withPaneWriteLocked(id string, write func() error) error {
	if s.paneSending[id] {
		return herdr.ErrSubmissionInProgress
	}
	if s.paneSending == nil {
		s.paneSending = map[string]bool{}
	}
	s.paneSending[id] = true
	s.promptMu.Unlock()
	defer func() { s.promptMu.Lock(); delete(s.paneSending, id); s.dashboard = dashboardObservation{} }()
	return write()
}
