package server

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"guaita/herdr"
	"guaita/notify"
)

func TestIsLoopback(t *testing.T) {
	tests := []struct {
		addr     string
		expected bool
	}{
		{"127.0.0.1:8080", true},
		{"127.0.0.1", true},
		{"[::1]:9090", true},
		{"::1", true},
		{"localhost:8085", true},
		{"192.168.1.50:8085", false},
		{"10.0.0.1:443", false},
		{"172.16.0.1:80", false},
	}

	for _, tt := range tests {
		got := IsLoopback(tt.addr)
		if got != tt.expected {
			t.Errorf("IsLoopback(%q) = %v; expected %v", tt.addr, got, tt.expected)
		}
	}
}

func TestHandleIndex_LocalhostAdmin(t *testing.T) {
	srv := New(Config{SessionToken: "secret123", SessionDays: 7, LocalIP: "192.168.1.100", Port: "8085"})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:54321" // loopback
	rec := httptest.NewRecorder()

	srv.HandleIndex(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "LOCALHOST ADMIN") {
		t.Errorf("expected localhost admin badge in body")
	}
	if !strings.Contains(body, "Mobile Pairing") {
		t.Errorf("expected mobile pairing card")
	}
	if !strings.Contains(body, "Connected Clients") {
		t.Errorf("expected connected clients table")
	}
}

func TestAdminRoute_LocalOnly(t *testing.T) {
	const version = "v1.2.3"
	srv := New(Config{LocalIP: "192.168.1.50", Port: "8085", SessionToken: "pair-secret", AdminToken: "admin-secret", Version: version})
	handler := srv.Routes()
	request := func(path, addr string, cookie *http.Cookie, forwarded bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8085"+path, nil)
		req.RemoteAddr = addr
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if forwarded {
			req.Header.Set("X-Forwarded-For", "192.168.1.51")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	const local, remote = "127.0.0.1:50000", "192.168.1.51:50000"
	if rec := request("/admin", local, nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated admin request returned %d", rec.Code)
	}
	login := request("/admin?admin_token=admin-secret", local, nil, false)
	if login.Code != http.StatusOK || !strings.Contains(login.Body.String(), "LOCALHOST ADMIN") {
		t.Fatalf("local admin login returned %d", login.Code)
	}
	if !strings.Contains(login.Body.String(), ">Version "+version+"</span>") {
		t.Fatal("admin dashboard did not display the build version")
	}
	adminCookies := login.Result().Cookies()
	if len(adminCookies) != 1 || adminCookies[0].Name != "guaita_admin" {
		t.Fatal("expected an admin session cookie")
	}
	if denied := request("/admin?token=pair-secret", remote, nil, false); denied.Code != http.StatusUnauthorized || len(denied.Result().Cookies()) != 0 {
		t.Fatalf("admin route accepted a remote pairing token, status %d", denied.Code)
	}
	pair := request("/?token=pair-secret", remote, nil, false)
	remoteCookies := pair.Result().Cookies()
	if pair.Code != http.StatusOK || len(remoteCookies) != 1 || remoteCookies[0].Name != "guaita_session" ||
		!strings.Contains(pair.Body.String(), `id="mobileActivity"`) || strings.Contains(pair.Body.String(), `id="pairingURL"`) {
		t.Fatalf("remote root did not return the mobile interface, status %d", pair.Code)
	}
	for _, response := range []*httptest.ResponseRecorder{pair, request("/", remote, remoteCookies[0], false)} {
		if !strings.Contains(response.Body.String(), `id="appVersion" class="mobile-version" title="Guaita version">`+version+"</span>") {
			t.Fatal("mobile header did not display the build version")
		}
	}
	if root := request("/", local, adminCookies[0], false); root.Code != http.StatusOK ||
		!strings.Contains(root.Body.String(), `id="appVersion" class="badge">Version `+version+"</span>") {
		t.Fatal("local root did not display the build version")
	}
	for _, path := range []string{"/admin", "/admin/"} {
		if rec := request(path, local, adminCookies[0], false); rec.Code != http.StatusOK {
			t.Errorf("local admin cookie at %s returned %d", path, rec.Code)
		}
		if rec := request(path, remote, remoteCookies[0], false); rec.Code != http.StatusUnauthorized {
			t.Errorf("remote session at %s returned %d", path, rec.Code)
		}
		if rec := request(path, local, adminCookies[0], true); rec.Code != http.StatusUnauthorized {
			t.Errorf("proxied admin cookie at %s returned %d", path, rec.Code)
		}
	}
}

func TestStatusSnapshotRequiresRemoteSession(t *testing.T) {
	srv := New(Config{SessionToken: "pair-secret"})
	var polls int
	srv.statusProvider = func() (herdr.AgentStatus, error) {
		polls++
		return herdr.AgentStatus{
			PaneID: "w1:p1", Output: "Agent output", HerdrOnline: true,
			Panes: []herdr.PaneSummary{{PaneID: "w1:p1", AgentState: "working"}},
		}, nil
	}
	handler := srv.Routes()
	request := func(path, session string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8085"+path, nil)
		req.RemoteAddr = "192.168.1.51:50000"
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "guaita_session", Value: session})
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	denied := request("/api/status?token=pair-secret", "")
	if denied.Code != http.StatusUnauthorized || polls != 0 || strings.Contains(denied.Body.String(), "Agent output") {
		t.Fatalf("unexpected unauthorized status response: code %d, polls %d", denied.Code, polls)
	}
	session, _, err := srv.claimPairingToken("pair-secret")
	if err != nil {
		t.Fatal("status request consumed the pairing token")
	}
	res := request("/api/status", session)
	if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected snapshot status or cache header: %d, %s", res.Code, res.Header().Get("Cache-Control"))
	}
	var data wsPayload
	if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
		t.Fatal(err)
	}
	if !data.HerdrOnline || data.Output != "Agent output" || len(data.Panes) != 1 || data.Panes[0].PaneID != data.PaneID {
		t.Fatalf("unexpected session status: %+v", data)
	}
	if data.PairingURL != "" || len(data.Clients) != 0 || len(data.AuditLog) != 0 {
		t.Fatal("remote status included local admin details")
	}
}

