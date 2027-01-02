package server

import (
	"context"
	"errors"
	"strings"

	"guaita/herdr"
	"guaita/notify"
)

// Reserve before reading the destination. A queued duplicate could otherwise
// execute against the next question or a replacement using the same pane ID.
func (s *Server) reservePane(id string) (func(), error) {
	if _, busy := s.writers.LoadOrStore(id, struct{}{}); busy {
		return nil, herdr.ErrSubmissionInProgress
	}
	return func() {
		s.promptMu.Lock()
		s.dashboard = dashboardObservation{}
		s.revision++
		s.promptMu.Unlock()
		s.writers.Delete(id)
	}, nil
}

func (s *Server) readTarget(ctx context.Context, id string) (herdr.AgentStatus, error) {
	if err := ctx.Err(); err != nil {
		return herdr.AgentStatus{}, err
	}
	if s.statusProvider != nil {
		return s.statusProvider()
	}
	return herdr.ReadTarget(ctx, s.cfg.Backend, s.cfg.Core, id)
}

func (s *Server) withTarget(ctx context.Context, id string, write func(herdr.AgentStatus, observedPrompt) error) error {
	release, err := s.reservePane(id)
	if err != nil {
		return err
	}
	defer release()
	st, err := s.readTarget(ctx, id)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if id == "" || st.PaneID != id || st.NativeRequest || s.isNativeRequest(st.NativeSession) {
		return herdr.ErrQuestionChanged
	}
	var completion uint64
	for _, p := range st.Panes {
		if p.PaneID == id {
			if p.CaptureMissing {
				return herdr.ErrQuestionChanged
			}
			completion = p.CompletionSeq
		}
	}
	s.promptMu.Lock()
	prompt := s.prompts[id]
	s.promptMu.Unlock()
	if st.Waiting {
		if prompt.id == "" || prompt.observe(st, completion).id != prompt.id {
			return herdr.ErrQuestionChanged
		}
		prompt.status = st
		prompt.status.PromptID = prompt.id
		prompt.status.PromptOutcome = prompt.outcome
		prompt.unavailable = false
	} else if prompt.id != "" {
		prompt.unavailable = true
	}
	return write(st, prompt)
}

func (s *Server) sendConversationMessage(ctx context.Context, id, session, revision, message string) error {
	return s.deliverMessage(ctx, id, session, revision, message, messageAttempt{})
}

type messageAttempt struct {
	nonce, history string
	files          bool
}

