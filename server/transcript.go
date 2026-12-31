package server

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"

	"guaita/herdr"
	"guaita/request"
)

// A confirmed read-only thread can outlive a redraw. Never use its identity
// for terminal actions, files, attachments, model selection or delivery.
type transcriptView struct {
	Session string           `json:"session"`
	Page    request.ChatPage `json:"page"`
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

// A terminal-only send from an unverified history view requires explicit
// intent for this observation. A fresh poll must still produce the same view.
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
	return s.terminalRevision(status, s.activitySnapshot(status)) == revision
}