func TestHandleIndex_RemoteUnauthorized(t *testing.T) {
	srv := New(Config{SessionToken: "secret123", SessionDays: 7})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.50:54321" // remote
	rec := httptest.NewRecorder()

	srv.HandleIndex(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", rec.Code)
	}
}

func pairRemoteClient(t *testing.T, srv *Server, token string) *http.Cookie {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/?token="+token, nil)
	req.RemoteAddr = "192.168.1.50:54321"
	rec := httptest.NewRecorder()
	srv.HandleIndex(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on pairing, got %d", rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "guaita_session" {
			return c
		}
	}
	t.Fatalf("expected guaita_session cookie after pairing")
	return nil
}

func TestHandleIndex_RemoteAuthorizedWithQueryToken(t *testing.T) {
	srv := New(Config{SessionToken: "secret123", SessionDays: 5})
	foundCookie := pairRemoteClient(t, srv, "secret123")

	if foundCookie.Value == "" || foundCookie.Value == "secret123" {
		t.Errorf("expected unique opaque session cookie distinct from pairing token, got %q", foundCookie.Value)
	}
	if !foundCookie.HttpOnly {
		t.Errorf("expected cookie to be HttpOnly")
	}
	if foundCookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("expected SameSiteLaxMode")
	}

	// Follow-up request to "/" (or reload of "/?token=secret123") with the issued cookie succeeds
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.RemoteAddr = "192.168.1.50:54321"
	req2.AddCookie(foundCookie)
	rec2 := httptest.NewRecorder()
	srv.HandleIndex(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on follow-up request, got %d", rec2.Code)
	}
	body := rec2.Body.String()
	if !strings.Contains(body, "Guaita // Mobile Sentinel") {
		t.Errorf("expected body to contain mobile title")
	}
	if !strings.Contains(body, "5-day session duration") {
		t.Errorf("expected body to contain '5-day session duration'")
	}
}

func TestHandleIndex_RemoteAuthorizedWithCookie(t *testing.T) {
	srv := New(Config{SessionToken: "secret123", SessionDays: 7})
	cookie := pairRemoteClient(t, srv, "secret123")

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.50:54321" // remote
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()

	srv.HandleIndex(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}
}

func TestHandleAction_RemoteUnauthorized(t *testing.T) {
	srv := New(Config{SessionToken: "secret123", SessionDays: 7})
	req := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader("action=approve"))
	req.RemoteAddr = "192.168.1.50:54321" // remote
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	srv.HandleAction(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", rec.Code)
	}
}

func TestHandleAction_LocalhostAuthorized(t *testing.T) {
	var capturedAction string
	srv := New(Config{SessionToken: "secret123", SessionDays: 7})
	srv.actionSender = func(action string) error {
		capturedAction = action
		return nil
	}

	form := url.Values{}
	form.Set("action", "approve")
	req := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(form.Encode()))
	req.RemoteAddr = "127.0.0.1:44444" // loopback
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	srv.HandleAction(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}
	if capturedAction != "approve" {
		t.Errorf("expected captured action 'approve', got %s", capturedAction)
	}
}

