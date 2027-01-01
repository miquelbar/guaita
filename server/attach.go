package server

import (
	"context"
	"strings"
	"time"

	"guaita/herdr"
)

func nativeRefs(status herdr.AgentStatus) map[string]herdr.NativeSession {
	refs := make(map[string]herdr.NativeSession)
	for _, p := range status.Panes {
		var ref herdr.NativeSession
		if p.Backend == "tmux" {
			ref = p.TmuxSession
		}
		if obs, ok := p.ObservedStatus(); ok {
			ref = obs.NativeSession
		}
		if p.PaneID == status.PaneID && status.NativeSession.Value != "" {
			if ref.Value != "" && ref != status.NativeSession {
				return nil
			}
			ref = status.NativeSession
		}
		if _, exists := refs[p.PaneID]; exists {
			return nil
		}
		refs[p.PaneID] = ref
	}
	return refs
}

type liveIdentity struct{ pane, terminal, backend string }

func (s *Server) liveTargets(status herdr.AgentStatus) map[[2]string]liveIdentity {
	refs := nativeRefs(status)
	targets := map[[2]string]liveIdentity{}
	for _, p := range status.Panes {
		if p.PaneID == "" || p.TerminalID == "" || p.CaptureMissing || (p.Backend != "herdr" && p.Backend != "tmux") {
			continue
		}
		ref := refs[p.PaneID]
		for source, enabled := range s.cfg.AttachLive {
			if !enabled || !strings.EqualFold(source, p.Agent) || matchingPane(source, ref.Value, refs) != p.PaneID {
				continue
			}
			targets[[2]string{source, ref.Value}] = liveIdentity{p.PaneID, p.TerminalID, p.Backend}
		}
	}
	return targets
}

// A successful grant is never automatically recreated, including after unlink.
func (s *Server) excludeAuto(source, id string) {
	if s.cfg.AttachLive[source] {
		if s.attached == nil {
			s.attached = map[[2]string]bool{}
		}
		s.attached[[2]string{source, id}] = true
	}
}

func (s *Server) attachLive(ctx context.Context, status herdr.AgentStatus) {
	if len(s.cfg.AttachLive) == 0 {
		return
	}
	targets := s.liveTargets(status)
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	if s.nextAttach == nil {
		s.nextAttach = map[[2]string]time.Time{}
	}
	for target := range s.nextAttach {
		if _, ok := targets[target]; !ok {
			delete(s.nextAttach, target)
		}
	}
	s.pruneChatsLocked()
	slots := 8 - len(s.chats) - len(s.linking)
	for target, identity := range targets {
		if slots <= 0 {
			return
		}
		skip := s.attached[target] || s.linking[target] || time.Now().Before(s.nextAttach[target])
		if skip {
			continue
		}
		slots--
		s.nextAttach[target] = time.Now().Add(10 * time.Second)
		go func() {
			s.chatMu.Lock()
			defer s.chatMu.Unlock()
			if s.attached[target] || ctx.Err() != nil {
				return
			}
			// Reacquire the local terminal after provider I/O, outside chatMu.
			s.linkCheckedLocked(ctx, target[0], target[1], func() bool {
				fresh, _, _, err := s.pollPane(identity.pane)
				return err == nil && s.liveTargets(fresh)[target] == identity
			})
		}()
	}
}
