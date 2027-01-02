package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"

	"guaita/herdr"
	"guaita/request"
)

// A confirmed read-only thread can outlive a redraw. Never use its identity
// for terminal actions, files, attachments, model selection or delivery.
type transcriptView struct {
	Delivery *deliveryRoute   `json:"delivery,omitempty"`
	Session  string           `json:"session"`
	Page     request.ChatPage `json:"page"`
}

// Registrations are bounded by the private profile, never by browser input.
type transcriptRegistry struct {
	mu      sync.Mutex
	threads map[string]request.Transcript
}

func (r *transcriptRegistry) resolve(key string, confirmed request.Transcript) request.Transcript {
	r.mu.Lock()
	defer r.mu.Unlock()
	if confirmed != nil {
		if r.threads == nil {
			r.threads = make(map[string]request.Transcript)
		}
		r.threads[key] = confirmed
	}
	return r.threads[key]
}

func (r *transcriptRegistry) forget(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.threads, key)
}

type localTranscript struct {
	reader *herdr.HistoryReader
	id     string
}

func (t localTranscript) Metadata() request.ThreadInfo {
	return request.ThreadInfo{ID: request.ID("history", t.id)}
}

func (t localTranscript) Page(ctx context.Context, cursor string) (request.ChatPage, error) {
	if cursor != "" || ctx.Err() != nil {
		return request.ChatPage{}, errors.New("invalid history request")
	}
	messages := t.reader.ReadThread(t.id)
	if len(messages) == 0 {
		return request.ChatPage{}, errors.New("history unavailable")
	}
	rows := make([]request.ChatRow, 0, len(messages))
	for _, m := range messages {
		rows = append(rows, request.ChatRow{ID: m.ID, Role: m.Role, Text: m.Text, Timestamp: m.Timestamp})
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return request.ChatPage{}, err
	}
	return request.ChatPage{Rows: rows, Revision: request.ID(string(data))}, nil
}

func (s *Server) archiveView(status herdr.AgentStatus, activity *herdr.ActivitySnapshot) *transcriptView {
	if len(s.cfg.HistoryLinks) == 0 || status.TerminalID == "" || status.PaneID == "" {
		return nil
	}
	ref := status.NativeSession
	status.NativeSession = herdr.NativeSession{}
	key := herdr.ActivitySessionID(status)
	id := s.cfg.HistoryLinks[key]
	if id == "" {
		return nil
	}
	if !status.CodexActivity || ref.Value != "" {
		// If a different client takes over, dropping its native reference
		// later must not resurrect the previous association.
		if !status.CodexActivity || ref.Kind != "id" || ref.Value != id || !strings.EqualFold(ref.Agent, "codex") {
			s.archives.forget(key)
		}
		return nil
	}
	if s.pinConflict(status, id) || (activity != nil && activity.Recovered && activity.Session != key) {
		s.archives.forget(key)
		return nil
	}
	if activity != nil && activity.Recovered {
		thread := s.archives.resolve(key, localTranscript{&s.historyReader, id})
		activity.Session = thread.Metadata().ID
		return nil
	}
	// Live questions belong to the terminal, never to the independent reader.
	if status.Waiting {
		return nil
	}
	thread := s.archives.resolve(key, nil)
	if thread == nil {
		return nil
	}
	page, err := thread.Page(context.Background(), "")
	if err != nil {
		return nil
	}
	return &transcriptView{Session: thread.Metadata().ID, Page: page}
}

// A redraw can change the reader without changing the linked conversation.
// Keep requests and delivery scoped to the exact thread shown in Chat.
func (s *Server) historyDelivery(status *herdr.AgentStatus, activity *herdr.ActivitySnapshot, archive *transcriptView) *deliveryRoute {
	if status.NativeRequest || s.requests == nil || (archive == nil && (activity == nil || !activity.Recovered)) {
		return nil
	}
	id := s.cfg.HistoryLinks[herdr.ActivitySessionID(*status)]
	if id == "" {
		return nil
	}
	session := request.ID("history", id)
	if archive != nil && archive.Session != session || archive == nil && activity.Session != session {
		return nil
	}
	if s.requests.HasSession(request.Codex, id) {
		// Project the inbox on this view only. Never assign a native identity
		// to the terminal or make a history link authorize terminal actions.
		items := s.inboxBySession()(herdr.NativeSession{Agent: "codex", Kind: "id", Value: id})
		if len(items) > 0 {
			status.Waiting = true
			status.PromptID = ""
			setNativeRequest(status, items)
		}
		return nil
	}
	if status.Waiting {
		return nil
	}
	route := s.linkedDelivery(request.Codex, id)
	if archive != nil {
		archive.Delivery = route
		return nil
	}
	return route
}