func TestActionsSharePendingStateAcrossWebAndTelegram(t *testing.T) {
	dispatcher := notify.NewDispatcher()
	srv := New(Config{SessionToken: "secret123", Dispatcher: dispatcher})
	var calls int
	srv.actionPaneSender = func(paneID, action string) error {
		calls++
		if paneID != "%4" || action != "approve" {
			t.Fatalf("unexpected action (%q, %q)", paneID, action)
		}
		return nil
	}
	srv.telegramNotifier = notify.NewTelegram("", "", nil)
	srv.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{Waiting: true, PaneID: "%4", PromptType: "confirm", PromptText: "Approve?"}, nil
	}
	waiting, _, _, _ := srv.pollStatus()

	form := url.Values{"action": {"approve"}, "pane_id": {"%4"}}
	req := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(form.Encode()))
	req.RemoteAddr = "127.0.0.1:44444"
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.HandleAction(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected web action to succeed, got %d", rec.Code)
	}
	if err := srv.HandleTelegramAction(srv.telegramNotifier, notify.TelegramAction{PaneID: "%4", PromptKey: waiting.PromptID, Action: "approve"}); !errors.Is(err, errApprovalConsumed) {
		t.Fatalf("expected stale Telegram action to be rejected, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected exactly one agent action, got %d", calls)
	}

	status := herdr.AgentStatus{
		Waiting: true,
		PaneID:  "%4",
		Panes:   []herdr.PaneSummary{{PaneID: "%4", Waiting: true}},
	}
	srv.maskConsumedWaiting(&status)
	if status.Waiting || status.Panes[0].Waiting {
		t.Fatal("expected web status to hide the consumed request")
	}
}

func TestTelegramActionPreventsRepeatedWebApproval(t *testing.T) {
	dispatcher := notify.NewDispatcher()
	srv := New(Config{SessionToken: "secret123", Dispatcher: dispatcher})
	var calls int
	srv.actionPaneSender = func(_, _ string) error {
		calls++
		return nil
	}
	srv.telegramNotifier = notify.NewTelegram("", "", nil)
	srv.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{Waiting: true, PaneID: "%8", PromptType: "confirm"}, nil
	}
	waiting, _, _, _ := srv.pollStatus()
	if err := srv.HandleTelegramAction(srv.telegramNotifier, notify.TelegramAction{PaneID: "%8", PromptKey: waiting.PromptID, Action: "reject"}); err != nil {
		t.Fatalf("expected Telegram action to succeed: %v", err)
	}

	form := url.Values{"action": {"reject"}, "pane_id": {"%8"}}
	req := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(form.Encode()))
	req.RemoteAddr = "127.0.0.1:44444"
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.HandleAction(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected duplicate web action to return 409, got %d", rec.Code)
	}
	if calls != 1 {
		t.Fatalf("expected one dispatch, got %d", calls)
	}
}

func TestObservedPromptIdentityFollowsTheRequestLifecycle(t *testing.T) {
	const pane = "fixture-pane"
	srv := New(Config{Dispatcher: notify.NewDispatcher()})
	source := notify.NewTelegram("", "", nil)
	srv.telegramNotifier = source
	status := herdr.AgentStatus{
		PaneID: pane, TerminalID: "fixture-terminal", Waiting: true,
		PromptType: "confirm", PromptText: "Continue?",
		Panes: []herdr.PaneSummary{{PaneID: pane, CompletionSeq: 1}},
	}
	srv.statusProvider = func() (herdr.AgentStatus, error) { return status, nil }
	calls := 0
	srv.actionPaneSender = func(_, _ string) error { calls++; return nil }
	first, _, _, _ := srv.pollStatus()
	unchanged, _, _, _ := srv.pollStatus()
	if first.PromptID == "" || first.PromptID != unchanged.PromptID {
		t.Fatal("an uninterrupted request must keep its identity")
	}
	status.Waiting = false
	srv.pollStatus()
	status.Waiting = true
	second, _, _, _ := srv.pollStatus()
	if first.PromptID == second.PromptID {
		t.Fatal("a later request must receive a new identity even with identical text")
	}
	stale := notify.TelegramAction{PaneID: pane, PromptKey: first.PromptID, Action: "approve"}
	if err := srv.HandleTelegramAction(source, stale); !errors.Is(err, errApprovalConsumed) || calls != 0 {
		t.Fatalf("stale notification dispatched input: %v", err)
	}
	status.Panes[0].CompletionSeq++
	third, _, _, _ := srv.pollStatus()
	if second.PromptID == third.PromptID {
		t.Fatal("an observed turn boundary must change the prompt identity")
	}
	status.TerminalID = "replacement-terminal"
	fourth, _, _, _ := srv.pollStatus()
	if third.PromptID == fourth.PromptID {
		t.Fatal("a replaced terminal must receive a new prompt identity")
	}
	current := notify.TelegramAction{PaneID: pane, PromptKey: fourth.PromptID, Action: "approve"}
	srv.telegramNotifier = nil
	if err := srv.HandleTelegramAction(source, current); !errors.Is(err, errApprovalConsumed) || calls != 0 {
		t.Fatalf("inactive notifier dispatched input: %v", err)
	}

	status.PromptType = herdr.PromptCodexApproval
	status.PromptOptions = []herdr.PromptOption{{Key: "1", Label: "Approve"}, {Key: "2", Label: "Reject"}}
	structured, _, _, _ := srv.pollStatus()
	if payload := srv.sessionSnapshot(structured, pane); payload.QuestionID != structured.PromptID {
		t.Fatal("web status did not use the observed request identity")
	}
	// Herdr observed a transition between our polls, although the visible menu stayed identical.
	status.StateSeq++
	replaced, _, _, _ := srv.pollStatus()
	if replaced.PromptID == structured.PromptID {
		t.Fatal("an identical menu after a Herdr transition must get a new identity")
	}
	if err := srv.sendObservedQuestion(t.Context(), pane, structured.PromptID, "1", false); !errors.Is(err, herdr.ErrQuestionChanged) {
		t.Fatalf("previous web approval was accepted for an identical later prompt: %v", err)
	}
}

