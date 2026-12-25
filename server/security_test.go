package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"guaita/config"
	"guaita/herdr"
	"guaita/notify"
)

func TestActivityImageRequiresAuthorizedSession(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	rollout := filepath.Join(dir, "sessions", "2026", "01", "01", "rollout-fixture-example.jsonl")
	if err := os.MkdirAll(filepath.Dir(rollout), 0700); err != nil {
		t.Fatal(err)
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(picture.Bytes())
	row := `{"type":"response_item","payload":{"type":"image_generation_call","id":"example","result":"` + encoded + `"}}`
	if err := os.WriteFile(rollout, []byte(row), 0600); err != nil {
		t.Fatal(err)
	}
	srv := New(Config{SessionToken: "fixture-pairing", LocalIP: "192.0.2.1"})
	activity := srv.activityReader.Snapshot(herdr.AgentStatus{
		PaneID: "example-pane", NativeSession: herdr.NativeSession{Agent: "codex", Kind: "id", Value: "example"},
	})
	if activity == nil || activity.Messages == nil || len(*activity.Messages) != 1 || len((*activity.Messages)[0].Images) != 1 {
		t.Fatalf("unexpected activity: %+v", activity)
	}
	path := "/api/activity/image/" + activity.Session + "/" + (*activity.Messages)[0].Images[0]
	handler := srv.Routes()
	remote := httptest.NewRequest(http.MethodGet, "http://192.0.2.1:8085"+path, nil)
	remote.RemoteAddr = "192.0.2.2:50000"
	denied := httptest.NewRecorder()
	handler.ServeHTTP(denied, remote)
	if denied.Code != http.StatusUnauthorized || bytes.Equal(denied.Body.Bytes(), picture.Bytes()) {
		t.Fatalf("unauthorized image request returned %d", denied.Code)
	}
	cookie, _, err := srv.claimPairingToken("fixture-pairing")
	if err != nil {
		t.Fatal("could not create fixture pairing")
	}
	remote.AddCookie(&http.Cookie{Name: "guaita_session", Value: cookie})
	allowed := httptest.NewRecorder()
	handler.ServeHTTP(allowed, remote)
	if allowed.Code != http.StatusOK || allowed.Header().Get("Content-Type") != "image/png" ||
		allowed.Header().Get("Cache-Control") != "no-store" || !bytes.Equal(allowed.Body.Bytes(), picture.Bytes()) {
		t.Fatalf("authorized image returned %d with headers %v", allowed.Code, allowed.Header())
	}
	if err := os.Remove(rollout); err != nil {
		t.Fatal(err)
	}
	gone := httptest.NewRecorder()
	handler.ServeHTTP(gone, remote)
	if gone.Code != 404 {
		t.Fatal("image retained after source removal")
	}

}

func TestSecurity_OneTimePairingAndNoTwoSessions(t *testing.T) {
	srv := New(Config{SessionToken: "pair-token-xyz", SessionDays: 7})

	// 0. HEAD or prefetch requests must NOT consume the one-time pairing token
	reqHead := httptest.NewRequest(http.MethodHead, "/?token=pair-token-xyz", nil)
	reqHead.RemoteAddr = "192.168.1.50:54321"
	recHead := httptest.NewRecorder()
	srv.HandleIndex(recHead, reqHead)
	if recHead.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for HEAD, got %d", recHead.Code)
	}

	reqPrefetch := httptest.NewRequest(http.MethodGet, "/?token=pair-token-xyz", nil)
	reqPrefetch.RemoteAddr = "192.168.1.50:54321"
	reqPrefetch.Header.Set("Sec-Purpose", "prefetch")
	recPrefetch := httptest.NewRecorder()
	srv.HandleIndex(recPrefetch, reqPrefetch)
	if recPrefetch.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for prefetch, got %d", recPrefetch.Code)
	}

	// 1. Legitimate device 1 pairs with the one-time token
	cookie1 := pairRemoteClient(t, srv, "pair-token-xyz")

	// 1b. Device 1 reloading the same /?token=... URL WITH its cookie still succeeds
	reqReload := httptest.NewRequest(http.MethodGet, "/?token=pair-token-xyz", nil)
	reqReload.RemoteAddr = "192.168.1.50:54321"
	reqReload.AddCookie(cookie1)
	recReload := httptest.NewRecorder()
	srv.HandleIndex(recReload, reqReload)
	if recReload.Code != http.StatusOK {
		t.Fatalf("expected 200 when paired device reloads URL with valid cookie, got %d", recReload.Code)
	}

	// 2. Attacker / device 2 attempts to reuse the same pairing token
	req2 := httptest.NewRequest(http.MethodGet, "/?token=pair-token-xyz", nil)
	req2.RemoteAddr = "192.168.1.77:12345"
	rec2 := httptest.NewRecorder()
	srv.HandleIndex(rec2, req2)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when reusing claimed pairing token, got %d", rec2.Code)
	}

	// 3. Attacker attempts to use the raw pairing token as a session cookie or Bearer token
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.RemoteAddr = "192.168.1.77:12345"
	req3.AddCookie(&http.Cookie{Name: "guaita_session", Value: "pair-token-xyz"})
	rec3 := httptest.NewRecorder()
	srv.HandleIndex(rec3, req3)
	if rec3.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when using pairing token as session cookie, got %d", rec3.Code)
	}

	// 4. Device 1's issued session cookie works
	req4 := httptest.NewRequest(http.MethodGet, "/", nil)
	req4.RemoteAddr = "192.168.1.50:54321"
	req4.AddCookie(cookie1)
	rec4 := httptest.NewRecorder()
	srv.HandleIndex(rec4, req4)
	if rec4.Code != http.StatusOK {
		t.Fatalf("expected 200 for paired session cookie, got %d", rec4.Code)
	}

	// 5. Regenerating token revokes Device 1's session cookie immediately
	reqRegen := httptest.NewRequest(http.MethodPost, "/api/token/regenerate", nil)
	reqRegen.RemoteAddr = "127.0.0.1:50000"
	recRegen := httptest.NewRecorder()
	srv.HandleRegenerateToken(recRegen, reqRegen)
	if recRegen.Code != http.StatusOK {
		t.Fatalf("expected 200 on token regenerate, got %d", recRegen.Code)
	}

	reqAfter := httptest.NewRequest(http.MethodGet, "/", nil)
	reqAfter.RemoteAddr = "192.168.1.50:54321"
	reqAfter.AddCookie(cookie1)
	recAfter := httptest.NewRecorder()
	srv.HandleIndex(recAfter, reqAfter)
	if recAfter.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after token regeneration, got %d", recAfter.Code)
	}
}

