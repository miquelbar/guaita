package server

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"guaita/herdr"
	"guaita/request"
)

// Only the monitor talks to the daemon. A slow metadata request must never
// hold up a terminal read, an action or another browser.
type historyDiscovery struct {
	mu            sync.Mutex
	busy          bool
	next, expires time.Time
	threads       map[historyTitle]string
	verified      map[string]historyBinding
}

type historyTitle struct{ dir, name string }
type historyBinding struct {
	title historyTitle
	id    string
}

func (s *Server) discoverHistory(ctx context.Context, status herdr.AgentStatus) {
	daemon, ok := s.cfg.ChatProviders[request.Codex].(request.CodexDaemon)
	if !s.cfg.RecoverCodexHistory || !ok {
		return
	}
	for _, pane := range status.Panes {
		if pane.Backend != "herdr" || !strings.EqualFold(pane.Agent, "codex") || pane.CaptureMissing {
			continue
		}
		d := &s.discovery
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.busy || time.Now().Before(d.next) {
			return
		}
		d.busy = true
		d.next = time.Now().Add(5 * time.Second)
		go func() {
			ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			rows, err := daemon.HistoryCandidates(ctx)
			if err != nil {
				rows = nil
			}
			d.publish(rows)
			// Capture an exchange before it scrolls out of an unselected pane.
			for _, p := range status.Panes {
				if ctx.Err() != nil {
					return
				}
				if observed, ok := p.ObservedStatus(); ok && !p.CaptureMissing && p.Backend == "herdr" {
					observed.Panes = status.Panes
					s.discoveredHistory(observed)
				}
			}
		}()
		return
	}
}

func (d *historyDiscovery) publish(rows []request.LoadedThread) {
	threads := make(map[historyTitle]string)
	for _, row := range rows {
		if row.Originator != "codex-tui" || row.ParentThreadID != "" || row.Name == "" || !filepath.IsAbs(row.Cwd) {
			continue
		}
		title := historyTitle{row.Cwd, row.Name}
		if _, ok := threads[title]; ok {
			threads[title] = ""
		} else {
			threads[title] = row.ID
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.busy = false
	d.threads = threads
	d.expires = time.Now().Add(10 * time.Second)
	for key, b := range d.verified {
		if threads[b.title] != b.id {
			delete(d.verified, key)
		}
	}
}

// Strip only the activity spinner, never a partial thread or directory name.
func terminalTitle(st herdr.AgentStatus) historyTitle {
	title := st.Title
	if r, n := utf8.DecodeRuneInString(title); r >= 0x2800 && r <= 0x28ff && strings.HasPrefix(title[n:], " ") {
		title = title[n+1:]
	}
	name, ok := strings.CutSuffix(title, " | "+filepath.Base(st.WorkingDir))
	if !ok || name == "" || !filepath.IsAbs(st.WorkingDir) {
		return historyTitle{}
	}
	return historyTitle{st.WorkingDir, name}
}

// A terminal can resume a different thread while retaining its pane ID.
// Never let the old archive or its delivery route follow that switch.
func (s *Server) pinConflict(st herdr.AgentStatus, pin string) bool {
	if !s.cfg.RecoverCodexHistory || pin == "" || !st.CodexActivity || st.NativeSession.Value != "" {
		return false
	}
	title := terminalTitle(st)
	d := &s.discovery
	d.mu.Lock()
	defer d.mu.Unlock()
	id, known := d.threads[title]
	return known && id != pin && time.Now().Before(d.expires)
}

// A title is only a lookup key. The transcript must independently match
// the visible exchange. Never turn a recovered ID into a native session.
func (s *Server) discoveredHistory(st herdr.AgentStatus) *herdr.ActivitySnapshot {
	if !s.cfg.RecoverCodexHistory || !st.CodexActivity || st.NativeSession.Value != "" || st.TerminalID == "" || st.PaneID == "" || !st.HerdrOnline {
		return nil
	}
	key := herdr.ActivitySessionID(st)
	title := terminalTitle(st)
	d := &s.discovery
	d.mu.Lock()
	id := d.threads[title]
	previous := d.verified[key]
	if id == "" || !time.Now().Before(d.expires) || previous.title != title || previous.id != id {
		delete(d.verified, key)
		previous = historyBinding{}
	}
	current := id != "" && time.Now().Before(d.expires)
	d.mu.Unlock()
	if !current || s.cfg.HistoryLinks[key] == id {
		return nil
	}
	active := false
	for _, p := range st.Panes {
		if p.PaneID == st.PaneID {
			active = p.Backend == "herdr" && p.TerminalID == st.TerminalID && !p.CaptureMissing
		}
	}
	if !active {
		return nil
	}
	snapshot := s.historyReader.VerifyThread(st, id)
	if snapshot == nil && previous.id == id {
		// A transient redraw may hide the exchange. A conflicting visible turn
		// immediately removes the old association.
		messages := s.historyReader.ReadThread(id)
		agrees, observed := herdr.CodexActivityAgrees(messages, st.Output)
		if len(messages) > 0 && (!observed || agrees) {
			snapshot = &herdr.ActivitySnapshot{Recovered: true, Messages: &messages}
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.threads[title] != id || !time.Now().Before(d.expires) {
		return nil
	}
	if snapshot == nil {
		delete(d.verified, key)
		return nil
	}
	if d.verified == nil || len(d.verified) >= 128 {
		d.verified = make(map[string]historyBinding)
	}
	d.verified[key] = historyBinding{title, id}
	snapshot.Session = request.ID("history", id)
	return snapshot
}

// A history ID is an additional constraint on terminal input, never a grant.
// Recheck the target after a pane switch and before reserving the attempt.
func (s *Server) matchesDisplayedHistory(st herdr.AgentStatus, expected string) bool {
	key := herdr.ActivitySessionID(st)
	if pin := s.cfg.HistoryLinks[key]; pin != "" && !s.pinConflict(st, pin) {
		return request.ID("history", pin) == expected && s.historyReader.RecoverHistory(st, s.cfg.HistoryLinks) != nil
	}
	view := s.discoveredHistory(st)
	return view != nil && view.Session == expected
}