func TestHandleAction_RemoteAuthorizedWithHeadersAndJSON(t *testing.T) {
	var capturedAction string
	srv := New(Config{SessionToken: "secret123", SessionDays: 7})
	srv.actionSender = func(action string) error {
		capturedAction = action
		return nil
	}
	cookie := pairRemoteClient(t, srv, "secret123")

	// 1. With X-Guaita-Token header (using active session ID) and JSON body
	reqJSON := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(`{"action":"reject"}`))
	reqJSON.RemoteAddr = "192.168.1.50:54321"
	reqJSON.Header.Set("X-Guaita-Token", cookie.Value)
	recJSON := httptest.NewRecorder()
	srv.HandleAction(recJSON, reqJSON)

	if recJSON.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for X-Guaita-Token, got %d", recJSON.Code)
	}
	if capturedAction != "reject" {
		t.Errorf("expected 'reject', got %s", capturedAction)
	}

	// 2. With Authorization Bearer and form body
	reqBearer := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader("action=enter"))
	reqBearer.RemoteAddr = "192.168.1.50:54321"
	reqBearer.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqBearer.Header.Set("Authorization", "Bearer "+cookie.Value)
	recBearer := httptest.NewRecorder()
	srv.HandleAction(recBearer, reqBearer)

	if recBearer.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for Bearer token, got %d", recBearer.Code)
	}
	if capturedAction != "enter" {
		t.Errorf("expected 'enter', got %s", capturedAction)
	}
}

func TestHandleDisconnectClient_Security(t *testing.T) {
	srv := New(Config{SessionToken: "secret123"})

	// 1. Remote request -> 403 Forbidden
	reqRemote := httptest.NewRequest(http.MethodPost, "/api/clients/disconnect", strings.NewReader("id=abc"))
	reqRemote.RemoteAddr = "192.168.1.50:12345"
	reqRemote.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recRemote := httptest.NewRecorder()
	srv.HandleDisconnectClient(recRemote, reqRemote)
	if recRemote.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for remote disconnect, got %d", recRemote.Code)
	}

	// 2. Localhost request -> 200 OK
	reqLocal := httptest.NewRequest(http.MethodPost, "/api/clients/disconnect", strings.NewReader("id=abc"))
	reqLocal.RemoteAddr = "127.0.0.1:12345"
	reqLocal.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recLocal := httptest.NewRecorder()
	srv.HandleDisconnectClient(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for localhost disconnect, got %d", recLocal.Code)
	}
}

func TestHandleRegenerateToken_Security(t *testing.T) {
	srv := New(Config{SessionToken: "initial-token", LocalIP: "192.168.1.100", Port: "8085"})

	// 1. Remote request -> 403 Forbidden
	reqRemote := httptest.NewRequest(http.MethodPost, "/api/token/regenerate", nil)
	reqRemote.RemoteAddr = "192.168.1.50:12345"
	recRemote := httptest.NewRecorder()
	srv.HandleRegenerateToken(recRemote, reqRemote)
	if recRemote.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for remote token regeneration, got %d", recRemote.Code)
	}

	// 2. Localhost request -> 200 OK with new token
	reqLocal := httptest.NewRequest(http.MethodPost, "/api/token/regenerate", nil)
	reqLocal.RemoteAddr = "127.0.0.1:12345"
	recLocal := httptest.NewRecorder()
	srv.HandleRegenerateToken(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for localhost token regeneration, got %d", recLocal.Code)
	}

	var resp map[string]string
	if err := json.Unmarshal(recLocal.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse JSON response: %v", err)
	}

	if resp["token"] == "initial-token" {
		t.Errorf("token should have changed from initial-token")
	}
	if srv.Token() != resp["token"] {
		t.Errorf("server token mismatch: %s != %s", srv.Token(), resp["token"])
	}
	if resp["qr_base64"] == "" {
		t.Errorf("expected non-empty qr_base64 in response")
	}
}

type memoryListener struct {
	conns  chan net.Conn
	closed bool
	mu     sync.Mutex
}

func newMemoryListener() *memoryListener {
	return &memoryListener{conns: make(chan net.Conn, 10)}
}

func (l *memoryListener) Accept() (net.Conn, error) {
	conn, ok := <-l.conns
	if !ok {
		return nil, errors.New("listener closed")
	}
	return conn, nil
}

func (l *memoryListener) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		l.closed = true
		close(l.conns)
	}
	return nil
}

func (l *memoryListener) Addr() net.Addr {
	return &net.IPAddr{IP: net.IPv4(127, 0, 0, 1)}
}

