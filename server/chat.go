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
	"guaita/managed"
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
		if c.healthy != (err == nil) || (err == nil && page.Revision != c.current.Revision) {
			if err == nil {
				c.previous, c.current = c.current, page
			}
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
	Pane        string `json:"pane,omitempty"`
	Permission  bool   `json:"permission,omitempty"`
	HistoryPane string `json:"history_pane,omitempty"`
	State       string `json:"state"`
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

// A launcher may own the PTY inside a workspace pane. Match both
// identities and the advertised client, including on every write.
type workspaceThread interface {
	WorkspacePane() (pane, terminal, agent string)
}

func workspaceOwner(thread request.Conversation) (string, string, string) {
	if w, ok := thread.(workspaceThread); ok {
		return w.WorkspacePane()
	}
	return "", "", ""
}

func workspaceMatch(status herdr.AgentStatus, id, terminal, agent string) (herdr.PaneSummary, bool) {
	if id == "" || terminal == "" || agent == "" {
		return herdr.PaneSummary{}, false
	}
	for _, pane := range status.Panes {
		if pane.PaneID == id && pane.Backend == "herdr" && pane.TerminalID == terminal && strings.EqualFold(pane.Agent, agent) {
			return pane, true
		}
	}
	return herdr.PaneSummary{}, false
}

// A successful shell command only acknowledges launch. Wait for the
// provider's first page and the same terminal in the workspace inventory.
func (s *Server) waitForWorkspace(ctx context.Context, id string) bool {
	timeout := time.NewTimer(4 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-timeout.C:
			return false
		case <-tick.C:
		}
		chats, _ := s.sessionChats(s.dashboardStatus(id))
		for _, chat := range chats {
			if chat.Source == managed.Source && chat.Pane == id && chat.State != "offline" {
				return true
			}
		}
	}
}