func TestSecurity_ConcurrentRemoteWebSockets_NoFlapping(t *testing.T) {
	srv := New(Config{
		SessionToken: "pair-ws-token",
		PollInterval: 20 * time.Millisecond,
	})
	srv.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{Output: "ok", HerdrOnline: true}, nil
	}
	cookie := pairRemoteClient(t, srv, "pair-ws-token")

	listener := newMemoryListener()
	defer listener.Close()

	httpServer := &http.Server{Handler: srv.Routes()}
	go func() {
		_ = httpServer.Serve(listener)
	}()
	defer httpServer.Close()

	dialRemote := func(ip string, port int) *websocket.Conn {
		dialer := websocket.Dialer{
			NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				clientConn, serverConn := net.Pipe()
				listener.conns <- &pipeAddrConn{
					Conn:       serverConn,
					remoteAddr: &net.TCPAddr{IP: net.ParseIP(ip), Port: port},
				}
				return clientConn, nil
			},
		}
		h := http.Header{}
		h.Set("Cookie", cookie.Name+"="+cookie.Value)
		conn, _, err := dialer.Dial("ws://127.0.0.1:8085/ws", h)
		if err != nil {
			t.Fatalf("failed to dial remote WS: %v", err)
		}
		return conn
	}

	// 1. First client connects and receives status
	conn1 := dialRemote("192.168.1.50", 54321)
	defer conn1.Close()

	var p1 map[string]interface{}
	if err := conn1.ReadJSON(&p1); err != nil {
		t.Fatalf("conn1 failed to read initial JSON: %v", err)
	}
	if p1["output"] != "ok" {
		t.Fatalf("expected output 'ok', got %v", p1["output"])
	}
	if p1["pairing_url"] != nil || p1["qr_base64"] != nil {
		t.Fatal("remote WebSocket received pairing data")
	}

	time.Sleep(25 * time.Millisecond)
	if srv.hub.RemoteCount() != 1 {
		t.Fatalf("expected 1 remote WS client, got %d", srv.hub.RemoteCount())
	}

	// 2. Second remote WS connection (e.g. second tab, PWA, or reconnecting device) connects.
	// Must NOT evict the first client; both must receive stream concurrently without flapping.
	conn2 := dialRemote("192.168.1.50", 54322)
	defer conn2.Close()

	var p2 map[string]interface{}
	if err := conn2.ReadJSON(&p2); err != nil {
		t.Fatalf("conn2 failed to read initial JSON: %v", err)
	}
	if p2["output"] != "ok" {
		t.Fatalf("expected output 'ok', got %v", p2["output"])
	}

	time.Sleep(25 * time.Millisecond)
	if srv.hub.RemoteCount() != 2 {
		t.Fatalf("expected 2 concurrent remote WS clients, got %d", srv.hub.RemoteCount())
	}

	// 3. Ping frame handled cleanly by server read pump
	if err := conn1.WriteControl(websocket.PingMessage, []byte("test-ping"), time.Now().Add(time.Second)); err != nil {
		t.Fatalf("failed to write ping: %v", err)
	}

	// 4. Closing conn1 leaves conn2 running without disturbance
	_ = conn1.Close()
	time.Sleep(30 * time.Millisecond)
	if srv.hub.RemoteCount() != 1 {
		t.Fatalf("expected 1 remote WS client after closing conn1, got %d", srv.hub.RemoteCount())
	}

	// conn2 should still receive ticks
	if err := conn2.ReadJSON(&p2); err != nil {
		t.Fatalf("conn2 should remain functional after conn1 closes, got: %v", err)
	}

	// 5. Regenerating token via localhost explicitly revokes and disconnects all remote sessions
	reqRegen := httptest.NewRequest(http.MethodPost, "/api/token/regenerate", nil)
	reqRegen.RemoteAddr = "127.0.0.1:50000"
	recRegen := httptest.NewRecorder()
	srv.HandleRegenerateToken(recRegen, reqRegen)
	if recRegen.Code != http.StatusOK {
		t.Fatalf("expected 200 on token regenerate, got %d", recRegen.Code)
	}

	time.Sleep(30 * time.Millisecond)
	if srv.hub.RemoteCount() != 0 {
		t.Fatalf("expected 0 remote WS clients after token regenerate, got %d", srv.hub.RemoteCount())
	}

	cookie = pairRemoteClient(t, srv, srv.Token())
	expiring := dialRemote("192.168.1.50", 54323)
	defer expiring.Close()
	if err := expiring.ReadJSON(&p2); err != nil {
		t.Fatalf("expected initial status on the newly paired connection: %v", err)
	}
	srv.mu.Lock()
	srv.activeSessionEnd = time.Now().Add(-time.Second)
	srv.mu.Unlock()
	if err := expiring.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	for {
		if _, _, err := expiring.ReadMessage(); err != nil {
			if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
				t.Fatal("an expired session left its WebSocket open")
			}
			break
		}
	}
}