type pipeAddrConn struct {
	net.Conn
	remoteAddr net.Addr
}

func (p *pipeAddrConn) RemoteAddr() net.Addr {
	return p.remoteAddr
}

func TestHandleWebSocket_StreamAndHub(t *testing.T) {
	srv := New(Config{
		SessionToken: "secret123",
		SessionDays:  7,
		PollInterval: 10 * time.Millisecond,
	})
	srv.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{Output: "Prompt active", Waiting: true}, nil
	}
	expiredCookie := pairRemoteClient(t, srv, "secret123")

	listener := newMemoryListener()
	defer listener.Close()

	httpServer := &http.Server{Handler: srv.Routes()}
	go func() {
		_ = httpServer.Serve(listener)
	}()
	defer httpServer.Close()

	dialer := &websocket.Dialer{
		NetDial: func(network, addr string) (net.Conn, error) {
			serverConn, clientConn := net.Pipe()
			wrappedServerConn := &pipeAddrConn{
				Conn:       serverConn,
				remoteAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 54321},
			}
			listener.conns <- wrappedServerConn
			return clientConn, nil
		},
	}

	conn, resp, err := dialer.Dial("ws://localhost/ws", nil)
	if err != nil {
		t.Fatalf("unexpected WS dial error: %v (resp: %v)", err, resp)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}

	var payload wsPayload
	if err := conn.ReadJSON(&payload); err != nil {
		t.Fatalf("failed to read JSON from websocket: %v", err)
	}

	if !payload.Waiting {
		t.Errorf("expected payload.Waiting to be true")
	}
	if payload.Output != "Prompt active" {
		t.Errorf("expected output 'Prompt active', got %s", payload.Output)
	}
	// Localhost WS should receive the clients list
	if len(payload.Clients) != 1 {
		t.Errorf("expected 1 connected client, got %d", len(payload.Clients))
	}
	if payload.PairingURL != srv.PairingURL() || payload.QRBase64 == "" {
		t.Fatal("local dashboard did not receive its LAN pairing QR")
	}
	previousURL := payload.PairingURL
	srv.mu.Lock()
	srv.activeSessionEnd = time.Now().Add(-time.Second)
	srv.mu.Unlock()

	for payload.PairingURL == previousURL || payload.PairingURL == "" {
		payload = wsPayload{}
		if err := conn.ReadJSON(&payload); err != nil {
			t.Fatalf("local dashboard did not receive a fresh QR after expiry: %v", err)
		}
	}
	nextURL, err := url.Parse(payload.PairingURL)
	if err != nil || payload.QRBase64 != GenerateQRBase64(payload.PairingURL) {
		t.Fatal("refreshed pairing URL and QR do not match")
	}
	nextToken := nextURL.Query().Get("token")
	if nextToken == "" || nextToken == "secret123" {
		t.Fatal("dashboard did not rotate the used pairing token")
	}
	stale := httptest.NewRequest(http.MethodGet, previousURL, nil)
	stale.RemoteAddr = "192.0.2.10:12345"
	stale.AddCookie(expiredCookie)
	rejected := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rejected, stale)
	if rejected.Code != http.StatusUnauthorized {
		t.Fatalf("expired session or spent QR returned %d", rejected.Code)
	}
	nextCookie := pairRemoteClient(t, srv, nextToken)
	if nextCookie.Value == expiredCookie.Value || time.Until(nextCookie.Expires) < 6*24*time.Hour {
		t.Fatal("re-pairing did not issue a fresh session")
	}
}

func TestHandleManifestAndSW(t *testing.T) {
	srv := New(Config{})

	// Manifest
	reqM := httptest.NewRequest(http.MethodGet, "/manifest.json", nil)
	recM := httptest.NewRecorder()
	srv.HandleManifest(recM, reqM)
	if recM.Code != http.StatusOK {
		t.Errorf("expected 200 OK for manifest, got %d", recM.Code)
	}
	if recM.Header().Get("Content-Type") != "application/manifest+json" {
		t.Errorf("unexpected content-type: %s", recM.Header().Get("Content-Type"))
	}

	// Service Worker
	reqSW := httptest.NewRequest(http.MethodGet, "/sw.js", nil)
	recSW := httptest.NewRecorder()
	srv.HandleServiceWorker(recSW, reqSW)
	if recSW.Code != http.StatusOK {
		t.Errorf("expected 200 OK for sw.js, got %d", recSW.Code)
	}
	if recSW.Header().Get("Content-Type") != "application/javascript" {
		t.Errorf("unexpected content-type: %s", recSW.Header().Get("Content-Type"))
	}
}

