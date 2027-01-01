package server

import (
	"context"
	"testing"
	"time"

	"guaita/herdr"
	"guaita/request"
)

func TestLiveAttach(t *testing.T) {
	for _, source := range []string{request.Codex, request.OpenCode} {
		t.Run(source, func(t *testing.T) {
			c := &testConversation{done: make(chan struct{}), changes: make(chan struct{}, 1), page: request.ChatPage{Revision: "first"}}
			defer c.Close()
			s := New(Config{ChatProviders: map[string]request.ChatProvider{source: testProvider{c}}})
			ref := herdr.NativeSession{Agent: source, Kind: "id", Value: "first"}
			pane := herdr.PaneSummary{PaneID: "one", TerminalID: "process", Agent: source, Backend: "tmux", TmuxSession: ref}
			st := herdr.AgentStatus{Panes: []herdr.PaneSummary{pane}}
			if len(s.liveTargets(st)) != 0 {
				t.Fatal("enabled by default")
			}
			s.cfg.AttachLive = map[string]bool{source: true}
			second := pane
			second.PaneID = "two"
			if len(s.liveTargets(herdr.AgentStatus{Panes: []herdr.PaneSummary{pane, second}})) != 0 {
				t.Fatal("ambiguous")
			}
			for _, edit := range []func(*herdr.PaneSummary){
				func(p *herdr.PaneSummary) { p.TerminalID = "" },
				func(p *herdr.PaneSummary) { p.Agent = "other" },
				func(p *herdr.PaneSummary) { p.TmuxSession.Kind = "path" },
				func(p *herdr.PaneSummary) { p.CaptureMissing = true },
				func(p *herdr.PaneSummary) { p.Backend = "core" },
			} {
				other := pane
				edit(&other)
				if len(s.liveTargets(herdr.AgentStatus{Panes: []herdr.PaneSummary{other}})) != 0 {
					t.Fatal(other)
				}
			}
			s.statusProvider = func() (herdr.AgentStatus, error) { return st, nil }
			s.attachLive(t.Context(), st)
			var key string
			for until := time.Now().Add(time.Second); key == "" && time.Now().Before(until); {
				time.Sleep(time.Millisecond)
				s.chatMu.Lock()
				for k := range s.chats {
					key = k
				}
				s.chatMu.Unlock()
			}
			if key == "" || changeFixtureLink(s, "", "", key) != 204 {
				t.Fatal("link or unlink failed")
			}
			s.attachLive(t.Context(), st)
			s.chatMu.Lock()
			defer s.chatMu.Unlock()
			if !s.attached[[2]string{source, "first"}] || len(s.chats) != 0 {
				t.Fatal("grant recreated")
			}
		})
	}
}

func TestLiveAttachRechecksProcess(t *testing.T) {
	c := &testConversation{done: make(chan struct{}), changes: make(chan struct{}, 1)}
	s := New(Config{AttachLive: map[string]bool{request.Codex: true}, ChatProviders: map[string]request.ChatProvider{request.Codex: testProvider{c}}})
	st := herdr.AgentStatus{PaneID: "one", NativeSession: herdr.NativeSession{Agent: "codex", Kind: "id", Value: "first"}, Panes: []herdr.PaneSummary{{PaneID: "one", TerminalID: "old", Agent: "codex", Backend: "herdr"}}}
	s.statusProvider = func() (herdr.AgentStatus, error) {
		fresh := st
		fresh.Panes = append([]herdr.PaneSummary(nil), st.Panes...)
		fresh.Panes[0].TerminalID = "new"
		return fresh, nil
	}
	s.attachLive(t.Context(), st)
	select {
	case <-c.done:
	case <-time.After(time.Second):
		t.Fatal("stale connection was not closed")
	}
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	if len(s.chats) != 0 {
		t.Fatal("published changed identity")
	}
}

type hiddenProvider struct{ testProvider }

func (hiddenProvider) List(context.Context) ([]request.ThreadInfo, error) { return nil, nil }

func TestAutomaticLinkRequiresCatalog(t *testing.T) {
	c := &testConversation{done: make(chan struct{})}
	defer c.Close()
	s := New(Config{ChatProviders: map[string]request.ChatProvider{request.Codex: hiddenProvider{testProvider{c}}}})
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	_, code, _ := s.linkCheckedLocked(t.Context(), request.Codex, "first", func() bool { return true })
	if code != 409 || len(s.chats)+len(s.linking) != 0 {
		t.Fatal("hidden session linked")
	}
}