func TestRemoteSessionDeadlineAndRegistration(t *testing.T) {
	srv := New(Config{SessionToken: "fixture-pairing", SessionDays: 2})
	cookie := pairRemoteClient(t, srv, "fixture-pairing")
	if !cookie.Expires.Equal(srv.activeSessionEnd) {
		t.Fatal("browser and server deadlines differ")
	}
	requests := []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/status", nil),
		httptest.NewRequest(http.MethodGet, "/api/status", nil),
		httptest.NewRequest(http.MethodGet, "/api/status", nil),
	}
	requests[0].AddCookie(cookie)
	requests[1].Header.Set("Authorization", "Bearer "+cookie.Value)
	requests[2].Header.Set("X-Guaita-Token", cookie.Value)
	for _, req := range requests {
		req.RemoteAddr = "192.0.2.10:12345"
		if !srv.IsAuthorized(req) {
			t.Fatal("current paired credential was rejected")
		}
	}
	srv.activeSessionEnd = time.Now().Add(-time.Second)
	for _, req := range requests {
		if srv.IsAuthorized(req) {
			t.Fatal("expired credential remained valid")
		}
	}

	// Registration checks authorization again after the handshake.
	if err := srv.SetToken("next-pairing"); err != nil {
		t.Fatal(err)
	}
	next := pairRemoteClient(t, srv, "next-pairing")
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.AddCookie(next)
	if !srv.IsAuthorized(req) {
		t.Fatal("fresh credential was rejected before upgrade")
	}
	if err := srv.SetToken("replacement-pairing"); err != nil {
		t.Fatal(err)
	}
	if srv.registerWebSocket(nil, req, "192.0.2.10", "192.0.2.10", false) || srv.hub.Count() != 0 {
		t.Fatal("registration accepted a revoked credential")
	}
}