func TestHandleSelectPane_AndPaneRouting(t *testing.T) {
	srv := New(Config{SessionToken: "pane-secret"})
	var gotPane, gotAction string
	srv.actionPaneSender = func(paneID, action string) error {
		gotPane = paneID
		gotAction = action
		return nil
	}

	// Select a specific pane from localhost
	reqSel := httptest.NewRequest(http.MethodPost, "/api/panes/select", strings.NewReader("pane_id=w2:p1"))
	reqSel.RemoteAddr = "127.0.0.1:50000"
	reqSel.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recSel := httptest.NewRecorder()
	srv.HandleSelectPane(recSel, reqSel)
	if recSel.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on select pane, got %d", recSel.Code)
	}

	// Action without explicit pane_id must route to the pinned pane
	reqAct := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader("action=approve"))
	reqAct.RemoteAddr = "127.0.0.1:50000"
	reqAct.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recAct := httptest.NewRecorder()
	srv.HandleAction(recAct, reqAct)
	if recAct.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on action, got %d", recAct.Code)
	}
	if gotPane != "w2:p1" || gotAction != "approve" {
		t.Errorf("expected routed action (w2:p1, approve), got (%q, %q)", gotPane, gotAction)
	}

	// Action with explicit pane_id overrides pinned pane
	reqAct2 := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader("action=reject&pane_id=%253"))
	reqAct2.RemoteAddr = "127.0.0.1:50000"
	reqAct2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recAct2 := httptest.NewRecorder()
	srv.HandleAction(recAct2, reqAct2)
	if gotPane != "%3" || gotAction != "reject" {
		t.Errorf("expected explicit pane override (%%3, reject), got (%q, %q)", gotPane, gotAction)
	}
}

func TestHandleWebSocket_StreamsPromptForConversation(t *testing.T) {
	srv := New(Config{
		SessionToken: "secret123",
		SessionDays:  7,
		PollInterval: 10 * time.Millisecond,
	})
	srv.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{
			Output:      "Which environment should we deploy to?",
			Waiting:     true,
			PromptType:  "question",
			PromptText:  "Which environment should we deploy to?",
			AgentState:  "idle",
			PaneID:      "w1:p1",
			HerdrOnline: true,
		}, nil
	}

	listener := newMemoryListener()
	defer listener.Close()

	httpServer := &http.Server{Handler: srv.Routes()}
	go func() {
		_ = httpServer.Serve(listener)
	}()
	defer httpServer.Close()

	dialer := &websocket.Dialer{
		NetDial: func(network, addr string) (net.Conn, error) {
			serverConn, clientConn := net.Pipe()
			wrappedServerConn := &pipeAddrConn{
				Conn:       serverConn,
				remoteAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 54321},
			}
			listener.conns <- wrappedServerConn
			return clientConn, nil
		},
	}

	conn, _, err := dialer.Dial("ws://localhost/ws", nil)
	if err != nil {
		t.Fatalf("unexpected WS dial error: %v", err)
	}
	defer conn.Close()

	var payload wsPayload
	if err := conn.ReadJSON(&payload); err != nil {
		t.Fatalf("failed to read JSON from websocket: %v", err)
	}
	if !payload.Waiting || payload.PromptType != "question" {
		t.Errorf("expected waiting question payload, got waiting=%v type=%q", payload.Waiting, payload.PromptType)
	}
	if payload.PromptText != "Which environment should we deploy to?" {
		t.Errorf("unexpected prompt_text: %q", payload.PromptText)
	}

	// Verify mobile and admin HTML templates include a conversation, prompt controls, and a separate terminal view
	mobileHTML := RenderMobileHTMLWithNonce(7, "testnonce")
	if strings.Contains(mobileHTML, "%!") {
		t.Errorf("mobileHTML contains broken fmt.Sprintf verb")
	}
	for _, needle := range []string{"createConversation", "rawTerminalView", "questionPillsMobile", "createScrollTracker"} {
		if !strings.Contains(mobileHTML, needle) {
			t.Errorf("expected mobileHTML to contain %q", needle)
		}
	}

	adminHTML := RenderAdminHTML(AdminPageData{SessionDays: 7, CSPNonce: "testnonce"})
	if strings.Contains(adminHTML, "%!") {
		t.Errorf("adminHTML contains broken fmt.Sprintf verb")
	}
	for _, needle := range []string{"createConversation", "adminRawBody", "questionActionsAdmin", "createScrollTracker(chatBody"} {
		if !strings.Contains(adminHTML, needle) {
			t.Errorf("expected adminHTML to contain %q", needle)
		}
	}
}