func (s *Server) deliverMessage(ctx context.Context, id, session, revision, message string, attempt messageAttempt) error {
	err := s.withTarget(ctx, id, func(st herdr.AgentStatus, _ observedPrompt) error {
		if st.Waiting || herdr.ActivitySessionID(st) != session || !s.acceptsTerminalRevision(st, revision) {
			return herdr.ErrAgentBlocked
		}
		if attempt.history != "" && !s.matchesDisplayedHistory(st, attempt.history) {
			return herdr.ErrAgentBlocked
		}
		for _, p := range st.Panes {
			if p.PaneID != id {
				continue
			}
			if p.Waiting || attempt.files && (p.Agent == "" || p.Backend == "core") {
				return herdr.ErrAgentBlocked
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if s.isNativeRequest(st.NativeSession) {
				return herdr.ErrAgentBlocked
			}
			if attempt.nonce != "" {
				if err := s.deliveries.ReserveTerminal(session, attempt.nonce); err != nil {
					return herdr.ErrSubmissionUnconfirmed
				}
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			if p.Backend == "core" {
				return s.cfg.Core.InputContext(ctx, st, message, false)
			}
			return s.messageSender(ctx, st, message)
		}
		return herdr.ErrAgentBlocked
	})
	if errors.Is(err, herdr.ErrQuestionChanged) || errors.Is(err, herdr.ErrUnknownSession) {
		return herdr.ErrAgentBlocked
	}
	return err
}

func (s *Server) sendTerminalKey(ctx context.Context, id, session, requestID, key string) error {
	err := s.withTarget(ctx, id, func(st herdr.AgentStatus, prompt observedPrompt) error {
		if herdr.ActivitySessionID(st) != session || prompt.unavailable || prompt.status.NativeRequest || prompt.outcome == "sending" {
			return herdr.ErrQuestionChanged
		}
		if interaction := snapshotInteraction(prompt.status); interaction != nil {
			if interaction.Input != herdr.InteractionReview || interaction.ID != requestID || (!strings.HasPrefix(id, "core:") && !herdr.MatchesPromptVersion(prompt.status)) {
				return herdr.ErrQuestionChanged
			}
		} else if requestID != "" || st.Waiting {
			return herdr.ErrQuestionChanged
		}
		for _, p := range st.Panes {
			if p.PaneID == id {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if p.Backend == "core" {
					return s.cfg.Core.InputContext(ctx, st, key, true)
				}
				return herdr.SendTerminalKey(id, key)
			}
		}
		return herdr.ErrQuestionChanged
	})
	if errors.Is(err, herdr.ErrUnknownSession) || errors.Is(err, herdr.ErrSubmissionInProgress) {
		return herdr.ErrQuestionChanged
	}
	return err
}

func (s *Server) sendObservedQuestion(ctx context.Context, id, requestID, action string, reply bool) error {
	var dispatched bool
	err := s.withTarget(ctx, id, func(_ herdr.AgentStatus, prompt observedPrompt) error {
		dispatched = true
		return s.resolveInteraction(ctx, id, prompt, requestID, action, reply)
	})
	if !dispatched {
		return herdr.ErrQuestionChanged
	}
	return err
}

// Only the matching lifecycle can receive an acknowledgement. The monitor
// may have already published the next question during confirmation.
func (s *Server) transition(id, requestID, from, to string) bool {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	p, ok := s.prompts[id]
	if !ok || p.id != requestID || p.outcome != from {
		return false
	}
	p.outcome = to
	s.prompts[id] = p
	return true
}

func (s *Server) resolveInteraction(ctx context.Context, id string, prompt observedPrompt, requestID, action string, reply bool) error {
	if prompt.id != requestID || requestID == "" || prompt.unavailable || prompt.outcome != "" || !acceptsInteractionAction(prompt.status, action, reply) {
		return herdr.ErrQuestionChanged
	}
	return s.dispatchPrompt(id, prompt, action, reply, func() error {
		send := s.interactionSender
		if send == nil {
			return herdr.SendObservedQuestionContext(ctx, id, prompt.fingerprint.content, action, reply, prompt.status)
		}
		return send(id, prompt.fingerprint.content, action, reply, prompt.status)
	})
}

func (s *Server) dispatchPrompt(id string, prompt observedPrompt, action string, reply bool, send func() error) error {
	if !s.transition(id, prompt.id, "", "sending") {
		return herdr.ErrQuestionChanged
	}
	dispatcher := s.cfg.Dispatcher
	var claim notify.Claim
	if dispatcher != nil {
		claim = dispatcher.ClaimPrompt(id, prompt.id)
		if claim.Result != notify.ClaimAcquired {
			s.transition(id, prompt.id, "sending", "")
			return herdr.ErrQuestionChanged
		}
	}
	err := send()
	outcome := "advanced"
	if errors.Is(err, herdr.ErrQuestionChanged) {
		outcome = ""
	} else if err != nil {
		outcome = "unconfirmed"
	}
	s.transition(id, prompt.id, "sending", outcome)
	if dispatcher != nil {
		if reply {
			action = "answered"
		}
		if err != nil {
			action = "unconfirmed"
		}
		dispatcher.FinishWaiting(claim, action, outcome != "")
	}
	return err
}

func (s *Server) sendCoordinatedAction(ctx context.Context, id, action string) error {
	if s.statusProvider == nil && (s.actionPaneSender != nil || s.actionSender != nil) {
		return s.sendPaneAction(id, action)
	}
	if id == "" {
		st, _, _, err := s.pollStatus()
		if err != nil {
			return err
		}
		id = st.PaneID
	}
	err := s.withTarget(ctx, id, func(st herdr.AgentStatus, prompt observedPrompt) error {
		if st.Interaction() != "" || prompt.unavailable || prompt.outcome != "" {
			return errApprovalConsumed
		}
		send := func() error { return s.sendPaneAction(id, action) }
		if prompt.id != "" {
			return s.dispatchPrompt(id, prompt, action, false, send)
		}
		return send()
	})
	if errors.Is(err, herdr.ErrQuestionChanged) || errors.Is(err, herdr.ErrUnknownSession) {
		return errApprovalConsumed
	}
	return err
}

// HandleTelegramAction routes a notification through the same writer as the web UI.
func (s *Server) HandleTelegramAction(source *notify.TelegramNotifier, action notify.TelegramAction) error {
	s.telegramActionMu.RLock()
	defer s.telegramActionMu.RUnlock()
	s.mu.RLock()
	active := source != nil && s.telegramNotifier == source && s.cfg.Dispatcher != nil
	s.mu.RUnlock()
	if !active {
		return errApprovalConsumed
	}
	id := action.PaneID
	err := s.withTarget(context.Background(), id, func(_ herdr.AgentStatus, prompt observedPrompt) error {
		if prompt.id != action.PromptKey || prompt.id == "" || prompt.unavailable || prompt.outcome != "" {
			return errApprovalConsumed
		}
		if prompt.status.PromptType == herdr.PromptTerminalContinue {
			return s.resolveInteraction(context.Background(), id, prompt, action.PromptKey, action.Action, false)
		}
		if reviewOnlyPrompt(prompt.status) || !herdr.MatchesPromptVersion(prompt.status) {
			return errApprovalConsumed
		}
		return s.dispatchPrompt(id, prompt, action.Action, false, func() error { return s.sendPaneAction(id, action.Action) })
	})
	if errors.Is(err, herdr.ErrQuestionChanged) || errors.Is(err, herdr.ErrSubmissionInProgress) || errors.Is(err, herdr.ErrUnknownSession) {
		return errApprovalConsumed
	}
	if err != nil && !errors.Is(err, errApprovalConsumed) {
		return errors.New("Could not confirm delivery. Review the current request in Guaita")
	}
	return err
}