func TestRemotePairingSurvivesRestartAndRevocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	open := func() *config.ProfileStore {
		t.Helper()
		store, err := config.OpenProfileStore(path)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	store := open()
	first := New(Config{SessionToken: "fixture-pairing", SessionStore: store})
	cookie := pairRemoteClient(t, first, "fixture-pairing")
	state, err := os.ReadFile(path + ".session")
	if err != nil || bytes.Contains(state, []byte(cookie.Value)) || bytes.Contains(state, []byte("fixture-pairing")) {
		t.Fatal("pairing state must contain only a credential verifier and deadline")
	}
	if other, err := config.OpenProfileStore(path); err == nil {
		_ = other.Close()
		t.Fatal("two processes could own the same pairing profile")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store = open()
	restarted := New(Config{SessionToken: "new-startup-pairing", SessionStore: store, SessionDays: 30})
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.RemoteAddr = "192.0.2.10:12345"
	req.AddCookie(cookie)
	if !restarted.IsAuthorized(req) || !restarted.activeSessionEnd.Equal(cookie.Expires) {
		t.Fatal("restart discarded the paired device or extended its deadline")
	}
	if _, _, err := restarted.claimPairingToken("new-startup-pairing"); !errors.Is(err, errInvalidPairing) {
		t.Fatal("the restart QR could replace an active paired device")
	}
	restarted.activeSessionEnd = time.Now().Add(-time.Second)
	pairingURL, err := url.Parse(restarted.PairingURL())
	if err != nil {
		t.Fatal(err)
	}
	token := pairingURL.Query().Get("token")
	if token == "" || token == "new-startup-pairing" {
		t.Fatal("the dashboard kept the blocked startup QR after the restored session expired")
	}
	fresh := pairRemoteClient(t, restarted, token)
	if restarted.IsAuthorized(req) {
		t.Fatal("re-pairing restored the expired cookie")
	}
	req.Header.Set("Cookie", fresh.Name+"="+fresh.Value)
	if err := restarted.SetToken("rotated-pairing"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = open()
	t.Cleanup(func() { _ = store.Close() })
	if New(Config{SessionStore: store}).IsAuthorized(req) {
		t.Fatal("restart restored a revoked pairing")
	}
}

func TestSecurity_CSWSH_CrossOriginWebSocketBlocked(t *testing.T) {
	srv := New(Config{SessionToken: "pair-cswsh", PollInterval: 50 * time.Millisecond})

	// Cross-origin WebSocket upgrade request must be rejected by CheckOrigin
	reqEvil := httptest.NewRequest(http.MethodGet, "/ws", nil)
	reqEvil.Host = "localhost:8085"
	reqEvil.RemoteAddr = "127.0.0.1:55555"
	reqEvil.Header.Set("Origin", "https://evil-attacker.example")
	reqEvil.Header.Set("Connection", "Upgrade")
	reqEvil.Header.Set("Upgrade", "websocket")
	reqEvil.Header.Set("Sec-WebSocket-Version", "13")
	reqEvil.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")

	if srv.upgrader.CheckOrigin(reqEvil) {
		t.Fatalf("expected CheckOrigin to reject cross-origin WebSocket request")
	}

	recEvil := httptest.NewRecorder()
	srv.HandleWebSocket(recEvil, reqEvil)
	if recEvil.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for cross-origin WebSocket upgrade, got %d", recEvil.Code)
	}

	// Same-origin WebSocket request must pass CheckOrigin
	reqSame := httptest.NewRequest(http.MethodGet, "/ws", nil)
	reqSame.Host = "localhost:8085"
	reqSame.Header.Set("Origin", "http://localhost:8085")
	if !srv.upgrader.CheckOrigin(reqSame) {
		t.Errorf("expected CheckOrigin to allow same-origin WebSocket request")
	}
}

func TestSecurity_CSRFAndMethodEnforcement(t *testing.T) {
	actionCalled := false
	srv := New(Config{SessionToken: "csrf-token"})
	srv.actionSender = func(a string) error {
		actionCalled = true
		return nil
	}

	// 1. GET /action must be rejected (405)
	reqGet := httptest.NewRequest(http.MethodGet, "/action?action=approve", nil)
	reqGet.RemoteAddr = "127.0.0.1:12345"
	recGet := httptest.NewRecorder()
	srv.HandleAction(recGet, reqGet)
	if recGet.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 for GET /action, got %d", recGet.Code)
	}

	// 2. POST /action with cross-origin Origin header must be rejected (403)
	reqEvilOrigin := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader("action=approve"))
	reqEvilOrigin.Host = "localhost:8085"
	reqEvilOrigin.RemoteAddr = "127.0.0.1:12345"
	reqEvilOrigin.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqEvilOrigin.Header.Set("Origin", "https://evil.example")
	recEvilOrigin := httptest.NewRecorder()
	srv.HandleAction(recEvilOrigin, reqEvilOrigin)
	if recEvilOrigin.Code != http.StatusForbidden {
		t.Errorf("expected 403 for cross-origin POST /action, got %d", recEvilOrigin.Code)
	}

	// 3. POST /action with Sec-Fetch-Site: cross-site must be rejected (403)
	reqCrossSite := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader("action=approve"))
	reqCrossSite.Host = "localhost:8085"
	reqCrossSite.RemoteAddr = "127.0.0.1:12345"
	reqCrossSite.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqCrossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	recCrossSite := httptest.NewRecorder()
	srv.HandleAction(recCrossSite, reqCrossSite)
	if recCrossSite.Code != http.StatusForbidden {
		t.Errorf("expected 403 for Sec-Fetch-Site: cross-site, got %d", recCrossSite.Code)
	}

	// 4. GET /api/token/regenerate must be rejected (405)
	reqRegenGet := httptest.NewRequest(http.MethodGet, "/api/token/regenerate", nil)
	reqRegenGet.RemoteAddr = "127.0.0.1:12345"
	recRegenGet := httptest.NewRecorder()
	srv.HandleRegenerateToken(recRegenGet, reqRegenGet)
	if recRegenGet.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 for GET /api/token/regenerate, got %d", recRegenGet.Code)
	}

	if actionCalled {
		t.Fatalf("actionSender should never have been called by blocked CSRF/GET requests")
	}
}

func TestSecurity_RateLimitingBruteForce(t *testing.T) {
	srv := New(Config{SessionToken: "real-token"})

	for i := 0; i < maxAuthFailures; i++ {
		req := httptest.NewRequest(http.MethodGet, "/?token=wrong-guess", nil)
		req.RemoteAddr = "192.168.1.99:40000"
		rec := httptest.NewRecorder()
		srv.HandleIndex(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, rec.Code)
		}
	}

	// Next attempt from same IP must be rate-limited (429)
	reqBlocked := httptest.NewRequest(http.MethodGet, "/?token=real-token", nil)
	reqBlocked.RemoteAddr = "192.168.1.99:40001"
	recBlocked := httptest.NewRecorder()
	srv.HandleIndex(recBlocked, reqBlocked)
	if recBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests after %d failures, got %d", maxAuthFailures, recBlocked.Code)
	}
}

