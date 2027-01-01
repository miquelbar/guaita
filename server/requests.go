package server

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"guaita/herdr"
	"guaita/notify"
	"guaita/request"
)

//go:embed requests.html
var requestsPage string

//go:embed response.js
var responseJS string

//go:embed response.css
var responseCSS string

func renderQuestionPage(page, nonce string) string {
	styles := strings.ReplaceAll(themeCSS+composerCSS+workspaceCSS, "%%", "%")
	return strings.NewReplacer(
		"__NONCE__", nonce,
		"/* workspace.css */", styles,
		"/* response.js */", responseJS,
		"/* response.css */", responseCSS,
		"<!-- back -->", backIcon,
		"<!-- model-icon -->", modelIcon,
		"<!-- inbox-icon -->", inboxIcon,
		"<!-- send-icon -->", sendIcon,
	).Replace(page)
}

func (s *Server) RequestStore() *request.Store {
	return s.requests
}

func requestSource(session herdr.NativeSession) string {
	switch strings.ToLower(session.Agent) {
	case "codex":
		return request.Codex
	case "opencode":
		return request.OpenCode
	}
	return ""
}

func (s *Server) isNativeRequest(session herdr.NativeSession) bool {
	source := requestSource(session)
	return s.requests != nil && session.Value != "" && source != "" && s.requests.HasSession(source, session.Value)
}

// Use one inbox revision for the whole inventory, including background panes.
func (s *Server) inboxBySession() func(herdr.NativeSession) []request.Request {
	type key struct{ source, id string }
	entries := make(map[key][]request.Request)
	if s.requests != nil {
		snapshot, _ := s.requests.Watch()
		for _, item := range snapshot.Requests {
			if item.Session == "" || item.Source == "" || item.State == "unconfirmed" {
				continue
			}
			k := key{item.Source, item.Session}
			entries[k] = append(entries[k], item)
		}
	}
	return func(ref herdr.NativeSession) []request.Request {
		return entries[key{requestSource(ref), ref.Value}]
	}
}

const sendIcon = `<svg class="control-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 19V5m-7 7 7-7 7 7"/></svg>`
const backIcon = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 12H4m7-7-7 7 7 7"/></svg>`
const inboxIcon = `<svg class="control-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 13 6 5h12l3 8v6H3zM3 13h5l2 3h4l2-3h5"/></svg>`

//go:embed chat.js
var chatJS string

//go:embed chat_controls.html
var chatControls string

func (s *Server) withRequestLink(page string) string {
	if s.requests == nil {
		return page
	}
	inbox := `<a id="inbox" class="sidebar-action" href="/requests">` + inboxIcon + `<span>Requests</span><span id="pendingCount" hidden></span><svg class="control-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 6 6 6-6 6"/></svg></a>`
	if len(s.cfg.ChatProviders) == 0 {
		return strings.ReplaceAll(page, "<!-- session-inbox -->", inbox)
	}
	return strings.NewReplacer(
		"<!-- request-inbox-link -->", `<button class="session-icon-button" id="filter" type="button" aria-pressed="false" hidden aria-label="Questions">
<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M9 9a3 3 0 1 1 4.5 2.6C12 12.5 12 13 12 14m0 3h.01"/></svg>
</button>
`,
		"<!-- session-inbox -->", inbox,
		"<!-- session-sharing -->", chatControls,
		"<!-- session-chat -->", renderQuestionPage(chatHTML, ""),
		"/* session-chat.js */", strings.ReplaceAll(chatJS, "/* response.js */", responseJS),
	).Replace(page)
}

func (s *Server) requestAccess(w http.ResponseWriter, r *http.Request) bool {
	if !s.checkRemoteAuth(w, r) {
		return false
	}
	if s.requests == nil {
		http.NotFound(w, r)
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	return true
}

func (s *Server) handleRequestsPage(w http.ResponseWriter, r *http.Request) {
	if !s.requestAccess(w, r) {
		return
	}
	nonce := generateRandomHex(16)
	setCSPWithNonce(w, nonce)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, renderQuestionPage(requestsPage, nonce))
}

func (s *Server) handleRequests(w http.ResponseWriter, r *http.Request) {
	if !s.requestAccess(w, r) {
		return
	}
	snapshot, changed := s.requests.Watch()
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	if snapshot.Version == after {
		timer := time.NewTimer(15 * time.Second)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
			return
		case <-timer.C:
		case <-changed:
		}
		if !s.requestAccess(w, r) {
			return
		}
		snapshot, _ = s.requests.Watch()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (s *Server) handleRequestReply(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) || !s.requestAccess(w, r) {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512<<10))
	var answers request.Answers
	if err != nil || json.Unmarshal(body, &answers) != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			http.Error(w, "Combined answers exceed 512 KiB", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Invalid response", http.StatusBadRequest)
		return
	}
	err = s.requests.Submit(r.Context(), r.PathValue("id"), answers)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusAccepted)
	case errors.Is(err, request.ErrInvalid):
		http.Error(w, "Answer each question using an available choice or write-in", http.StatusBadRequest)
	case errors.Is(err, request.ErrUnavailable):
		http.Error(w, "Request is already handled or unavailable", http.StatusConflict)
	default:
		http.Error(w, "The agent did not confirm delivery", http.StatusBadGateway)
	}
}

func (s *Server) updateRequestNotifications(snapshot request.Snapshot) {
	if s.cfg.Dispatcher == nil {
		return
	}
	s.notificationMu.Lock()
	defer s.notificationMu.Unlock()
	s.requestEvents = s.requestEvents[:0]
	for _, r := range snapshot.Requests {
		if r.State == "unconfirmed" {
			continue
		}
		s.requestEvents = append(s.requestEvents, notify.NotificationEvent{
			PaneID: "request/" + r.ID, PromptKey: r.ID, Title: "Guaita: " + r.Source + " needs input",
			Body: "Open the Requests inbox to review.", PairingURL: s.BaseURL() + "/requests", ReviewOnly: true,
		})
	}
	s.syncRequestNotifications()
}

func (s *Server) syncRequestNotifications() {
	s.cfg.Dispatcher.SyncWaitingPanes(append(slices.Clone(s.terminalEvents), s.requestEvents...))
}
