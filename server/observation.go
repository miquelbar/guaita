package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"guaita/herdr"
)

// Only the dashboard can reuse an observation. File access, actions and
// notification triggers require fresh evidence.
type dashboardObservation struct {
	status  herdr.AgentStatus
	until   time.Time
	changed <-chan struct{}
}

func (o dashboardObservation) view(preferred string) (herdr.AgentStatus, bool) {
	if !time.Now().Before(o.until) {
		return herdr.AgentStatus{}, false
	}
	select {
	case <-o.changed:
		return herdr.AgentStatus{}, false
	default:
	}
	if preferred == "" || preferred == o.status.PaneID {
		return o.status, true
	}
	for _, pane := range o.status.Panes {
		if pane.PaneID != preferred {
			continue
		}
		status, ok := pane.ObservedStatus()
		status.Panes = o.status.Panes
		return status, ok
	}
	return o.status, true
}

func (s *Server) pollStatus() (herdr.AgentStatus, []herdr.AgentStatus, string, error) {
	return s.pollPane("")
}

func (s *Server) pollPane(preferred string) (herdr.AgentStatus, []herdr.AgentStatus, string, error) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	return s.refresh(preferred)
}

// Only full inventory readers share this acquisition. The state lock protects
// publication, never a subprocess, history lookup or delivery.
func (s *Server) refresh(preferred string) (herdr.AgentStatus, []herdr.AgentStatus, string, error) {
	for range 2 {
		s.promptMu.Lock()
		version := s.revision
		s.promptMu.Unlock()
		var changed <-chan struct{}
		if s.requests != nil {
			_, changed = s.requests.Watch()
		}
		status, waiting, _, err := s.readStatus(preferred)
		s.promptMu.Lock()
		if version != s.revision {
			s.promptMu.Unlock()
			continue
		}
		s.dashboard = dashboardObservation{}
		if err == nil {
			status, waiting = s.publishLocked(status, waiting)
			if preferred == "" && s.statusProvider == nil && len(status.Panes) > 0 {
				if _, ok := status.Panes[0].ObservedStatus(); ok {
					s.dashboard = dashboardObservation{status, time.Now().Add(min(500*time.Millisecond, s.cfg.PollInterval/2)), changed}
				}
			}
		}
		s.promptMu.Unlock()
		return status, waiting, preferred, err
	}
	return herdr.AgentStatus{}, nil, preferred, errors.New("inventory changed during refresh")
}

func (s *Server) cachedView(preferred string) (herdr.AgentStatus, bool) {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	st, ok := s.dashboard.view(preferred)
	if !ok {
		return herdr.AgentStatus{}, false
	}
	return s.withPrompt(st), true
}

func (s *Server) dashboardStatus(preferred string) herdr.AgentStatus {
	return s.dashboardStatusContext(context.Background(), preferred)
}

func (s *Server) dashboardStatusContext(ctx context.Context, preferred string) herdr.AgentStatus {
	if status, ok := s.cachedView(preferred); ok {
		return status
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	// A retired socket or cancelled fallback must not start another slow inventory.
	if ctx.Err() != nil {
		return herdr.AgentStatus{}
	}
	if status, ok := s.cachedView(preferred); ok {
		return status
	}
	if s.cfg.Backend == "tmux" || s.statusProvider != nil {
		status, _, _, _ := s.refresh(preferred)
		return status
	}
	status, _, _, err := s.refresh("")
	if view, ok := s.cachedView(preferred); ok {
		return view
	}
	if preferred != "" && status.PaneID != preferred && err == nil && ctx.Err() == nil {
		status, _, _, _ = s.refresh(preferred)
	}
	return status
}

func (s *Server) withPrompt(status herdr.AgentStatus) herdr.AgentStatus {
	if prompt := s.prompts[status.PaneID]; !prompt.unavailable {
		status.PromptID = prompt.id
		status.PromptOutcome = prompt.outcome
		if prompt.status.NativeRequest {
			status.NativeRequest = true
			status.NativeRequestIDs = prompt.status.NativeRequestIDs
			status.Waiting = true
			status.PromptType = prompt.status.PromptType
			status.PromptInput = prompt.status.PromptInput
			status.PromptText = prompt.status.PromptText
			status.PromptOptions = nil
		}
	}
	return status
}

// Default to a stable selection. Only an explicit Automatic choice allows
// another pane's prompt to switch the conversation under a reader.
func (s *Server) dashboardFor(r *http.Request) (herdr.AgentStatus, string) {
	preferred := s.preferredPane(r)
	st := s.dashboardStatusContext(r.Context(), preferred)
	if preferred == "" && st.PaneID != "" && len(st.Panes) > 0 {
		key := s.viewKey(r)
		s.mu.Lock()
		if key.id != "" {
			if v, ok := s.views[key]; ok {
				preferred = v.pane
			} else {
				preferred = st.PaneID
				s.saveViewLocked(key, preferred)
			}
		} else if key.admin && !s.adminAuto && s.adminPane == "" {
			s.adminPane = st.PaneID
			preferred = st.PaneID
		}
		if key.id == "" && !key.admin && !s.mobileAuto && s.mobilePane == "" {
			s.mobilePane = st.PaneID
			preferred = st.PaneID
		}
		s.mu.Unlock()
	}
	if preferred != "" && preferred != st.PaneID {
		return herdr.AgentStatus{Panes: st.Panes, HerdrOnline: st.HerdrOnline}, preferred
	}
	return st, preferred
}