func TestSecurity_HeadersAndTemplateHardening(t *testing.T) {
	srv := New(Config{SessionToken: "hdr-token"})
	handler := srv.Routes()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:55555"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	expectedHeaders := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	}
	for k, want := range expectedHeaders {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("header %s = %q, want %q", k, got, want)
		}
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("expected Content-Security-Policy header to be set")
	}

	mobileHTML := RenderMobileHTML(7)
	if strings.Contains(mobileHTML, "localStorage.setItem('guaita_session_token'") {
		t.Errorf("mobile template must not store session token in localStorage")
	}
	if strings.Contains(mobileHTML, "/ws${tokenQuery}") {
		t.Errorf("mobile template must not pass token in WebSocket query string")
	}

	adminHTML := RenderAdminHTML(AdminPageData{SessionDays: 7})
	if strings.Contains(adminHTML, "onclick=\"disconnectClient") {
		t.Errorf("admin template must not use inline onclick string concatenation for client IDs")
	}
}

func TestSecurity_TelegramConfigEndpoint(t *testing.T) {
	disp := notify.NewDispatcher()
	cfgPath := t.TempDir() + "/config.json"
	srv := New(Config{SessionToken: "tg-sec", Dispatcher: disp, ConfigPath: cfgPath})
	t.Cleanup(func() {
		if srv.telegramNotifier != nil {
			srv.telegramNotifier.Close()
		}
	})

	// 1. Remote client cannot configure Telegram (403 Forbidden)
	reqRemote := httptest.NewRequest(http.MethodPost, "/api/telegram/config", strings.NewReader(`{"bot_token":"123:abc","chat_id":"999"}`))
	reqRemote.RemoteAddr = "192.168.1.50:12345"
	recRemote := httptest.NewRecorder()
	srv.HandleTelegramConfig(recRemote, reqRemote)
	if recRemote.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for remote Telegram config, got %d", recRemote.Code)
	}

	// 2. The local admin can read the state without receiving credentials.
	reqGet := httptest.NewRequest(http.MethodGet, "/api/telegram/config", nil)
	reqGet.RemoteAddr = "127.0.0.1:12345"
	recGet := httptest.NewRecorder()
	srv.HandleTelegramConfig(recGet, reqGet)
	if recGet.Code != http.StatusOK || !strings.Contains(recGet.Body.String(), `"configured":false`) {
		t.Fatalf("expected unconfigured settings status, got %d: %s", recGet.Code, recGet.Body.String())
	}

	// 3. Localhost POST enables Telegram without echoing bot_token in response
	reqOK := httptest.NewRequest(http.MethodPost, "/api/telegram/config", strings.NewReader(`{"bot_token":"123:secret","chat_id":"999"}`))
	reqOK.RemoteAddr = "127.0.0.1:12345"
	reqOK.Header.Set("Content-Type", "application/json")
	recOK := httptest.NewRecorder()
	srv.HandleTelegramConfig(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for localhost Telegram config, got %d", recOK.Code)
	}
	if strings.Contains(recOK.Body.String(), "123:secret") {
		t.Fatalf("response must never echo bot_token")
	}
	if disp.ChannelCount() != 1 {
		t.Fatalf("expected 1 channel in dispatcher, got %d", disp.ChannelCount())
	}

	// 4. Disable cleanly stops the poller and removes from dispatcher
	reqDisable := httptest.NewRequest(http.MethodPost, "/api/telegram/config", strings.NewReader(`{"disable":true}`))
	reqDisable.RemoteAddr = "127.0.0.1:12345"
	recDisable := httptest.NewRecorder()
	srv.HandleTelegramConfig(recDisable, reqDisable)
	if recDisable.Code != http.StatusOK {
		t.Fatalf("expected 200 for disabling Telegram, got %d", recDisable.Code)
	}
	if disp.ChannelCount() != 0 {
		t.Fatalf("expected 0 channels after disable, got %d", disp.ChannelCount())
	}
	saved, err := config.Load(cfgPath)
	if err != nil || !saved.TelegramDisabled || saved.TelegramBotToken != "123:secret" || saved.TelegramChatID != "999" {
		t.Fatal("disabling must preserve the configured credentials and persist the switch")
	}

	testReq := httptest.NewRequest(http.MethodPost, "/api/telegram/test", nil)
	testReq.RemoteAddr = "127.0.0.1:12345"
	testRec := httptest.NewRecorder()
	srv.HandleTelegramTest(testRec, testReq)
	if testRec.Code != http.StatusConflict {
		t.Fatalf("a disabled notifier must reject test sends, got %d", testRec.Code)
	}

	reqEnable := httptest.NewRequest(http.MethodPost, "/api/telegram/config", strings.NewReader(`{"enabled":true}`))
	reqEnable.RemoteAddr = "127.0.0.1:12345"
	recEnable := httptest.NewRecorder()
	srv.HandleTelegramConfig(recEnable, reqEnable)
	if recEnable.Code != http.StatusOK || disp.ChannelCount() != 1 {
		t.Fatalf("expected to enable saved credentials, got %d", recEnable.Code)
	}
	saved, err = config.Load(cfgPath)
	if err != nil || saved.TelegramDisabled {
		t.Fatal("enabling must persist the enabled setting")
	}
}