func TestHandleWebSocket_StreamsPromptOptionsAndDispatchesOptionActions(t *testing.T) {
	var capturedAction string
	var capturedPane string

	srv := New(Config{
		SessionToken: "secret123",
		SessionDays:  7,
		PollInterval: 10 * time.Millisecond,
	})
	srv.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{
			Output:     "Would you like to run the following command?\n› 1. Yes, proceed\n  2. Always allow",
			Waiting:    true,
			PromptType: "confirm",
			PromptText: "Would you like to run the following command?",
			PromptOptions: []herdr.PromptOption{
				{Key: "1", Label: "Yes, proceed (y)", Style: "approve"},
				{Key: "2", Label: "Yes, and don't ask again (p)", Style: "always"},
				{Key: "esc", Label: "No, and tell Codex what to do differently (esc)", Style: "reject"},
			},
			AgentState:  "idle",
			PaneID:      "w1:p2",
			HerdrOnline: true,
		}, nil
	}
	srv.actionPaneSender = func(paneID, action string) error {
		capturedPane = paneID
		capturedAction = action
		return nil
	}

	listener := newMemoryListener()
	defer listener.Close()

	httpServer := &http.Server{Handler: srv.Routes()}
	go func() {
		_ = httpServer.Serve(listener)
	}()
	defer httpServer.Close()

	dialer := &websocket.Dialer{
		NetDial: func(network, addr string) (net.Conn, error) {
			serverConn, clientConn := net.Pipe()
			wrappedServerConn := &pipeAddrConn{
				Conn:       serverConn,
				remoteAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 54321},
			}
			listener.conns <- wrappedServerConn
			return clientConn, nil
		},
	}

	conn, _, err := dialer.Dial("ws://localhost/ws", nil)
	if err != nil {
		t.Fatalf("unexpected WS dial error: %v", err)
	}
	defer conn.Close()

	var payload wsPayload
	if err := conn.ReadJSON(&payload); err != nil {
		t.Fatalf("failed to read JSON from websocket: %v", err)
	}
	if !payload.Waiting || len(payload.PromptOptions) != 3 {
		t.Fatalf("expected 3 prompt options, got %d (waiting=%v)", len(payload.PromptOptions), payload.Waiting)
	}
	if payload.PromptOptions[0].Key != "1" || payload.PromptOptions[0].Style != "approve" {
		t.Errorf("unexpected option 0: %+v", payload.PromptOptions[0])
	}
	if payload.PromptOptions[1].Key != "2" || payload.PromptOptions[1].Style != "always" {
		t.Errorf("unexpected option 1: %+v", payload.PromptOptions[1])
	}
	if payload.PromptOptions[2].Key != "esc" || payload.PromptOptions[2].Style != "reject" {
		t.Errorf("unexpected option 2: %+v", payload.PromptOptions[2])
	}

	// Verify template HTML elements and CSS classes for prompt options
	mobileHTML := RenderMobileHTMLWithNonce(7, "testnonce")
	if strings.Contains(mobileHTML, "%!") {
		t.Errorf("mobileHTML contains broken fmt.Sprintf verb")
	}
	for _, needle := range []string{"optionsPillsMobile", "pill-option", "pill-always"} {
		if !strings.Contains(mobileHTML, needle) {
			t.Errorf("expected mobileHTML to contain %q", needle)
		}
	}

	adminHTML := RenderAdminHTML(AdminPageData{SessionDays: 7, CSPNonce: "testnonce"})
	if strings.Contains(adminHTML, "%!") {
		t.Errorf("adminHTML contains broken fmt.Sprintf verb")
	}
	for _, needle := range []string{"optionsActionsAdmin", "btn-act-option", "btn-act-always"} {
		if !strings.Contains(adminHTML, needle) {
			t.Errorf("expected adminHTML to contain %q", needle)
		}
	}

	// Dispatch option "2" with pane_id
	form := url.Values{"action": {"2"}, "pane_id": {"w1:p2"}}
	req := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(form.Encode()))
	req.RemoteAddr = "127.0.0.1:44444"
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	srv.HandleAction(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on option action dispatch, got %d", rec.Code)
	}
	if capturedAction != "2" || capturedPane != "w1:p2" {
		t.Errorf("expected dispatched action ('2', 'w1:p2'), got (%q, %q)", capturedAction, capturedPane)
	}
}

func TestObservedPromptIsStableAcrossTimerAndCursorUpdates(t *testing.T) {
	opts := []herdr.PromptOption{
		{Key: "1", Label: "Yes"},
		{Key: "2", Label: "No"},
	}

	status := herdr.AgentStatus{Waiting: true, PaneID: "fixture-pane", PromptType: "confirm", PromptOptions: opts}
	srv := New(Config{})
	srv.statusProvider = func() (herdr.AgentStatus, error) { return status, nil }
	status.PromptText = "Allow file edit? [0:12] · 128tokens\n❯ 1. Yes\n  2. No"
	first, _, _, _ := srv.pollStatus()
	status.PromptText = "Allow file edit? [0:15] · 140tokens\n  1. Yes\n› 2. No"
	second, _, _, _ := srv.pollStatus()
	if first.PromptID != second.PromptID {
		t.Fatal("terminal decoration changed the request identity")
	}
}

