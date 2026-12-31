package server

import (
	"net/http"
	"time"

	"guaita/herdr"
)

// Only the dashboard can reuse an observation. File access, actions and
// notification triggers always acquire a fresh inventory under promptMu.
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

func (s *Server) dashboardStatus(preferred string) herdr.AgentStatus {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	if status, ok := s.dashboard.view(preferred); ok {
		return s.withPrompt(status)
	}
	// Acquire without a preference so the implicit view always follows the
	// backend's waiting/focused policy, regardless of which client arrived first.
	if s.cfg.Backend == "tmux" || s.statusProvider != nil {
		status, _, _, _ := s.pollStatusLocked(preferred)
		return status
	}
	var changed <-chan struct{}
	if s.requests != nil {
		_, changed = s.requests.Watch()
	}
	status, _, _, err := s.pollStatusLocked("")
	if err == nil && len(status.Panes) > 0 {
		if _, ok := status.Panes[0].ObservedStatus(); ok {
			s.dashboard = dashboardObservation{status, time.Now().Add(min(500*time.Millisecond, s.cfg.PollInterval/2)), changed}
			if view, ok := s.dashboard.view(preferred); ok {
				return s.withPrompt(view)
			}
		}
	}
	if preferred != "" && status.PaneID != preferred && err == nil {
		status, _, _, _ = s.pollStatusLocked(preferred)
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
	st := s.dashboardStatus(preferred)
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