func TestSecurity_CloudflareTunnelDoesNotBypassLocalhostAuth(t *testing.T) {
	srv := New(Config{SessionToken: "cf-secret", PublicURL: "https://test.trycloudflare.com"})

	// Request arriving from local cloudflared (127.0.0.1) WITH CF-Connecting-IP must NOT get Admin access
	reqCF := httptest.NewRequest(http.MethodGet, "/", nil)
	reqCF.RemoteAddr = "127.0.0.1:44444"
	reqCF.Header.Set("CF-Connecting-IP", "203.0.113.50")
	recCF := httptest.NewRecorder()
	srv.HandleIndex(recCF, reqCF)

	if recCF.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for proxied Cloudflare request without token, got %d", recCF.Code)
	}

	// Admin endpoints must reject Cloudflare-proxied requests even from 127.0.0.1
	reqAdmin := httptest.NewRequest(http.MethodPost, "/api/token/regenerate", nil)
	reqAdmin.RemoteAddr = "127.0.0.1:44444"
	reqAdmin.Header.Set("CF-Connecting-IP", "203.0.113.50")
	recAdmin := httptest.NewRecorder()
	srv.HandleRegenerateToken(recAdmin, reqAdmin)

	if recAdmin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden on admin endpoint via Cloudflare Tunnel, got %d", recAdmin.Code)
	}
}

func TestSecurity_BanUnbanAndAuditLog(t *testing.T) {
	srv := New(Config{SessionToken: "ban-secret"})

	// Pair a remote client from 203.0.113.99 via Cloudflare header
	reqPair := httptest.NewRequest(http.MethodGet, "/?token=ban-secret", nil)
	reqPair.RemoteAddr = "127.0.0.1:50000"
	reqPair.Header.Set("CF-Connecting-IP", "203.0.113.99")
	reqPair.Header.Set("Cf-Ray", "test-ray-1")
	recPair := httptest.NewRecorder()
	srv.HandleIndex(recPair, reqPair)
	if recPair.Code != http.StatusOK {
		t.Fatalf("expected 200 on pairing, got %d", recPair.Code)
	}
	var sessionCookie *http.Cookie
	for _, c := range recPair.Result().Cookies() {
		if c.Name == "guaita_session" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatalf("expected session cookie")
	}

	// Ban 203.0.113.99 from localhost admin
	reqBan := httptest.NewRequest(http.MethodPost, "/api/clients/ban", strings.NewReader("ip=203.0.113.99"))
	reqBan.RemoteAddr = "127.0.0.1:50001"
	reqBan.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recBan := httptest.NewRecorder()
	srv.HandleBanClient(recBan, reqBan)
	if recBan.Code != http.StatusOK {
		t.Fatalf("expected 200 on ban, got %d", recBan.Code)
	}

	// Subsequent request from banned IP even with valid cookie must get 403 Forbidden
	reqAfterBan := httptest.NewRequest(http.MethodGet, "/", nil)
	reqAfterBan.RemoteAddr = "127.0.0.1:50002"
	reqAfterBan.Header.Set("CF-Connecting-IP", "203.0.113.99")
	reqAfterBan.Header.Set("Cf-Ray", "test-ray-2")
	reqAfterBan.AddCookie(sessionCookie)
	recAfterBan := httptest.NewRecorder()
	srv.HandleIndex(recAfterBan, reqAfterBan)
	if recAfterBan.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for banned IP, got %d", recAfterBan.Code)
	}

	// Verify audit log captured PAIR_SUCCESS, CLIENT_BAN, and BANNED_BLOCKED
	audit := srv.ListAudit()
	if len(audit) < 3 {
		t.Fatalf("expected at least 3 audit entries, got %d", len(audit))
	}

	// Unban IP
	reqUnban := httptest.NewRequest(http.MethodPost, "/api/clients/unban", strings.NewReader("ip=203.0.113.99"))
	reqUnban.RemoteAddr = "127.0.0.1:50001"
	reqUnban.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recUnban := httptest.NewRecorder()
	srv.HandleUnbanClient(recUnban, reqUnban)
	if recUnban.Code != http.StatusOK {
		t.Fatalf("expected 200 on unban, got %d", recUnban.Code)
	}
	if srv.IsBanned("203.0.113.99") {
		t.Errorf("expected IP to be unbanned")
	}
}

func TestSecurity_DNSRebindingHostValidation(t *testing.T) {
	srv := New(Config{
		SessionToken: "host-secret",
		LocalIP:      "192.168.1.40",
		PublicURL:    "https://guaita.example.com",
	})
	handler := srv.Routes()

	// Untrusted Host (DNS Rebinding) must be rejected even from 127.0.0.1
	reqEvil := httptest.NewRequest(http.MethodGet, "/", nil)
	reqEvil.RemoteAddr = "127.0.0.1:50000"
	reqEvil.Host = "evil-rebind.example:8085"
	recEvil := httptest.NewRecorder()
	handler.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for untrusted Host, got %d", recEvil.Code)
	}

	// Localhost must be allowed
	reqLocal := httptest.NewRequest(http.MethodGet, "/", nil)
	reqLocal.RemoteAddr = "127.0.0.1:50000"
	reqLocal.Host = "localhost:8085"
	recLocal := httptest.NewRecorder()
	handler.ServeHTTP(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for localhost, got %d", recLocal.Code)
	}

	// PublicURL host via 127.0.0.1 WITHOUT proxy headers must NOT get admin access
	reqTunnel := httptest.NewRequest(http.MethodGet, "/", nil)
	reqTunnel.RemoteAddr = "127.0.0.1:50000"
	reqTunnel.Host = "guaita.example.com"
	recTunnel := httptest.NewRecorder()
	handler.ServeHTTP(recTunnel, reqTunnel)
	if recTunnel.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for public tunnel host without token, got %d", recTunnel.Code)
	}
}