func TestDispatchWaitingStatuses_SuppressesPushAlertsForIdleQuestionsWithoutOptions(t *testing.T) {
	dispatcher := notify.NewDispatcher()
	srv := New(Config{SessionToken: "test", Dispatcher: dispatcher})

	// 1. Idle conversational question without choices is filtered out from push dispatcher
	idleQuestion := []herdr.AgentStatus{
		{
			PaneID:        "w1:p1",
			PromptType:    "question",
			PromptText:    "Any other questions?",
			PromptOptions: nil,
			AgentState:    "idle",
			Waiting:       true,
		},
	}
	srv.dispatchWaitingStatuses(idleQuestion)
	if dispatcher.IsWaitingConsumed("w1:p1") || dispatcher.ClaimWaiting("w1:p1").Result != notify.ClaimMissing {
		t.Errorf("expected idle conversational question to NOT be registered in notification dispatcher")
	}

	// 2. Blocked question from orchestrator IS registered
	blockedQuestion := []herdr.AgentStatus{
		{
			PaneID:        "w1:p2",
			PromptType:    "question",
			PromptText:    "Enter API key:",
			PromptOptions: nil,
			AgentState:    "blocked",
			Waiting:       true,
		},
	}
	srv.dispatchWaitingStatuses(blockedQuestion)
	if dispatcher.ClaimWaiting("w1:p2").Result != notify.ClaimAcquired {
		t.Errorf("expected blocked question from orchestrator to be registered in notification dispatcher")
	}

	// 3. Question with interactive options IS registered
	questionWithOptions := []herdr.AgentStatus{
		{
			PaneID:     "w1:p3",
			PromptType: "question",
			PromptText: "Which engine?",
			PromptOptions: []herdr.PromptOption{
				{Key: "1", Label: "PostgreSQL"},
			},
			AgentState: "idle",
			Waiting:    true,
		},
	}
	srv.dispatchWaitingStatuses(questionWithOptions)
	if dispatcher.ClaimWaiting("w1:p3").Result != notify.ClaimAcquired {
		t.Errorf("expected question with options to be registered in notification dispatcher")
	}
	srv.dispatchWaitingStatuses([]herdr.AgentStatus{{
		PaneID: "w1:p4", PromptType: "question", PromptText: "Question 1/1\nWhich folder should I use?",
		AgentState: "idle", Waiting: true,
	}})
	if dispatcher.ClaimWaiting("w1:p4").Result != notify.ClaimAcquired {
		t.Error("expected explicit question overlay to notify despite the idle agent state")
	}

}

func TestCompletedTurnsSendsOnlyNewCodexCompletions(t *testing.T) {
	var turns completedTurns
	for _, step := range []struct {
		state   string
		seq     uint64
		waiting bool
		notify  bool
	}{
		{state: "idle", seq: 10},
		{state: "working"},
		{state: "blocked", waiting: true},
		{state: "idle", seq: 10},
		{state: "working"},
		{state: "done", seq: 15, notify: true},
		{state: "idle", seq: 15},
		{state: "done", seq: 20, notify: true},
	} {
		pane := herdr.PaneSummary{
			PaneID: "w1:p1", TerminalID: "t1", Agent: "codex",
			AgentState: step.state, CompletionSeq: step.seq, Waiting: step.waiting,
		}
		panes := turns.observe([]herdr.PaneSummary{pane})
		if got := len(panes) == 1 && panes[0] == pane.PaneID; got != step.notify {
			t.Fatalf("state %q sequence %d: notified %v, want %v", step.state, step.seq, got, step.notify)
		}
	}
}

func TestCompletedTurnsHandlesLegacyAndIgnoresSessionReplacement(t *testing.T) {
	var turns completedTurns
	pane := herdr.PaneSummary{PaneID: "w1:p1", TerminalID: "t1", Agent: "codex", AgentState: "working"}
	if got := turns.observe([]herdr.PaneSummary{pane}); len(got) != 0 {
		t.Fatal("starting work must not notify")
	}
	pane.AgentState = "idle"
	if got := turns.observe([]herdr.PaneSummary{pane}); len(got) != 1 {
		t.Fatal("legacy working-to-idle transition should notify")
	}
	pane.TerminalID = "t2"
	pane.CompletionSeq = 5
	if got := turns.observe([]herdr.PaneSummary{pane}); len(got) != 0 {
		t.Fatal("a replaced session must not notify for an old completion")
	}
}

func TestSessionPermissionsRequireCurrentAuthorizedPane(t *testing.T) {
	srv := New(Config{})
	srv.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{PaneID: "w1:p1", TerminalID: "t1", Output: "Plan mode", Panes: []herdr.PaneSummary{{PaneID: "w1:p1", Agent: "agy", Backend: "herdr"}}}, nil
	}
	handler := srv.Routes()
	for _, tc := range []struct {
		method, addr, origin, pane string
		code                       int
	}{
		{"GET", "127.0.0.1:8085", "", "w1:p1", 405},
		{"POST", "192.0.2.7:8085", "", "w1:p1", 401},
		{"POST", "127.0.0.1:8085", "https://example.invalid", "w1:p1", 403},
		{"POST", "127.0.0.1:8085", "", "w1:p2", 409},
		{"POST", "127.0.0.1:8085", "", "w1:p1", 409},
	} {
		req := httptest.NewRequest(tc.method, "http://localhost:8085/api/panes/permissions", strings.NewReader("version=stale&action=cycle&pane_id="+tc.pane))
		req.RemoteAddr = tc.addr
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatalf("expected %d, got %d", tc.code, w.Code)
		}
	}
}