func (s *Server) workspaceWritable(ctx context.Context, thread request.Conversation) bool {
	id, terminal, agent := workspaceOwner(thread)
	if id == "" {
		return true
	}
	status, err := s.readTarget(ctx, id)
	pane, matched := workspaceMatch(status, id, terminal, agent)
	return err == nil && matched && status.PaneID == id && status.TerminalID == terminal && !pane.CaptureMissing && !pane.Waiting && !status.Waiting && !status.NativeRequest && !s.isNativeRequest(status.NativeSession)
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
	refs := nativeRefs(status)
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
		permission := false
		for _, r := range snapshot.Requests {
			if r.Source == c.source && r.Session == info.ID && r.State == "pending" {
				state = "waiting"
				permission = permission || r.Permission
			}
		}
		pane := matchingPane(c.source, info.ID, refs)
		if id, terminal, agent := workspaceOwner(c.thread); id != "" {
			bound, ok := workspaceMatch(status, id, terminal, agent)
			if !ok {
				continue
			}
			pane = id
			if bound.Waiting {
				state = "waiting"
			}
		}
		item := sessionChat{Permission: permission, chatOption: chatOption{key, c.source, info}, Pane: pane, State: state}
		if pane == "" && c.source == request.Codex && len(s.cfg.HistoryLinks) > 0 {
			for _, p := range status.Panes {
				if !strings.EqualFold(p.Agent, "codex") || p.TerminalID == "" || refs[p.PaneID].Value != "" {
					continue
				}
				k := herdr.ActivitySessionID(herdr.AgentStatus{PaneID: p.PaneID, TerminalID: p.TerminalID})
				if s.cfg.HistoryLinks[k] != info.ID {
					continue
				}
				if history := s.archives.resolve(k, nil); history != nil && history.Metadata().ID == request.ID("history", info.ID) {
					if item.HistoryPane != "" {
						item.HistoryPane = ""
						break
					}
					item.HistoryPane = p.PaneID
				}
			}
		}
		chats = append(chats, item)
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
func (s *Server) pruneChatsLocked() {
	for k, c := range s.chats {
		select {
		case <-c.thread.Done():
			delete(s.chats, k)
		default:
		}
	}
}
func (s *Server) changeChat(w http.ResponseWriter, r *http.Request) {
	source, id, key := r.PostForm.Get("source"), r.PostForm.Get("id"), r.PostForm.Get("key")
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	s.pruneChatsLocked()
	if key != "" {
		if c := s.chats[key]; c != nil {
			if p, ok := s.cfg.ChatProviders[c.source].(sharedProvider); ok {
				if p.Unshare(r.Context(), c.thread.Metadata().ID) != nil {
					http.Error(w, "Could not revoke sharing", 503)
					return
				}
			}
			s.excludeAuto(c.source, c.thread.Metadata().ID)
			delete(s.chats, key)
			s.chatMu.Unlock()
			c.thread.Close()
			s.chatMu.Lock()
		}
		w.WriteHeader(204)
		return
	}
	key, code, reason := s.linkLocked(r.Context(), source, id)
	if code != 200 {
		http.Error(w, reason, code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"key": key})
}

// Called with chatMu held. Release it during provider I/O.
func (s *Server) linkLocked(parent context.Context, source, id string) (string, int, string) {
	return s.linkCheckedLocked(parent, source, id, nil)
}
func (s *Server) linkCheckedLocked(parent context.Context, source, id string, check func() bool) (string, int, string) {
	provider := s.cfg.ChatProviders[source]
	target := [2]string{source, id}
	if provider == nil || id == "" || s.linking[target] || len(s.chats)+len(s.linking) >= 8 {
		return "", 409, "Unavailable"
	}
	for _, c := range s.chats {
		if c.source == source && c.thread.Metadata().ID == id {
			return "", 409, "Already linked"
		}
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	if s.linking == nil {
		s.linking = make(map[[2]string]bool)
	}
	s.linking[target] = true
	s.chatMu.Unlock()
	// Automatic links must be visible in the same catalog used by the host.
	if check != nil {
		items, err := provider.List(ctx)
		matches := 0
		for _, item := range items {
			if item.ID == id {
				matches++
			}
		}
		if err != nil || matches != 1 || ctx.Err() != nil {
			s.chatMu.Lock()
			delete(s.linking, target)
			return "", 409, "Session unavailable"
		}
	}
	thread, err := provider.Link(ctx, id, s.requests)
	valid := err == nil && thread.Metadata().ID == id && (check == nil || check()) && ctx.Err() == nil
	s.chatMu.Lock()
	delete(s.linking, target)
	if err != nil {
		return "", 502, "Cannot connect. Start a first turn in the client, then refresh."
	}
	if !valid {
		thread.Close()
		return "", 409, "Session changed"
	}
	key := generateRandomHex(16)
	c := &linkedChat{key: key, thread: thread, source: source, changed: make(chan struct{})}
	if s.chats == nil {
		s.chats = make(map[string]*linkedChat)
	}
	s.chats[key] = c
	s.excludeAuto(source, id)
	stop := s.requests.TrackQuestions(source, id)
	go func() { defer stop(); c.observe() }()
	return key, 200, ""
}

// Only providers with explicit process-scoped grants participate in discovery.
type sharedProvider interface {
	Shared(context.Context) ([]string, error)
	Unshare(context.Context, string) error
}

func (s *Server) FollowShared(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		for source, p := range s.cfg.ChatProviders {
			if shared, ok := p.(sharedProvider); ok {
				s.followShared(ctx, source, shared)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (s *Server) followShared(ctx context.Context, source string, p sharedProvider) {
	ids, err := p.Shared(ctx)
	if err != nil {
		return
	}
	for _, id := range ids {
		s.chatMu.Lock()
		existed := false
		for key, c := range s.chats {
			select {
			case <-c.thread.Done():
				delete(s.chats, key)
				continue
			default:
			}
			if c.source == source && c.thread.Metadata().ID == id {
				existed = true
				break
			}
		}
		if !existed {
			// Serialize the final grant check with explicit unlink.
			if current, err := p.Shared(ctx); err == nil && slices.Contains(current, id) {
				s.linkLocked(ctx, source, id)
			}
		}
		s.chatMu.Unlock()
	}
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
		var body struct{ Revision, Nonce, Text, Model string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body) != nil {
			http.Error(w, "Bad request", 400)
			return
		}
		if body.Model != "" && !slices.Contains(c.thread.Metadata().Models, body.Model) {
			http.Error(w, "Model unavailable", 400)
			return
		}
		if id, _, _ := workspaceOwner(c.thread); id != "" {
			release, err := s.reservePane(id)
			if err != nil {
				http.Error(w, "Session busy", 409)
				return
			}
			defer release()
		}
		if !s.workspaceWritable(r.Context(), c.thread) || s.requests.HasSession(c.source, c.thread.Metadata().ID) || r.Context().Err() != nil {
			http.Error(w, "Session changed or question pending", 409)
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
		if !ok && page.Revision != "" {
			http.Error(w, "Reconnecting", 503)
			return
		}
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