func TestActionMultilineComposition(t *testing.T) {
	var pane, message string
	srv := New(Config{SessionToken: "multiline-test"})
	srv.actionPaneSender = func(p, m string) error {
		pane, message = p, m
		return nil
	}
	form := url.Values{
		"action": {"  first\r\n\r\n\tsecond\x03\x1b\rthird\n"}, "pane_id": {"w1:p2"}, "multiline": {"1"},
	}
	req := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(form.Encode()))
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.HandleAction(rec, req)
	if rec.Code != http.StatusOK || pane != "w1:p2" || message != "  first\n\n\tsecond\nthird\n" {
		t.Fatalf("got status %d, pane %q and message %q", rec.Code, pane, message)
	}
}

func TestSessionMutationsRequireAuthorizedSameOriginPOST(t *testing.T) {
	srv := New(Config{SessionToken: "pairing-test", LocalIP: "192.0.2.1"})
	handler := srv.Routes()
	for _, path := range []string{"/api/panes/create", "/api/panes/close"} {
		for _, tc := range []struct {
			method, remote, origin string
			want                   int
		}{
			{http.MethodGet, "127.0.0.1:50000", "", http.StatusMethodNotAllowed},
			{http.MethodPost, "192.0.2.2:50000", "", http.StatusUnauthorized},
			{http.MethodPost, "127.0.0.1:50000", "http://outside.test", http.StatusForbidden},
		} {
			req := httptest.NewRequest(tc.method, "http://localhost:8085"+path, nil)
			if !IsLoopback(tc.remote) {
				req.Host = "192.0.2.1:8085"
			}
			req.RemoteAddr = tc.remote
			req.Header.Set("Origin", tc.origin)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Errorf("%s %s from %s with origin %q: got %d, want %d", tc.method, path, tc.remote, tc.origin, rec.Code, tc.want)
			}
		}
	}
}

func TestSecurity_ActionSanitizationAndCSPNonce(t *testing.T) {
	var sentAction string
	srv := New(Config{SessionToken: "csp-secret"})
	srv.actionSender = func(a string) error {
		sentAction = a
		return nil
	}

	// Control characters (\x03, \x1b, \n) must be stripped
	reqCtrl := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader("action=hello\x03\x1b\nworld"))
	reqCtrl.RemoteAddr = "127.0.0.1:50000"
	reqCtrl.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recCtrl := httptest.NewRecorder()
	srv.HandleAction(recCtrl, reqCtrl)
	if recCtrl.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", recCtrl.Code)
	}
	if sentAction != "helloworld" {
		t.Errorf("expected control chars stripped to 'helloworld', got %q", sentAction)
	}

	// Oversized action (>4096 bytes) must be rejected with 400 Bad Request
	big := strings.Repeat("a", 5000)
	reqBig := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader("action="+big))
	reqBig.RemoteAddr = "127.0.0.1:50000"
	reqBig.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recBig := httptest.NewRecorder()
	srv.HandleAction(recBig, reqBig)
	if recBig.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for oversized action, got %d", recBig.Code)
	}

	// HandleIndex must set a per-request CSP script nonce and Secure cookie under X-Forwarded-Proto: https
	reqPair := httptest.NewRequest(http.MethodGet, "/?token=csp-secret", nil)
	reqPair.RemoteAddr = "127.0.0.1:50001"
	reqPair.Header.Set("X-Forwarded-Proto", "https")
	recPair := httptest.NewRecorder()
	srv.HandleIndex(recPair, reqPair)
	if recPair.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on pairing, got %d", recPair.Code)
	}
	csp := recPair.Header().Get("Content-Security-Policy")
	if strings.Contains(csp, "'unsafe-inline'") && strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Errorf("expected script-src without unsafe-inline, got %s", csp)
	}
	if !strings.Contains(csp, "'nonce-") {
		t.Errorf("expected CSP nonce in header, got %s", csp)
	}
	var pairedCookie *http.Cookie
	for _, c := range recPair.Result().Cookies() {
		if c.Name == "guaita_session" {
			pairedCookie = c
		}
	}
	if pairedCookie == nil || !pairedCookie.Secure {
		t.Errorf("expected Secure cookie when X-Forwarded-Proto is https")
	}
}