// Only the terminal view may target an unverified screen. A fresh poll
// must still produce the same observation before sending.
func (s *Server) terminalRevision(status herdr.AgentStatus, activity *herdr.ActivitySnapshot) string {
	key := herdr.ActivitySessionID(status)
	if !status.CodexActivity || key == "" || status.Waiting || (activity != nil && activity.Messages != nil) {
		return ""
	}
	if status.NativeSession.Value == "" && s.cfg.HistoryLinks[key] == "" {
		return ""
	}
	var completed uint64
	for _, pane := range status.Panes {
		if pane.PaneID == status.PaneID {
			completed = pane.CompletionSeq
			break
		}
	}
	return request.ID("terminal", key, status.Title, status.Output, strconv.FormatUint(status.StateSeq, 10), strconv.FormatUint(completed, 10))
}

func (s *Server) acceptsTerminalRevision(status herdr.AgentStatus, revision string) bool {
	if !status.CodexActivity || (status.NativeSession.Value == "" && s.cfg.HistoryLinks[herdr.ActivitySessionID(status)] == "") {
		return revision == ""
	}
	if status.NativeSession.Value == "" && s.requests != nil && s.requests.HasSession(request.Codex, s.cfg.HistoryLinks[herdr.ActivitySessionID(status)]) {
		return false
	}
	return s.terminalRevision(status, s.activitySnapshot(status)) == revision
}

// Delivery requires a separate, live write grant for this exact provider and
// thread. The history link alone is never a delivery capability.
type deliveryRoute struct {
	Key      string `json:"key"`
	Revision string `json:"revision"`
}

func (s *Server) linkedDelivery(source, id string) *deliveryRoute {
	if source == "" || id == "" || s.requests == nil || s.requests.HasSession(source, id) {
		return nil
	}
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	var route *deliveryRoute
	for key, c := range s.chats {
		if c.source != source {
			continue
		}
		select {
		case <-c.thread.Done():
			continue
		default:
		}
		info := c.thread.Metadata()
		if info.ID != id {
			continue
		}
		c.mu.Lock()
		ok := c.healthy && c.current.Revision != "" && slices.Contains(info.Features, "send") && (c.current.Turn == "" || slices.Contains(info.Features, "steer"))
		revision := c.current.Revision
		c.mu.Unlock()
		if !ok || route != nil {
			return nil
		}
		route = &deliveryRoute{Key: key, Revision: revision}
	}
	return route
}

// A relink can happen before the phone reconnects. Catch a corroborated
// exchange while it is still visible, even for an unselected pane. Never use
// a grant or the profile alone as evidence of what the terminal displays.
func (s *Server) verifyLinkedPanes(status herdr.AgentStatus, prior map[string]string) map[string]string {
	if len(s.cfg.HistoryLinks) == 0 {
		return nil
	}
	s.chatMu.Lock()
	linked := make(map[string]string)
	for key, c := range s.chats {
		if c.source != request.Codex {
			continue
		}
		select {
		case <-c.thread.Done():
			continue
		default:
		}
		linked[c.thread.Metadata().ID] = key
	}
	s.chatMu.Unlock()
	next := make(map[string]string)
	for _, p := range status.Panes {
		a, ok := p.ObservedStatus()
		if !ok && p.PaneID == status.PaneID {
			a = status
			ok = true
		}
		if !ok || a.TerminalID == "" {
			continue
		}
		ref := a.NativeSession
		a.NativeSession = herdr.NativeSession{}
		key := herdr.ActivitySessionID(a)
		id := s.cfg.HistoryLinks[key]
		if id == "" {
			continue
		}
		if !a.CodexActivity || ref.Value != "" {
			a.NativeSession = ref
			s.archiveView(a, nil)
			continue
		}
		grant := linked[id]
		if grant == "" || p.CaptureMissing || a.Waiting || s.archives.resolve(key, nil) != nil {
			continue
		}
		stamp := request.ID(grant, a.Output)
		next[key] = stamp
		if prior[key] == stamp {
			continue
		}
		if history := s.historyReader.RecoverHistory(a, s.cfg.HistoryLinks); history != nil {
			s.archiveView(a, history)
		}
	}
	return next
}
