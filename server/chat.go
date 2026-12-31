package server

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"guaita/herdr"
	"guaita/request"
)

//go:embed chat.html
var chatHTML string

type linkedChat struct {
	source, key       string
	thread            request.Conversation
	mu                sync.Mutex
	current, previous request.ChatPage
	changed           chan struct{}
	healthy           bool
}

// Provider events trigger bounded rehydration. A periodic read covers a
// missed event or a client without push support. Slow clients share the result.
func (c *linkedChat) observe() {
	defer c.thread.Close()
	interval := 15 * time.Second
	if c.thread.Events() == nil {
		interval = 3 * time.Second
	}
	timer := time.NewTicker(interval)
	defer timer.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		page, err := c.thread.Page(ctx, "")
		cancel()
		c.mu.Lock()
		if c.healthy != (err == nil) || page.Revision != c.current.Revision {
			c.previous, c.current = c.current, page
			c.healthy = err == nil
			close(c.changed)
			c.changed = make(chan struct{})
		}
		c.mu.Unlock()
		select {
		case <-c.thread.Done():
			return
		case <-timer.C:
		case <-c.thread.Events():
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func (s *Server) chatAccess(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if len(s.cfg.ChatProviders) == 0 {
		http.NotFound(w, r)
		return false
	}
	if r.Method == "POST" && !s.requirePostAndSameOrigin(w, r) {
		return false
	}
	return s.checkRemoteAuth(w, r)
}
func (s *Server) chatPage(w http.ResponseWriter, r *http.Request) {
	if !s.chatAccess(w, r) {
		return
	}
	// Preserve fragments from bookmarked links while using the single workspace.
	http.Redirect(w, r, "/?sessions=1", http.StatusFound)
}

type chatOption struct {
	Key    string             `json:"key,omitempty"`
	Source string             `json:"source"`
	Info   request.ThreadInfo `json:"info"`
}

type sessionChat struct {
	chatOption
	Pane  string `json:"pane,omitempty"`
	State string `json:"state"`
}

// Only publish the temporary handle and metadata of already shared chats.
// Paths, display names and abbreviated IDs cannot establish pane identity.
func matchingPane(source, id string, refs map[string]herdr.NativeSession) string {
	match := ""
	for pane, ref := range refs {
		if id == "" || ref.Kind != "id" || ref.Value != id || !strings.EqualFold(source, ref.Agent) {
			continue
		}
		if match != "" {
			return ""
		}
		match = pane
	}
	return match
}

func (s *Server) sessionChats(status herdr.AgentStatus) ([]sessionChat, int) {
	if s.requests == nil {
		return nil, 0
	}
	snapshot, _ := s.requests.Watch()
	pending := 0
	for _, r := range snapshot.Requests {
		if r.State == "pending" {
			pending++
		}
	}
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	if len(s.chats) == 0 {
		return nil, pending
	}
	refs := make(map[string]herdr.NativeSession)
	for _, pane := range status.Panes {
		if obs, ok := pane.ObservedStatus(); ok {
			refs[pane.PaneID] = obs.NativeSession
		}
		if pane.PaneID == status.PaneID && status.NativeSession.Value != "" {
			refs[pane.PaneID] = status.NativeSession
		}
	}
	var chats []sessionChat
	for key, c := range s.chats {
		select {
		case <-c.thread.Done():
			continue
		default:
		}
		info := c.thread.Metadata()
		state := "idle"
		c.mu.Lock()
		if !c.healthy {
			state = "offline"
		} else if c.current.Turn != "" {
			state = "working"
		}
		c.mu.Unlock()
		for _, r := range snapshot.Requests {
			if r.Source == c.source && r.Session == info.ID && r.State == "pending" {
				state = "waiting"
				break
			}
		}
		chats = append(chats, sessionChat{chatOption{key, c.source, info}, matchingPane(c.source, info.ID, refs), state})
	}
	sort.Slice(chats, func(i, j int) bool { return chats[i].Key < chats[j].Key })
	return chats, pending
}

func (s *Server) chatsAPI(w http.ResponseWriter, r *http.Request) {
	if !s.chatAccess(w, r) {
		return
	}
	admin := s.isLocalAdmin(r)
	if r.Method == "POST" {
		if !admin {
			http.Error(w, "Local admin required", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil {
			http.Error(w, "Invalid selection", 400)
			return
		}
		s.changeChat(w, r)
		return
	}
	var available, linked []chatOption
	var offline []string
	if admin && r.URL.Query().Get("discover") == "1" {
		for source, p := range s.cfg.ChatProviders {
			ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
			items, err := p.List(ctx)
			cancel()
			if err != nil {
				offline = append(offline, source)
				continue
			}
			for _, info := range items {
				available = append(available, chatOption{Source: source, Info: info})
			}
		}
	}
	s.chatMu.Lock()
	for key, c := range s.chats {
		select {
		case <-c.thread.Done():
			delete(s.chats, key)
			continue
		default:
		}
		linked = append(linked, chatOption{key, c.source, c.thread.Metadata()})
	}
	s.chatMu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"admin": admin, "available": available, "linked": linked, "offline": offline})
}
func (s *Server) changeChat(w http.ResponseWriter, r *http.Request) {
	source, id, key := r.PostForm.Get("source"), r.PostForm.Get("id"), r.PostForm.Get("key")
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	for k, c := range s.chats {
		select {
		case <-c.thread.Done():
			delete(s.chats, k)
		default:
		}
	}
	if key != "" {
		if c := s.chats[key]; c != nil {
			delete(s.chats, key)
			s.chatMu.Unlock()
			c.thread.Close()
			s.chatMu.Lock()
		}
		w.WriteHeader(204)
		return
	}
	provider := s.cfg.ChatProviders[source]
	target := [2]string{source, id}
	if provider == nil || id == "" || s.linking[target] || len(s.chats)+len(s.linking) >= 8 {
		http.Error(w, "Unavailable", 409)
		return
	}
	for _, c := range s.chats {
		if c.source == source && c.thread.Metadata().ID == id {
			http.Error(w, "Already linked", 409)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if s.linking == nil {
		s.linking = make(map[[2]string]bool)
	}
	s.linking[target] = true
	s.chatMu.Unlock()
	thread, err := provider.Link(ctx, id, s.requests)
	s.chatMu.Lock()
	delete(s.linking, target)
	if err != nil {
		http.Error(w, "Cannot connect. Start a first turn in the client, then refresh.", 502)
		return
	}
	if thread.Metadata().ID != id {
		thread.Close()
		http.Error(w, "Session changed", 409)
		return
	}
	key = generateRandomHex(16)
	c := &linkedChat{key: key, thread: thread, source: source, changed: make(chan struct{})}
	if s.chats == nil {
		s.chats = make(map[string]*linkedChat)
	}
	s.chats[key] = c
	stop := s.requests.TrackQuestions(source, id)
	go func() { defer stop(); c.observe() }()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"key": key})
}

func (s *Server) chatAPI(w http.ResponseWriter, r *http.Request) {
	if !s.chatAccess(w, r) {
		return
	}
	s.chatMu.Lock()
	c := s.chats[r.PathValue("key")]
	s.chatMu.Unlock()
	if c == nil {
		http.NotFound(w, r)
		return
	}
	select {
	case <-c.thread.Done():
		http.Error(w, "Disconnected", 410)
		return
	default:
	}
	w.Header().Set("Content-Type", "application/json")
	if r.Method == "POST" {
		if s.requests.HasSession(c.source, c.thread.Metadata().ID) {
			http.Error(w, "Question pending", 409)
			return
		}
		var body struct{ Revision, Nonce, Text, Model string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body) != nil {
			http.Error(w, "Bad request", 400)
			return
		}
		if body.Model != "" && !slices.Contains(c.thread.Metadata().Models, body.Model) {
			http.Error(w, "Model unavailable", 400)
			return
		}
		receipt, err := c.thread.Send(r.Context(), body.Revision, body.Nonce, body.Text, body.Model)
		if errors.Is(err, request.ErrUnknownDelivery) {
			http.Error(w, "Delivery unconfirmed", 502)
			return
		}
		if err != nil {
			http.Error(w, "Refresh before sending", 409)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"receipt": receipt})
		return
	}
	q := r.URL.Query()
	if cursor := q.Get("cursor"); cursor != "" {
		if len(cursor) > 4096 {
			http.Error(w, "Bad cursor", 400)
			return
		}
		p, err := c.thread.Page(r.Context(), cursor)
		if err != nil {
			http.Error(w, "History unavailable", 502)
			return
		}
		_ = json.NewEncoder(w).Encode(p)
		return
	}
	after := q.Get("after")
	timeout := time.NewTimer(12 * time.Second)
	defer timeout.Stop()
	for {
		questions, forms, notify := s.requests.ChatQuestions(c.source, c.thread.Metadata().ID)
		var ids []string
		for _, form := range forms {
			if form.State == "pending" {
				ids = append(ids, form.ID)
			}
		}
		questionBytes, _ := json.Marshal([]any{questions, forms})
		c.mu.Lock()
		page, prev, changed, ok := c.current, c.previous, c.changed, c.healthy
		c.mu.Unlock()
		version := request.ID(page.Revision, strings.Join(ids, ","), string(questionBytes))
		if ok && after != version {
			if !s.checkRemoteAuth(w, r) {
				return
			}
			select {
			case <-c.thread.Done():
				http.Error(w, "Disconnected", 410)
				return
			default:
			}
			skip := 0
			if q.Get("base") == page.Revision {
				skip = len(page.Rows)
			} else if q.Get("base") == prev.Revision {
				for skip < len(prev.Rows) && skip < len(page.Rows) && page.Rows[skip] == prev.Rows[skip] {
					skip++
				}
			}
			page.Rows = page.Rows[skip:]
			_ = json.NewEncoder(w).Encode(map[string]any{"page": page, "keep": skip, "version": version, "requests": ids, "forms": forms, "questions": questions})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-c.thread.Done():
			http.Error(w, "Disconnected", 410)
			return
		case <-changed:
		case <-notify:
		case <-timeout.C:
			if !ok {
				http.Error(w, "Source unavailable", 503)
			} else {
				w.WriteHeader(204)
			}
			return
		}
	}
}