func TestSecurity_LocalhostAdminToken(t *testing.T) {
	srv := New(Config{
		SessionToken: "pair-secret",
		AdminToken:   "admin-secret-123",
	})

	// Direct localhost without admin_token must be rejected with 401
	reqNoAuth := httptest.NewRequest(http.MethodGet, "/", nil)
	reqNoAuth.RemoteAddr = "127.0.0.1:50000"
	recNoAuth := httptest.NewRecorder()
	srv.HandleIndex(recNoAuth, reqNoAuth)
	if recNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized without admin_token, got %d", recNoAuth.Code)
	}

	// Admin API endpoint without admin cookie/header must be rejected with 403
	reqAPINoAuth := httptest.NewRequest(http.MethodPost, "/api/token/regenerate", nil)
	reqAPINoAuth.RemoteAddr = "127.0.0.1:50000"
	recAPINoAuth := httptest.NewRecorder()
	srv.HandleRegenerateToken(recAPINoAuth, reqAPINoAuth)
	if recAPINoAuth.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden on admin API without admin auth, got %d", recAPINoAuth.Code)
	}

	// Localhost with valid ?admin_token= must succeed and install guaita_admin HttpOnly cookie
	reqAuth := httptest.NewRequest(http.MethodGet, "/?admin_token=admin-secret-123", nil)
	reqAuth.RemoteAddr = "127.0.0.1:50000"
	recAuth := httptest.NewRecorder()
	srv.HandleIndex(recAuth, reqAuth)
	if recAuth.Code != http.StatusOK {
		t.Fatalf("expected 200 OK with valid admin_token, got %d", recAuth.Code)
	}
	var adminCookie *http.Cookie
	for _, c := range recAuth.Result().Cookies() {
		if c.Name == "guaita_admin" {
			adminCookie = c
		}
	}
	if adminCookie == nil || !adminCookie.HttpOnly {
		t.Fatalf("expected HttpOnly guaita_admin cookie")
	}

	// Subsequent admin API call with guaita_admin cookie must succeed
	reqAPIWithCookie := httptest.NewRequest(http.MethodPost, "/api/token/regenerate", nil)
	reqAPIWithCookie.RemoteAddr = "127.0.0.1:50000"
	reqAPIWithCookie.AddCookie(adminCookie)
	recAPIWithCookie := httptest.NewRecorder()
	srv.HandleRegenerateToken(recAPIWithCookie, reqAPIWithCookie)
	if recAPIWithCookie.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on admin API with guaita_admin cookie, got %d", recAPIWithCookie.Code)
	}
}

func TestRemoteTelegramPreferenceIsLimitedToPairedSession(t *testing.T) {
	path := t.TempDir() + "/config.json"
	if err := config.Save(path, config.AppConfig{TelegramBotToken: "123:remote-test", TelegramChatID: "321"}); err != nil {
		t.Fatal(err)
	}
	dispatcher := notify.NewDispatcher()
	srv := New(Config{
		SessionToken: "pair-secret", TelegramToken: "123:remote-test", TelegramChatID: "321",
		ConfigPath: path, Dispatcher: dispatcher,
	})
	t.Cleanup(func() {
		if srv.telegramNotifier != nil {
			srv.telegramNotifier.Close()
		}
	})
	session, _, err := srv.claimPairingToken("pair-secret")
	if err != nil {
		t.Fatal("could not pair remote session")
	}
	handler := srv.Routes()
	request := func(method, endpoint, cookie, origin, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://localhost:8085"+endpoint, strings.NewReader(body))
		req.RemoteAddr = "192.168.1.52:44444"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "guaita_session", Value: cookie})
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}

	const endpoint = "/api/telegram/preference"
	if res := request(http.MethodGet, endpoint, "", "", ""); res.Code != http.StatusUnauthorized {
		t.Fatalf("unpaired status = %d", res.Code)
	}
	if res := request(http.MethodPost, endpoint, session, "https://other.example", `{"enabled":true}`); res.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status = %d", res.Code)
	}
	if res := request(http.MethodPost, endpoint, session, "", `{"enabled":true,"bot_token":"replacement"}`); res.Code != http.StatusBadRequest {
		t.Fatalf("credential mutation status = %d", res.Code)
	}
	for _, enabled := range []bool{true, false} {
		body := `{"enabled":false}`
		if enabled {
			body = `{"enabled":true}`
		}
		res := request(http.MethodPost, endpoint, session, "http://localhost:8085", body)
		var preference telegramPreference
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &preference) != nil ||
			preference.Active != enabled || !preference.Configured || strings.Contains(res.Body.String(), "123:remote-test") {
			t.Fatalf("unexpected remote preference response %d: %s", res.Code, res.Body.String())
		}
	}
	if res := request(http.MethodGet, "/api/telegram/config", session, "", ""); res.Code != http.StatusForbidden {
		t.Fatalf("admin configuration status = %d", res.Code)
	}
	if res := request(http.MethodPost, "/api/telegram/test", session, "", ""); res.Code != http.StatusForbidden {
		t.Fatalf("admin test status = %d", res.Code)
	}
	settings, err := config.Load(path)
	if err != nil || !settings.TelegramDisabled || settings.TelegramBotToken != "123:remote-test" ||
		settings.TelegramChatID != "321" || dispatcher.ChannelCount() != 0 {
		t.Fatal("remote switch must disable delivery and preserve credentials")
	}
}
