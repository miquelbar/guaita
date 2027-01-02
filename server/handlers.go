package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"guaita/config"
	"guaita/herdr"
	"guaita/managed"
	"guaita/notify"
	"guaita/request"
)

const (
	maxBodyBytes       = 64 * 1024
	maxActionBytes     = 4096
	maxMessageBytes    = 120 * 1024               // Leave room below the Linux single-argument limit for agent prompts.
	maxActionFormBytes = 3*maxMessageBytes + 4096 // URL encoding plus form fields.
	maxAuthFailures    = 10
	authFailureWindow  = 1 * time.Minute
	authBlockDuration  = 5 * time.Minute
)

// Config specifies runtime parameters for the server.
type Config struct {
	Core            *herdr.Core
	HistoryLinks    map[string]string
	Backend         string
	Version         string
	SessionToken    string
	AdminToken      string
	SessionDays     int
	PollInterval    time.Duration
	LocalIP         string
	Port            string
	PublicURL       string
	TrustProxy      bool
	TLSEnabled      bool
	Dispatcher      *notify.Dispatcher
	WebPushStore    *notify.WebPushStore
	TelegramToken   string
	TelegramChatID  string
	NtfyTopic       string
	NtfyServer      string
	TelegramEnabled bool
	ConfigPath      string
	SessionStore    *config.ProfileStore
	RequestSources  []string
	AttachLive      map[string]bool
	ChatProviders   map[string]request.ChatProvider
}

type authFailureRecord struct {
	count        int
	windowStart  time.Time
	blockedUntil time.Time
}

type authRateLimiter struct {
	mu       sync.Mutex
	failures map[string]*authFailureRecord
}

func newAuthRateLimiter() *authRateLimiter {
	return &authRateLimiter{
		failures: make(map[string]*authFailureRecord),
	}
}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return strings.TrimPrefix(strings.TrimSuffix(remoteAddr, "]"), "[")
	}
	return strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
}

func (l *authRateLimiter) isBlocked(remoteAddr string) bool {
	ip := clientIP(remoteAddr)
	l.mu.Lock()
	defer l.mu.Unlock()

	rec, ok := l.failures[ip]
	if !ok {
		return false
	}
	now := time.Now()
	if !rec.blockedUntil.IsZero() && now.Before(rec.blockedUntil) {
		return true
	}
	if !rec.blockedUntil.IsZero() && now.After(rec.blockedUntil) {
		delete(l.failures, ip)
	}
	return false
}

func (l *authRateLimiter) recordFailure(remoteAddr string) {
	ip := clientIP(remoteAddr)
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	rec, ok := l.failures[ip]
	if !ok || now.Sub(rec.windowStart) > authFailureWindow {
		l.failures[ip] = &authFailureRecord{
			count:       1,
			windowStart: now,
		}
		return
	}
	rec.count++
	if rec.count >= maxAuthFailures {
		rec.blockedUntil = now.Add(authBlockDuration)
	}
}

func (l *authRateLimiter) reset(remoteAddr string) {
	ip := clientIP(remoteAddr)
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
}

func constantTimeEqual(a, b string) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func generateRandomHex(numBytes int) string {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("Fatal error generating cryptographic bytes: %v", err)
	}
	return hex.EncodeToString(b)
}

const maxAuditEntries = 200

var errApprovalConsumed = errors.New("approval request has already been handled")
var errInvalidPairing = errors.New("pairing token is invalid or already claimed")

// AuditEntry records a security or remote-control event for the localhost admin.
type AuditEntry struct {
	Timestamp time.Time `json:"timestamp"`
	IP        string    `json:"ip"`
	Event     string    `json:"event"`
	Detail    string    `json:"detail"`
}

// Server provides HTTP and WebSocket handlers for Guaita.
type Server struct {
	voiceBusy             atomic.Bool
	attachmentBusy        atomic.Bool
	messageSender         func(context.Context, herdr.AgentStatus, string) error
	paneSending           map[string]bool
	voiceStreaming        atomic.Bool
	mu                    sync.RWMutex
	cfg                   Config
	pairingClaimed        bool
	activeVerifier        string
	activeSessionEnd      time.Time
	activeAdminCookie     string
	mobilePane            string
	adminPane             string
	adminAuto, mobileAuto bool
	telegramNotifier      *notify.TelegramNotifier
	bannedIPs             map[string]time.Time
	auditLog              []AuditEntry
	hub                   *Hub
	limiter               *authRateLimiter
	upgrader              websocket.Upgrader
	statusProvider        func() (herdr.AgentStatus, error)
	actionSender          func(string) error
	actionPaneSender      func(string, string) error
	interactionSender     func(string, string, string, bool, herdr.AgentStatus) error
	activityReader        herdr.ActivityReader
	historyReader         herdr.HistoryReader
	archives              transcriptRegistry
	promptMu              sync.Mutex
	dashboard             dashboardObservation
	prompts               map[string]observedPrompt
	telegramActionMu      sync.Mutex
	requests              *request.Store
	nextAttach            map[[2]string]time.Time
	attached              map[[2]string]bool
	linking               map[[2]string]bool
	views                 map[viewKey]paneView
	chatMu                sync.Mutex
	chats                 map[string]*linkedChat
	notificationMu        sync.Mutex
	terminalEvents        []notify.NotificationEvent
	requestEvents         []notify.NotificationEvent
}

// New creates and configures a new Server instance.
func New(cfg Config) *Server {
	if cfg.SessionDays <= 0 {
		cfg.SessionDays = 7
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 1500 * time.Millisecond
	}
	if cfg.LocalIP == "" {
		cfg.LocalIP = "127.0.0.1"
	}
	if cfg.Port == "" {
		cfg.Port = "8085"
	}
	if cfg.NtfyServer == "" {
		cfg.NtfyServer = "https://ntfy.sh"
	}

	var adminCookie string
	if cfg.AdminToken != "" {
		adminCookie = generateRandomHex(32)
	}

	s := &Server{
		messageSender:     herdr.SendObservedMessage,
		cfg:               cfg,
		activeAdminCookie: adminCookie,
		bannedIPs:         make(map[string]time.Time),
		auditLog:          make([]AuditEntry, 0, maxAuditEntries),
		hub:               NewHub(),
		limiter:           newAuthRateLimiter(),
	}
	if len(cfg.RequestSources) > 0 || len(cfg.ChatProviders) > 0 {
		s.requests = request.NewStore(cfg.RequestSources, s.updateRequestNotifications)
		if cfg.SessionStore != nil {
			if err := s.requests.RestoreDeliveries(cfg.SessionStore); err != nil {
				log.Print("Send history unavailable. Linked chat sending is disabled.")
			}
		}
	}
	session, err := cfg.SessionStore.LoadSession()
	if err != nil {
		log.Print("Pairing state could not be restored. Pair the device again.")
	} else if session.Verifier != "" && time.Now().Before(session.Expires) {
		s.activeVerifier = session.Verifier
		s.activeSessionEnd = session.Expires
		s.pairingClaimed = true
	}
	s.upgrader = websocket.Upgrader{
		CheckOrigin: s.checkSameOrigin,
	}
	if cfg.TelegramEnabled && cfg.TelegramToken != "" && cfg.TelegramChatID != "" {
		s.enableTelegramLocked()
	}
	return s
}

func extractHostname(hostPort string) string {
	hostPort = strings.TrimSpace(hostPort)
	if hostPort == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(hostPort); err == nil {
		return strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	}
	return strings.TrimPrefix(strings.TrimSuffix(hostPort, "]"), "[")
}

func (s *Server) isAllowedHost(host string) bool {
	if pub := s.PublicURL(); pub != "" {
		if u, err := url.Parse(pub); err == nil && u.Host != "" && strings.EqualFold(host, u.Host) {
			return true
		}
	}
	return false
}

// isAllowedRequestHost mitigates DNS Rebinding attacks against localhost by
// ensuring the HTTP Host header matches an expected local or configured public host.
func (s *Server) isAllowedRequestHost(r *http.Request) bool {
	hostname := extractHostname(r.Host)
	if hostname == "" {
		return false
	}
	if strings.EqualFold(hostname, "localhost") || hostname == "127.0.0.1" || hostname == "::1" {
		return true
	}
	s.mu.RLock()
	localIP := s.cfg.LocalIP
	pubURL := s.cfg.PublicURL
	s.mu.RUnlock()

	if localIP != "" && strings.EqualFold(hostname, localIP) {
		return true
	}
	if pubURL != "" {
		if u, err := url.Parse(pubURL); err == nil && u.Hostname() != "" && strings.EqualFold(hostname, u.Hostname()) {
			return true
		}
	}
	return false
}

func (s *Server) hostValidationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.isAllowedRequestHost(r) {
			http.Error(w, "Forbidden: Untrusted Host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) checkSameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host) || s.isAllowedHost(u.Host)
}

func (s *Server) isSameOriginRequest(r *http.Request) bool {
	if sfs := r.Header.Get("Sec-Fetch-Site"); sfs != "" {
		if sfs != "same-origin" && sfs != "none" {
			return false
		}
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || (!strings.EqualFold(u.Host, r.Host) && !s.isAllowedHost(u.Host)) {
			return false
		}
	} else if ref := r.Header.Get("Referer"); ref != "" {
		u, err := url.Parse(ref)
		if err != nil || (!strings.EqualFold(u.Host, r.Host) && !s.isAllowedHost(u.Host)) {
			return false
		}
	}
	return true
}

func setCSPWithNonce(w http.ResponseWriter, nonce string) {
	if nonce != "" {
		w.Header().Set("Content-Security-Policy", fmt.Sprintf("default-src 'self'; script-src 'self' 'nonce-%s'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; media-src blob:; connect-src 'self' ws: wss:; frame-ancestors 'none'", nonce))
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' ws: wss:; frame-ancestors 'none'")
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		setCSPWithNonce(w, "")
		next.ServeHTTP(w, r)
	})
}

// Routes returns the configured HTTP mux wrapped with Host validation and security headers.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.HandleIndex)
	mux.HandleFunc("/admin", s.HandleAdmin)
	mux.HandleFunc("/admin/{$}", s.HandleAdmin)
	mux.HandleFunc("/ws", s.HandleWebSocket)
	mux.HandleFunc("/api/status", s.HandleStatus)
	mux.HandleFunc("GET /chat", s.chatPage)
	for _, method := range []string{"GET", "POST"} {
		mux.HandleFunc(method+" /api/chats", s.chatsAPI)
		mux.HandleFunc(method+" /api/chats/{key}", s.chatAPI)
	}
	mux.HandleFunc("GET /requests", s.handleRequestsPage)
	mux.HandleFunc("GET /api/requests", s.handleRequests)
	mux.HandleFunc("POST /api/requests/{id}/reply", s.handleRequestReply)
	mux.HandleFunc("GET /api/activity/file/{id}", s.handleProjectFile)
	mux.HandleFunc("GET /api/activity/image/{session}/{image}", s.HandleActivityImage)
	mux.HandleFunc("/api/terminal", s.HandleTerminal)
	mux.HandleFunc("/api/voice", s.handleVoice)
	mux.HandleFunc("GET /api/voice/stream", s.handleVoiceStream)
	mux.HandleFunc("GET /api/voice/pcm.js", s.handleVoiceProcessor)
	mux.HandleFunc("GET /api/chat/files", s.handleAttachments)
	mux.HandleFunc("/action", s.HandleAction)
	mux.HandleFunc("/manifest.json", s.HandleManifest)
	mux.HandleFunc("/sw.js", s.HandleServiceWorker)
	mux.HandleFunc("/api/webpush/subscribe", s.HandleWebPushSubscribe)
	mux.HandleFunc("/api/clients/disconnect", s.HandleDisconnectClient)
	mux.HandleFunc("/api/clients/ban", s.HandleBanClient)
	mux.HandleFunc("/api/clients/unban", s.HandleUnbanClient)
	mux.HandleFunc("/api/token/regenerate", s.HandleRegenerateToken)
	mux.HandleFunc("/api/telegram/config", s.HandleTelegramConfig)
	mux.HandleFunc("/api/telegram/preference", s.HandleTelegramPreference)
	mux.HandleFunc("/api/telegram/test", s.HandleTelegramTest)
	mux.HandleFunc("/api/panes/select", s.HandleSelectPane)
	mux.HandleFunc("/api/panes/create", s.HandleCreatePane)
	mux.HandleFunc("/api/panes/close", s.HandleClosePane)
	mux.HandleFunc("/api/agents", s.HandleAgentTools)
	mux.HandleFunc("/api/panes/permissions", s.handlePermissions)
	return securityHeadersMiddleware(s.hostValidationMiddleware(mux))
}

// Token returns the current session token thread-safely.
func (s *Server) Token() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.SessionToken
}

// SetToken updates the pairing token thread-safely and resets any active remote session.
func (s *Server) SetToken(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.revokeRemoteSessionLocked(); err != nil {
		return err
	}
	s.cfg.SessionToken = token
	s.pairingClaimed = false
	return nil
}

func (s *Server) revokeRemoteSessionLocked() error {
	if err := s.cfg.SessionStore.SaveSession(config.RemoteSession{}); err != nil {
		return err
	}
	s.clearRemoteSessionLocked()
	return nil
}

func (s *Server) clearRemoteSessionLocked() {
	s.activeVerifier = ""
	s.mobilePane = ""
	s.mobileAuto = false
	for key := range s.views {
		if !key.admin {
			delete(s.views, key)
		}
	}
	s.activeSessionEnd = time.Time{}
	s.hub.DisconnectRemote()
}

func (s *Server) scheme() string {
	if s.cfg.TLSEnabled {
		return "https"
	}
	return "http"
}

// SetPublicURL updates the external tunnel/proxy base URL thread-safely.
func (s *Server) SetPublicURL(rawURL string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.PublicURL = strings.TrimSuffix(strings.TrimSpace(rawURL), "/")
}

// PublicURL returns the configured external URL, if any.
func (s *Server) PublicURL() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.PublicURL
}

// PairingURL returns the current one-time pairing URL, rotating it after session expiry.
func (s *Server) PairingURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.SessionToken != "" && s.activeVerifier != "" && !time.Now().Before(s.activeSessionEnd) {
		s.cfg.SessionToken = generateRandomHex(16)
		s.pairingClaimed = false
		s.clearRemoteSessionLocked()
	}
	if s.cfg.PublicURL != "" {
		return fmt.Sprintf("%s/?token=%s", s.cfg.PublicURL, s.cfg.SessionToken)
	}
	return fmt.Sprintf("%s://%s/?token=%s", s.scheme(), net.JoinHostPort(s.cfg.LocalIP, s.cfg.Port), s.cfg.SessionToken)
}

// BaseURL constructs the base URL without any authentication token.
func (s *Server) BaseURL() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cfg.PublicURL != "" {
		return s.cfg.PublicURL + "/"
	}
	return fmt.Sprintf("%s://%s/", s.scheme(), net.JoinHostPort(s.cfg.LocalIP, s.cfg.Port))
}

// isLoopbackDirect returns true only for direct loopback connections without reverse-proxy headers
// and not targeting the configured public tunnel host.
func (s *Server) isLoopbackDirect(r *http.Request) bool {
	if !IsLoopback(r.RemoteAddr) {
		return false
	}
	proxyHeaders := []string{
		"CF-Connecting-IP",
		"Cf-Ray",
		"X-Forwarded-For",
		"X-Forwarded-Host",
		"X-Forwarded-Proto",
		"Forwarded",
		"Via",
	}
	for _, h := range proxyHeaders {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	if pub := s.PublicURL(); pub != "" {
		if u, err := url.Parse(pub); err == nil && u.Hostname() != "" {
			if strings.EqualFold(extractHostname(r.Host), u.Hostname()) {
				return false
			}
		}
	}
	return true
}

// isLocalAdmin verifies direct loopback access and, when AdminToken is configured,
// requires a valid guaita_admin session cookie or admin token header.
func (s *Server) isLocalAdmin(r *http.Request) bool {
	if !s.isLoopbackDirect(r) {
		return false
	}
	s.mu.RLock()
	adminToken := s.cfg.AdminToken
	adminCookie := s.activeAdminCookie
	s.mu.RUnlock()

	if adminToken == "" {
		return true
	}
	if cookie, err := r.Cookie("guaita_admin"); err == nil && constantTimeEqual(cookie.Value, adminCookie) {
		return true
	}
	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		if constantTimeEqual(strings.TrimPrefix(authHeader, "Bearer "), adminToken) {
			return true
		}
	}
	if constantTimeEqual(r.Header.Get("X-Guaita-Admin-Token"), adminToken) {
		return true
	}
	return false
}

func (s *Server) effectiveRemoteIP(r *http.Request) string {
	if IsLoopback(r.RemoteAddr) {
		s.mu.RLock()
		hasPub := s.cfg.PublicURL != ""
		trustProxy := s.cfg.TrustProxy
		s.mu.RUnlock()

		isCloudflare := r.Header.Get("Cf-Ray") != "" || hasPub || trustProxy
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" && isCloudflare {
			if parsed := net.ParseIP(cfIP); parsed != nil {
				return parsed.String()
			}
		}
		if hasPub || trustProxy {
			if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
				candidate := xff
				if idx := strings.Index(xff, ","); idx != -1 {
					candidate = strings.TrimSpace(xff[:idx])
				}
				if parsed := net.ParseIP(candidate); parsed != nil {
					return parsed.String()
				}
			}
		}
	}
	return clientIP(r.RemoteAddr)
}

// RecordAudit appends an entry to the bounded security audit log.
func (s *Server) RecordAudit(ip, event, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := AuditEntry{
		Timestamp: time.Now(),
		IP:        ip,
		Event:     event,
		Detail:    detail,
	}
	if len(s.auditLog) >= maxAuditEntries {
		copy(s.auditLog, s.auditLog[1:])
		s.auditLog[len(s.auditLog)-1] = entry
	} else {
		s.auditLog = append(s.auditLog, entry)
	}
}

// ListAudit returns a snapshot of the audit log (newest first).
func (s *Server) ListAudit() []AuditEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make([]AuditEntry, len(s.auditLog))
	for i := range s.auditLog {
		res[len(s.auditLog)-1-i] = s.auditLog[i]
	}
	return res
}

// BanIP bans an IP address and revokes the single shared remote credential.
func (s *Server) BanIP(ip string) error {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return nil
	}
	s.mu.Lock()
	if err := s.revokeRemoteSessionLocked(); err != nil {
		s.mu.Unlock()
		return err
	}
	s.bannedIPs[ip] = time.Now()
	s.mu.Unlock()
	s.RecordAudit(ip, "CLIENT_BAN", "IP banned by localhost admin")
	return nil
}

// UnbanIP removes an IP address from the ban list.
func (s *Server) UnbanIP(ip string) {
	ip = strings.TrimSpace(ip)
	s.mu.Lock()
	_, existed := s.bannedIPs[ip]
	delete(s.bannedIPs, ip)
	s.mu.Unlock()
	if existed {
		s.RecordAudit(ip, "CLIENT_UNBAN", "IP unbanned by localhost admin")
	}
}

// IsBanned checks if an IP address is currently banned.
func (s *Server) IsBanned(ip string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, banned := s.bannedIPs[ip]
	return banned
}

// ListBannedIPs returns all currently banned IP addresses.
func (s *Server) ListBannedIPs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make([]string, 0, len(s.bannedIPs))
	for ip := range s.bannedIPs {
		res = append(res, ip)
	}
	return res
}

// IsLoopback checks whether the connection originates from the local machine.
func IsLoopback(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	ip := net.ParseIP(host)
	if ip != nil {
		return ip.IsLoopback()
	}
	return host == "localhost"
}

// IsAuthorized verifies whether a request is from direct localhost or carries the single active remote session cookie/bearer.
func (s *Server) IsAuthorized(r *http.Request) bool {
	if s.isLocalAdmin(r) {
		return true
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.remoteSessionValidLocked(r)
}

func (s *Server) remoteSessionValidLocked(r *http.Request) bool {
	if s.activeVerifier == "" || !time.Now().Before(s.activeSessionEnd) {
		return false
	}
	valid := func(credential string) bool {
		return credential != "" && constantTimeEqual(sessionVerifier(credential), s.activeVerifier)
	}
	if cookie, err := r.Cookie("guaita_session"); err == nil && valid(cookie.Value) {
		return true
	}
	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		if valid(strings.TrimPrefix(authHeader, "Bearer ")) {
			return true
		}
	}
	return valid(r.Header.Get("X-Guaita-Token"))
}

func sessionVerifier(credential string) string {
	digest := sha256.Sum256([]byte(credential))
	return hex.EncodeToString(digest[:])
}

// claimPairingToken atomically exchanges the one-time pairing token for a unique session ID.
func (s *Server) claimPairingToken(provided string) (string, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pairingClaimed || !constantTimeEqual(provided, s.cfg.SessionToken) {
		return "", time.Time{}, errInvalidPairing
	}

	credential := generateRandomHex(32)
	session := config.RemoteSession{
		Verifier: sessionVerifier(credential),
		Expires:  time.Now().UTC().AddDate(0, 0, s.cfg.SessionDays).Truncate(time.Second),
	}
	if err := s.cfg.SessionStore.SaveSession(session); err != nil {
		return "", time.Time{}, err
	}
	s.pairingClaimed = true
	s.activeVerifier = session.Verifier
	s.activeSessionEnd = session.Expires
	return credential, session.Expires, nil
}

func (s *Server) checkRemoteAuth(w http.ResponseWriter, r *http.Request) bool {
	if s.isLocalAdmin(r) {
		return true
	}
	ip := s.effectiveRemoteIP(r)
	if s.IsBanned(ip) {
		s.RecordAudit(ip, "BANNED_BLOCKED", r.URL.Path)
		http.Error(w, "Forbidden: IP banned", http.StatusForbidden)
		return false
	}
	if s.limiter.isBlocked(ip) {
		s.RecordAudit(ip, "RATE_LIMITED", r.URL.Path)
		http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
		return false
	}
	if s.IsAuthorized(r) {
		s.limiter.reset(ip)
		return true
	}
	s.limiter.recordFailure(ip)
	s.RecordAudit(ip, "AUTH_FAILED", r.URL.Path)
	http.Error(w, "Unauthorized", http.StatusUnauthorized)
	return false
}

// HandleAdmin serves the control center only to authenticated direct loopback clients.
func (s *Server) HandleAdmin(w http.ResponseWriter, r *http.Request) {
	if !s.isLoopbackDirect(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	nonce := generateRandomHex(16)
	if !s.isLocalAdmin(r) {
		s.mu.RLock()
		adminToken := s.cfg.AdminToken
		adminCookie := s.activeAdminCookie
		s.mu.RUnlock()

		provided := r.URL.Query().Get("admin_token")
		if !constantTimeEqual(provided, adminToken) {
			s.RecordAudit("127.0.0.1", "ADMIN_AUTH_FAILED", "Missing or invalid admin_token on localhost")
			http.Error(w, "Unauthorized: Admin token required on localhost", http.StatusUnauthorized)
			return
		}
		isSecure := s.cfg.TLSEnabled || r.TLS != nil
		http.SetCookie(w, &http.Cookie{
			Name:     "guaita_admin",
			Value:    adminCookie,
			Expires:  time.Now().Add(time.Duration(s.cfg.SessionDays) * 24 * time.Hour),
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isSecure,
			Path:     "/",
		})
	}

	pairingURL := s.PairingURL()
	ntfyURL := fmt.Sprintf("%s/%s", strings.TrimSuffix(s.cfg.NtfyServer, "/"), s.cfg.NtfyTopic)
	data := AdminPageData{
		Version:        s.cfg.Version,
		PairingURL:     pairingURL,
		QRCodeBase64:   GenerateQRBase64(pairingURL),
		SessionDays:    s.cfg.SessionDays,
		SessionToken:   s.Token(),
		LocalIP:        s.cfg.LocalIP,
		Port:           s.cfg.Port,
		NtfyTopic:      s.cfg.NtfyTopic,
		NtfyURL:        ntfyURL,
		NtfyQRBase64:   GenerateQRBase64(ntfyURL),
		TelegramActive: s.telegramSettings().Active,
		CSPNonce:       nonce,
	}
	setCSPWithNonce(w, nonce)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(s.withRequestLink(RenderAdminHTML(data))))
}

// HandleIndex serves the mobile interface and preserves the local dashboard entry point.
func (s *Server) HandleIndex(w http.ResponseWriter, r *http.Request) {
	if s.isLoopbackDirect(r) {
		s.HandleAdmin(w, r)
		return
	}
	nonce := generateRandomHex(16)

	ip := s.effectiveRemoteIP(r)
	if s.IsBanned(ip) {
		s.RecordAudit(ip, "BANNED_BLOCKED", "/")
		http.Error(w, "Forbidden: IP banned", http.StatusForbidden)
		return
	}
	if s.limiter.isBlocked(ip) {
		s.RecordAudit(ip, "RATE_LIMITED", "/")
		http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
		return
	}

	// Do not let HEAD/OPTIONS or browser link-prefetch requests consume the one-time pairing token.
	if r.Method == http.MethodHead || r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Purpose")), "prefetch") ||
		strings.Contains(strings.ToLower(r.Header.Get("Sec-Purpose")), "prefetch") {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// If the client already holds the active session cookie, allow it even if ?token= is still in the URL.
	if s.IsAuthorized(r) {
		s.limiter.reset(ip)
		setCSPWithNonce(w, nonce)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(s.withRequestLink(renderMobileHTML(s.cfg.SessionDays, nonce, s.cfg.Version))))
		return
	}

	if queryToken := r.URL.Query().Get("token"); queryToken != "" {
		sessionID, expires, err := s.claimPairingToken(queryToken)
		if err == nil {
			s.limiter.reset(ip)
			s.RecordAudit(ip, "PAIR_SUCCESS", r.UserAgent())
			isSecure := s.cfg.TLSEnabled ||
				r.TLS != nil ||
				strings.HasPrefix(s.PublicURL(), "https://") ||
				strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
			http.SetCookie(w, &http.Cookie{
				Name:     "guaita_session",
				Value:    sessionID,
				Expires:  expires,
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				Secure:   isSecure,
				Path:     "/",
			})
			setCSPWithNonce(w, nonce)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(s.withRequestLink(renderMobileHTML(s.cfg.SessionDays, nonce, s.cfg.Version))))
			return
		}
		if !errors.Is(err, errInvalidPairing) {
			http.Error(w, "Pairing could not be saved", http.StatusServiceUnavailable)
			return
		}
		s.limiter.recordFailure(ip)
		s.RecordAudit(ip, "PAIR_FAILED", "Invalid or already claimed pairing token")
		http.Error(w, "Access Denied: Pairing token invalid or already claimed", http.StatusUnauthorized)
		return
	}

	s.limiter.recordFailure(ip)
	s.RecordAudit(ip, "AUTH_FAILED", "Missing token/cookie on /")
	http.Error(w, "Access Denied: Invalid token or expired session", http.StatusUnauthorized)
}

type wsPayload struct {
	PendingRequests   int                      `json:"pending_requests,omitempty"`
	Chats             []sessionChat            `json:"chats,omitempty"`
	NativeRequest     bool                     `json:"native_request,omitempty"`
	NativeRequestIDs  []string                 `json:"native_request_ids,omitempty"`
	AttachmentSession string                   `json:"attachment_session,omitempty"`
	Permissions       *herdr.PermissionControl `json:"permissions,omitempty"`
	Files             map[string]projectFile   `json:"files,omitempty"`
	Output            string                   `json:"output"`
	Waiting           bool                     `json:"waiting"`
	PromptType        string                   `json:"prompt_type,omitempty"`
	PromptText        string                   `json:"prompt_text,omitempty"`
	PromptOptions     []herdr.PromptOption     `json:"prompt_options,omitempty"`
	QuestionID        string                   `json:"question_id,omitempty"`
	Interaction       *interactionSnapshot     `json:"interaction,omitempty"`
	CodexActivity     bool                     `json:"codex_activity,omitempty"`
	TerminalRevision  string                   `json:"terminal_revision,omitempty"`
	Delivery          *deliveryRoute           `json:"delivery,omitempty"`
	Archive           *transcriptView          `json:"archive,omitempty"`
	Activity          *herdr.ActivitySnapshot  `json:"activity,omitempty"`
	PaneID            string                   `json:"pane_id,omitempty"`
	SelectedPane      string                   `json:"selected_pane,omitempty"`
	Panes             []herdr.PaneSummary      `json:"panes,omitempty"`
	AgentState        string                   `json:"agent_state,omitempty"`
	Title             string                   `json:"title,omitempty"`
	HerdrOnline       bool                     `json:"herdr_online"`
	Clients           []ClientInfo             `json:"clients,omitempty"`
	AuditLog          []AuditEntry             `json:"audit_log,omitempty"`
	BannedIPs         []string                 `json:"banned_ips,omitempty"`
	PairingURL        string                   `json:"pairing_url,omitempty"`
	QRBase64          string                   `json:"qr_base64,omitempty"`
}

// A view identifies a browser document, independently of its transport.
type viewKey struct {
	admin bool
	id    string
}
type paneView struct {
	pane    string
	touched time.Time
}

func (s *Server) viewKey(r *http.Request) viewKey {
	id := r.URL.Query().Get("view")
	if len(id) != 32 {
		id = ""
	} else if _, err := hex.DecodeString(id); err != nil {
		id = ""
	}
	return viewKey{s.isLocalAdmin(r), id}
}

func (s *Server) saveViewLocked(key viewKey, pane string) {
	if s.views == nil {
		s.views = make(map[viewKey]paneView)
	}
	if _, ok := s.views[key]; !ok && len(s.views) >= 128 {
		var oldest viewKey
		for k, v := range s.views {
			if oldest.id == "" || v.touched.Before(s.views[oldest].touched) {
				oldest = k
			}
		}
		delete(s.views, oldest)
	}
	s.views[key] = paneView{pane, time.Now()}
}

// Desktop navigation must not move the paired phone to another conversation.
func (s *Server) preferredPane(r *http.Request) string {
	key := s.viewKey(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	if key.id != "" {
		if v, ok := s.views[key]; ok {
			v.touched = time.Now()
			s.views[key] = v
			return v.pane
		}
		if r.URL.Query().Has("initialPane") {
			pane := r.URL.Query().Get("initialPane")
			if len(pane) <= 512 {
				s.saveViewLocked(key, pane)
				return pane
			}
		}
		return ""
	}
	if key.admin {
		return s.adminPane
	}
	return s.mobilePane
}

func (s *Server) selectPane(r *http.Request, pane string) {
	key := s.viewKey(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	if key.id != "" {
		s.saveViewLocked(key, pane)
		return
	}
	if key.admin {
		s.adminPane = pane
		s.adminAuto = pane == ""
	} else {
		s.mobilePane = pane
		s.mobileAuto = pane == ""
	}
}

func (s *Server) readStatus(preferred string) (herdr.AgentStatus, []herdr.AgentStatus, string, error) {
	s.mu.RLock()
	customProvider := s.statusProvider
	backend := s.cfg.Backend
	s.mu.RUnlock()

	if customProvider != nil {
		st, err := customProvider()
		var waiting []herdr.AgentStatus
		if st.Waiting {
			waiting = []herdr.AgentStatus{st}
		}
		return st, waiting, preferred, err
	}
	var st herdr.AgentStatus
	var waiting []herdr.AgentStatus
	var err error
	switch backend {
	case "tmux":
		st, waiting, err = herdr.GetTmuxStatus(preferred)
	case "core":
		st.Output = "No Core terminals available"
	default:
		st, waiting, err = herdr.GetStatusWithPanes(preferred)
	}
	st, waiting, err = s.cfg.Core.Merge(preferred, st, waiting, err)
	return st, waiting, preferred, err
}

func (s *Server) sendPaneAction(paneID, action string) error {
	s.mu.RLock()
	customPaneSender := s.actionPaneSender
	customSender := s.actionSender
	s.mu.RUnlock()

	if customPaneSender != nil {
		return customPaneSender(paneID, action)
	}
	if paneID == "" && customSender != nil {
		return customSender(action)
	}
	if paneID != "" && customSender != nil && customPaneSender == nil {
		// Preserve compatibility when a test only overrides actionSender
		return customSender(action)
	}
	if strings.HasPrefix(paneID, "core:") || s.cfg.Backend == "core" {
		return herdr.ErrQuestionChanged
	}
	return herdr.SendActionToPane(paneID, action)
}

func (s *Server) sendCoordinatedAction(ctx context.Context, paneID, action string) error {
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	if (s.actionPaneSender == nil && s.actionSender == nil) || s.statusProvider != nil {
		status, _, _, err := s.pollStatusLocked(paneID)
		if err != nil {
			return err
		}
		if paneID == "" {
			paneID = status.PaneID
		}
		if prompt := s.prompts[paneID]; prompt.status.Interaction() != "" {
			return errApprovalConsumed
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.paneSending[paneID] {
		return herdr.ErrSubmissionInProgress
	}
	s.mu.RLock()
	dispatcher := s.cfg.Dispatcher
	s.mu.RUnlock()

	var claim notify.Claim
	if dispatcher != nil {
		claim = dispatcher.ClaimWaiting(paneID)
	}
	if claim.Result == notify.ClaimConsumed {
		return errApprovalConsumed
	}
	err := s.sendPaneAction(paneID, action)
	if claim.Result == notify.ClaimAcquired {
		dispatcher.FinishWaiting(claim, action, err == nil)
	}
	return err
}

// HandleTelegramAction routes a Telegram callback through the shared approval state.
func (s *Server) HandleTelegramAction(source *notify.TelegramNotifier, action notify.TelegramAction) error {
	s.telegramActionMu.Lock()
	defer s.telegramActionMu.Unlock()
	s.mu.RLock()
	active := source != nil && s.telegramNotifier == source
	dispatcher := s.cfg.Dispatcher
	s.mu.RUnlock()
	if !active || dispatcher == nil {
		return errApprovalConsumed
	}
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	if _, _, _, err := s.pollStatusLocked(action.PaneID); err != nil {
		return errApprovalConsumed
	}
	if s.paneSending[action.PaneID] {
		return herdr.ErrSubmissionInProgress
	}
	prompt := s.prompts[action.PaneID]
	if prompt.status.PromptType == herdr.PromptTerminalContinue {
		return s.resolveInteractionLocked(action.PaneID, action.PromptKey, action.Action, false)
	}
	if prompt.id != action.PromptKey || action.PromptKey == "" || prompt.unavailable || prompt.outcome != "" || reviewOnlyPrompt(prompt.status) ||
		!herdr.MatchesPromptVersion(prompt.status) {
		return errApprovalConsumed
	}
	claim := dispatcher.ClaimPrompt(action.PaneID, action.PromptKey)
	if claim.Result != notify.ClaimAcquired {
		return errApprovalConsumed
	}
	// Consume the request even if delivery fails after writing part of the input.
	err := s.sendPaneAction(action.PaneID, action.Action)
	if err != nil {
		prompt.outcome = "unconfirmed"
		s.prompts[action.PaneID] = prompt
		dispatcher.FinishWaiting(claim, "unconfirmed", true)
		return errors.New("Could not confirm delivery. Review the current request in Guaita")
	}
	prompt.outcome = "advanced"
	s.prompts[action.PaneID] = prompt
	dispatcher.FinishWaiting(claim, action.Action, true)
	return nil
}

func (s *Server) maskConsumedWaiting(status *herdr.AgentStatus) {
	s.mu.RLock()
	dispatcher := s.cfg.Dispatcher
	s.mu.RUnlock()
	if dispatcher == nil {
		return
	}
	if status.Waiting && status.Interaction() == "" &&
		dispatcher.IsWaitingConsumed(status.PaneID) {
		status.Waiting = false
		status.PromptType = ""
		status.PromptText = ""
		status.PromptOptions = nil
	}
	if len(status.Panes) == 0 {
		return
	}
	status.Panes = append([]herdr.PaneSummary(nil), status.Panes...)
	for i := range status.Panes {
		pane := &status.Panes[i]
		if pane.Waiting && !herdr.UsesQuestionAction(pane.PromptType) &&
			dispatcher.IsWaitingConsumed(pane.PaneID) {
			status.Panes[i].Waiting = false
			status.Panes[i].PromptType = ""
			status.Panes[i].PromptText = ""
			status.Panes[i].PromptOptions = nil
		}
	}
}

// StartMonitor polls statusProvider in the background and dispatches notifications
// even when no browser or mobile WebSocket client is connected.
func (s *Server) StartMonitor(stop <-chan struct{}) {
	if s.cfg.Backend != "core" {
		go herdr.WatchAgentBlocked(stop, func() {
			s.pollStatus()
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wake chan struct{}
	if s.cfg.Core != nil {
		wake = make(chan struct{}, 1)
		go s.cfg.Core.Watch(ctx, wake)
	}

	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()
	var turns completedTurns
	var historyChecks map[string]string

	for {
		status, _, _, err := s.pollStatus()
		if err == nil {
			s.attachLive(ctx, status)
			historyChecks = s.verifyLinkedPanes(status, historyChecks)
			for _, paneID := range turns.observe(status.Panes) {
				s.notifyTurnFinished(paneID)
			}
		}

		select {
		case <-stop:
			return
		case <-ticker.C:
		case <-wake:
			select {
			case <-stop:
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
	}
}

type completedTurns map[string]herdr.PaneSummary

// observe tracks completions in the background monitor only, regardless of connected clients.
func (t *completedTurns) observe(panes []herdr.PaneSummary) []string {
	next := make(completedTurns)
	var completed []string
	for _, pane := range panes {
		if (pane.Backend != "core" && !strings.EqualFold(pane.Agent, "codex")) || pane.PaneID == "" {
			continue
		}
		previous, observed := (*t)[pane.PaneID]
		sameTerminal := observed && previous.TerminalID == pane.TerminalID
		settled := pane.AgentState == "idle" || pane.AgentState == "done"
		waiting := pane.Waiting && isActionablePrompt(pane.PromptType, pane.PromptText, pane.AgentState, len(pane.PromptOptions))
		newCompletion := pane.CompletionSeq > previous.CompletionSeq
		legacyCompletion := pane.CompletionSeq == 0 && previous.CompletionSeq == 0 && previous.AgentState == "working"
		if sameTerminal && settled && !waiting && (newCompletion || legacyCompletion) {
			completed = append(completed, pane.PaneID)
		}
		if sameTerminal {
			pane.CompletionSeq = max(pane.CompletionSeq, previous.CompletionSeq)
		}
		next[pane.PaneID] = pane
	}
	*t = next
	return completed
}

func isActionablePrompt(kind, text, agentState string, choices int) bool {
	return kind != "question" || choices > 0 || agentState == "blocked" || herdr.IsExplicitInputPrompt(text)
}

func shouldNotifyInteraction(status herdr.AgentStatus) bool {
	return status.Interaction() != "" ||
		isActionablePrompt(status.PromptType, status.PromptText, status.AgentState, len(status.PromptOptions))
}

func reviewOnlyPrompt(status herdr.AgentStatus) bool {
	return status.PromptType != herdr.PromptTerminalContinue && status.Interaction() != ""
}

func (s *Server) notifyTurnFinished(paneID string) {
	s.mu.RLock()
	notifier := s.telegramNotifier
	s.mu.RUnlock()
	if notifier != nil {
		go func() {
			if err := notifier.NotifyTurnFinished(paneID); err != nil {
				log.Printf("[telegram] completion delivery failed: %v", err)
			}
		}()
	}
}

func (s *Server) dispatchWaitingStatuses(waiting []herdr.AgentStatus) {
	if s.cfg.Dispatcher == nil {
		return
	}
	events := make([]notify.NotificationEvent, 0, len(waiting))
	baseURL := s.BaseURL()
	for _, st := range waiting {
		// An idle agent can end a response with a conversational question. Only notify when
		// the orchestrator or terminal output identifies a pending interaction.
		if st.NativeRequest || !shouldNotifyInteraction(st) {
			continue
		}

		label := "Approval Required"
		body := st.Output
		reviewOnly := reviewOnlyPrompt(st)
		if st.PromptType == herdr.PromptTerminalContinue {
			label = "Continue Required"
			body = st.PromptText
		} else if reviewOnly {
			label = "Question Pending"
			body = st.PromptText
			if st.PromptType == herdr.PromptTerminalReview {
				label = "Terminal Review Required"
			} else if st.PromptType == herdr.PromptCodexApproval {
				label = "Approval Required"
			} else if st.Interaction() == herdr.InteractionReply {
				label = "Question (Reply Needed)"
			}
		} else if len(st.PromptOptions) > 0 {
			label = fmt.Sprintf("Options Menu (%d Choices)", len(st.PromptOptions))
		} else if st.PromptType == "question" {
			label = "Question (Reply Needed)"
		}
		title := "🛡️ Guaita: " + label
		if st.PaneID != "" {
			title = fmt.Sprintf("🛡️ Guaita [%s]: %s", st.PaneID, label)
		}

		notifOpts := make([]notify.NotificationOption, 0, len(st.PromptOptions))
		for _, o := range st.PromptOptions {
			notifOpts = append(notifOpts, notify.NotificationOption{
				Key:   o.Key,
				Label: o.Label,
				Style: o.Style,
			})
		}
		promptKey := st.PromptID
		if promptKey == "" {
			promptKey = promptContent(st)
		}

		events = append(events, notify.NotificationEvent{
			Title:      title,
			Body:       body,
			PaneID:     st.PaneID,
			PromptKey:  promptKey,
			PairingURL: baseURL,
			Options:    notifOpts,
			ReviewOnly: reviewOnly,
		})
	}
	s.notificationMu.Lock()
	defer s.notificationMu.Unlock()
	s.terminalEvents = events
	s.syncRequestNotifications()
}

// HandleStatus returns a session snapshot when the mobile WebSocket is unavailable.
func (s *Server) HandleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.checkRemoteAuth(w, r) {
		return
	}
	status, preferred := s.dashboardFor(r)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.sessionSnapshot(status, preferred))
}

func (s *Server) sessionSnapshot(status herdr.AgentStatus, preferred string) wsPayload {
	s.maskConsumedWaiting(&status)
	activity := s.activitySnapshot(status)
	archive := s.archiveView(status, activity)
	delivery := s.historyDelivery(&status, activity, archive)
	interaction := snapshotInteraction(status)
	if interaction != nil && interaction.Input == herdr.InteractionReview {
		status.PromptType = herdr.PromptTerminalReview
		status.PromptOptions = nil
	}
	var questionID string
	if interaction != nil && interaction.Input != herdr.InteractionReview {
		questionID = interaction.ID
	}
	chats, pending := s.sessionChats(status)
	return wsPayload{
		Chats:             chats,
		PendingRequests:   pending,
		NativeRequest:     status.NativeRequest,
		NativeRequestIDs:  status.NativeRequestIDs,
		AttachmentSession: herdr.ActivitySessionID(status),
		Permissions:       herdr.SessionPermissions(status),
		Files:             projectFiles(status.WorkingDir, activity),
		Output:            status.Output,
		Waiting:           status.Waiting,
		PromptType:        status.PromptType,
		PromptText:        status.PromptText,
		PromptOptions:     status.PromptOptions,
		QuestionID:        questionID,
		Interaction:       interaction,
		CodexActivity:     status.CodexActivity,
		Archive:           archive,
		Delivery:          delivery,
		TerminalRevision:  s.terminalRevision(status, activity),
		Activity:          activity,
		PaneID:            status.PaneID,
		SelectedPane:      preferred,
		Panes:             status.Panes,
		AgentState:        status.AgentState,
		Title:             status.Title,
		HerdrOnline:       status.HerdrOnline,
	}
}

func (s *Server) activitySnapshot(status herdr.AgentStatus) *herdr.ActivitySnapshot {
	if history := s.historyReader.RecoverHistory(status, s.cfg.HistoryLinks); history != nil {
		return history
	}
	activity := s.activityReader.Snapshot(status)
	if status.CodexActivity && activity != nil && activity.Messages != nil {
		// An integration can lag behind a thread switch. A conflict can
		// quarantine a reference, never supply replacement chat content.
		agrees, observed := herdr.CodexActivityAgrees(*activity.Messages, status.Output)
		if !s.activityReader.KeepCodexTranscript(activity.Session, agrees, observed) {
			status.NativeSession = herdr.NativeSession{}
			return s.activityReader.Snapshot(status)
		}
	}
	return activity
}

// HandleActivityImage serves an attachment already returned by an activity snapshot.
func (s *Server) HandleActivityImage(w http.ResponseWriter, r *http.Request) {
	if !s.checkRemoteAuth(w, r) {
		return
	}
	data, mediaType := s.activityReader.Image(r.PathValue("session"), r.PathValue("image"))
	if data == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	_, _ = w.Write(data)
}

// HandleTerminal retrieves scrollback for a pane already discovered by the monitor.
func (s *Server) HandleTerminal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.checkRemoteAuth(w, r) {
		return
	}
	id := r.URL.Query().Get("pane_id")
	var output string
	var err error
	if strings.HasPrefix(id, "core:") {
		output, err = s.cfg.Core.History(r.Context(), id)
	} else if s.cfg.Backend == "core" {
		err = herdr.ErrUnknownSession
	} else {
		output, err = herdr.ReadScrollback(id)
	}
	if err != nil {
		http.Error(w, "Terminal history unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(output))
}

// HandleWebSocket streams real-time status and telemetry to connected clients.
func (s *Server) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	if !s.checkRemoteAuth(w, r) {
		return
	}

	isLocal := s.isLocalAdmin(r)
	remoteIP := s.effectiveRemoteIP(r)

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	clientAddr := remoteIP
	if isLocal {
		clientAddr = r.RemoteAddr
	}
	if !s.registerWebSocket(conn, r, remoteIP, clientAddr, isLocal) {
		return
	}
	if !isLocal {
		s.RecordAudit(remoteIP, "WS_CONNECT", r.UserAgent())
	}
	defer func() {
		s.hub.Unregister(conn)
		if !isLocal {
			s.RecordAudit(remoteIP, "WS_DISCONNECT", "Remote WebSocket closed")
		}
	}()

	// Start reader pump to consume client control frames (ping/pong/close)
	stopReader := make(chan struct{})
	go func() {
		defer close(stopReader)
		for {
			if _, _, err := conn.NextReader(); err != nil {
				return
			}
		}
	}()

	var lastPairingURL string
	writeStatus := func() error {
		status, preferred := s.dashboardFor(r)
		payload := s.sessionSnapshot(status, preferred)
		if isLocal {
			payload.Clients = s.hub.ListClients()
			payload.AuditLog = s.ListAudit()
			payload.BannedIPs = s.ListBannedIPs()
			if pairingURL := s.PairingURL(); pairingURL != lastPairingURL {
				payload.PairingURL = pairingURL
				payload.QRBase64 = GenerateQRBase64(pairingURL)
				lastPairingURL = pairingURL
			}
		}

		deadline := time.Now().Add(5 * time.Second)
		if !isLocal {
			s.mu.RLock()
			valid := s.remoteSessionValidLocked(r) && s.bannedIPs[remoteIP].IsZero()
			expires := s.activeSessionEnd
			s.mu.RUnlock()
			if !valid {
				return net.ErrClosed
			}
			if expires.Before(deadline) {
				deadline = expires
			}
		}
		_ = conn.SetWriteDeadline(deadline)
		return conn.WriteJSON(payload)
	}

	// Send initial status frame immediately upon connection
	if err := writeStatus(); err != nil {
		return
	}

	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stopReader:
			return
		case <-ticker.C:
			if err := writeStatus(); err != nil {
				return
			}
		}
	}
}

func (s *Server) registerWebSocket(conn *websocket.Conn, r *http.Request, remoteIP, clientAddr string, isLocal bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !isLocal && (!s.remoteSessionValidLocked(r) || !s.bannedIPs[remoteIP].IsZero()) {
		return false
	}
	s.hub.Register(conn, clientAddr, r.UserAgent(), isLocal)
	return true
}

func (s *Server) requirePostAndSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return false
	}
	if !s.isSameOriginRequest(r) {
		http.Error(w, "Forbidden: Cross-origin request blocked", http.StatusForbidden)
		return false
	}
	return true
}

// sanitizeActionInput bounds action length and strips dangerous ASCII control characters
// and preserves line breaks only for explicit multiline composition.
func sanitizeActionInput(raw string, multiline, composer bool) (string, bool) {
	limit := maxActionBytes
	if composer {
		limit = maxMessageBytes
	}
	if len(raw) > limit {
		return "", false
	}
	if multiline {
		raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
		if !strings.ContainsRune(raw, '\n') {
			return "", false
		}
	}
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r == '\t' || (multiline && r == '\n') || (r >= 0x20 && r != 0x7f) {
			b.WriteRune(r)
		}
	}
	clean := strings.TrimSpace(b.String())
	if clean == "" || b.Len() > limit {
		return "", false
	}
	if multiline || composer {
		return b.String(), true
	}
	return clean, true
}

// HandleAction receives actions from the web UI and forwards them to Herdr or tmux.
func (s *Server) HandleAction(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}
	if !s.checkRemoteAuth(w, r) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxActionFormBytes)
	if err := r.ParseForm(); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "Action form too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Bad Request: invalid or oversized form", http.StatusBadRequest)
		return
	}
	action := r.FormValue("action")
	multiline := r.PostForm.Get("multiline") == "1"
	composer := r.PostForm.Get("message") == "1"
	if composer && len(action) > maxMessageBytes {
		http.Error(w, "Message too large", http.StatusRequestEntityTooLarge)
		return
	}
	paneID := strings.TrimSpace(r.FormValue("pane_id"))
	if r.PostForm.Get("terminal_key") == "1" {
		err := s.sendTerminalKey(r.Context(), paneID, r.PostForm.Get("question_id"), action)
		if errors.Is(err, herdr.ErrQuestionChanged) {
			http.Error(w, "Conflict: terminal changed", http.StatusConflict)
			return
		}
		if err != nil {
			http.Error(w, "Bad Gateway: failed to send key", http.StatusBadGateway)
			return
		}
		s.RecordAudit(s.effectiveRemoteIP(r), "ACTION", fmt.Sprintf("[%s] Terminal key: %s", paneID, action))
		w.WriteHeader(http.StatusOK)
		return
	}
	if questionID := r.PostForm.Get("question_id"); questionID != "" {
		var err error
		if composer {
			reply, ok := sanitizeActionInput(action, multiline, true)
			if !ok {
				http.Error(w, "Bad Request: invalid or oversized reply", http.StatusBadRequest)
				return
			}
			err = s.sendObservedQuestion(r.Context(), paneID, questionID, reply, true)
		} else {
			err = s.sendObservedQuestion(r.Context(), paneID, questionID, action, false)
		}
		if errors.Is(err, herdr.ErrQuestionChanged) {
			http.Error(w, "Conflict: question has changed", http.StatusConflict)
			return
		}
		if errors.Is(err, herdr.ErrQuestionUnchanged) {
			http.Error(w, "The agent did not confirm the response", http.StatusGatewayTimeout)
			return
		}
		if errors.Is(err, herdr.ErrQuestionOptionClipped) {
			http.Error(w, "Read the entire option in Codex before choosing it", http.StatusPreconditionFailed)
			return
		}
		if err != nil {
			http.Error(w, "Bad Gateway: failed to dispatch request", http.StatusBadGateway)
			return
		}
		if composer {
			action = "Reply sent"
		}
		s.RecordAudit(s.effectiveRemoteIP(r), "ACTION", fmt.Sprintf("[%s] Response: %s", paneID, action))
		w.WriteHeader(http.StatusOK)
		return
	}
	if action == "" && r.Body != nil {
		var payload struct {
			Action string `json:"action"`
			PaneID string `json:"pane_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if payload.Action != "" {
			action = payload.Action
		}
		if paneID == "" {
			paneID = strings.TrimSpace(payload.PaneID)
		}
	}
	if action != "" {
		clean, ok := sanitizeActionInput(action, multiline, composer)
		if !ok {
			http.Error(w, "Bad Request: invalid or oversized action", http.StatusBadRequest)
			return
		}
		if paneID == "" {
			paneID = s.preferredPane(r)
		}
		detail := clean
		if composer {
			detail = "Message sent"
		}
		if paneID != "" {
			detail = fmt.Sprintf("[%s] %s", paneID, detail)
		}
		var err error
		switch {
		case composer:
			err = s.sendConversationMessage(r.Context(), paneID, r.PostForm.Get("session_id"), r.PostForm.Get("terminal_revision"), clean)
		default:
			err = s.sendCoordinatedAction(r.Context(), paneID, clean)
		}
		if errors.Is(err, herdr.ErrSubmissionPending) {
			s.RecordAudit(s.effectiveRemoteIP(r), "ACTION", fmt.Sprintf("[%s] Message dispatched; confirmation pending", paneID))
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if err != nil {
			if errors.Is(err, herdr.ErrMultilineUnsupported) {
				http.Error(w, "This pane does not support multiline input", http.StatusUnprocessableEntity)
				return
			}
			if errors.Is(err, errApprovalConsumed) {
				http.Error(w, "Conflict: approval request already handled", http.StatusConflict)
				return
			}
			if errors.Is(err, herdr.ErrAgentBlocked) {
				http.Error(w, "The agent is waiting for input", http.StatusConflict)
				return
			}
			if errors.Is(err, herdr.ErrSubmissionInProgress) {
				http.Error(w, "A message is already being sent", http.StatusTooManyRequests)
				return
			}
			if errors.Is(err, herdr.ErrSubmissionUnconfirmed) {
				http.Error(w, "The client did not confirm the submission", http.StatusGatewayTimeout)
				return
			}
			http.Error(w, "Bad Gateway: failed to dispatch action", http.StatusBadGateway)
			return
		}
		s.RecordAudit(s.effectiveRemoteIP(r), "ACTION", detail)
	}
	w.WriteHeader(http.StatusOK)
}

// HandleSelectPane pins the monitored pane (or clears selection for Auto mode).
func (s *Server) HandleSelectPane(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}
	if !s.checkRemoteAuth(w, r) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	_ = r.ParseForm()
	paneID := strings.TrimSpace(r.FormValue("pane_id"))
	if paneID == "" && r.Body != nil && strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var payload struct {
			PaneID string `json:"pane_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		paneID = strings.TrimSpace(payload.PaneID)
	}

	s.selectPane(r, paneID)

	label := paneID
	if label == "" {
		label = "auto"
	}
	s.RecordAudit(s.effectiveRemoteIP(r), "PANE_SELECT", label)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"selected_pane": paneID})
}

// HandleAgentTools lists installed agent tools available for new sessions.
func (s *Server) HandleAgentTools(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.checkRemoteAuth(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	type agentOption struct {
		herdr.AgentTool
		Models []string               `json:"models,omitempty"`
		Modes  []herdr.PermissionMode `json:"modes,omitempty"`
	}
	options := []agentOption{}
	for _, tool := range herdr.AvailableAgentTools() {
		options = append(options, agentOption{tool, herdr.ModelsForAgent(tool.ID), herdr.ModesForAgent(tool.ID)})
	}
	_ = json.NewEncoder(w).Encode(options)
}

func (s *Server) handlePermissions(w http.ResponseWriter, r *http.Request) {
	if !s.readSessionForm(w, r) {
		return
	}
	s.promptMu.Lock()
	defer s.promptMu.Unlock()
	status, _, _, err := s.pollStatusLocked(s.preferredPane(r))
	if err != nil || status.PaneID == "" || status.PaneID != r.PostForm.Get("pane_id") || s.paneSending[status.PaneID] || s.prompts[status.PaneID].unavailable || s.isNativeRequest(status.NativeSession) {
		http.Error(w, "Session changed", 409)
		return
	}
	action := r.PostForm.Get("action")
	if err := herdr.ChangePermissions(status, r.PostForm.Get("version"), action); err != nil {
		http.Error(w, "Check the current agent screen before trying again.", 409)
		return
	}
	s.RecordAudit(s.effectiveRemoteIP(r), "SESSION_PERMISSIONS", status.PaneID+" "+action)
	w.WriteHeader(http.StatusNoContent)
}

// HandleCreatePane starts a new agent session and selects its pane.
func (s *Server) HandleCreatePane(w http.ResponseWriter, r *http.Request) {
	if !s.readSessionForm(w, r) {
		return
	}
	profile := ""
	if s.cfg.ChatProviders[managed.Source] != nil {
		profile = s.cfg.ConfigPath
		s.chatMu.Lock()
		live := len(s.linking)
		for _, c := range s.chats {
			select {
			case <-c.thread.Done():
			default:
				live++
			}
		}
		s.chatMu.Unlock()
		if live >= 8 {
			http.Error(w, "No free conversation slots", 409)
			return
		}
	}
	paneID, err := herdr.CreateWorkspaceSession(r.PostForm.Get("agent"), r.PostForm.Get("pane_id"), r.PostForm.Get("mode"), r.PostForm.Get("confirmed") == "1", r.PostForm.Get("model"), profile)
	switch {
	case errors.Is(err, herdr.ErrAgentKind):
		http.Error(w, "Unsupported agent", http.StatusBadRequest)
		return
	case errors.Is(err, herdr.ErrAgentMissing):
		http.Error(w, "Agent is no longer installed", http.StatusUnprocessableEntity)
		return
	case errors.Is(err, herdr.ErrUnknownSession):
		http.Error(w, "Workspace is no longer available", http.StatusNotFound)
		return
	case paneID == "":
		http.Error(w, "Herdr could not create the session", http.StatusBadGateway)
		return
	}

	s.selectPane(r, paneID)
	ready := err == nil
	if ready && profile != "" {
		ready = s.waitForWorkspace(r.Context(), paneID)
	}
	s.RecordAudit(s.effectiveRemoteIP(r), "PANE_CREATE", paneID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"pane_id": paneID, "ready": ready})
}

// HandleClosePane closes the requested Herdr pane and returns its selection to Automatic.
func (s *Server) HandleClosePane(w http.ResponseWriter, r *http.Request) {
	if !s.readSessionForm(w, r) {
		return
	}
	paneID := r.PostForm.Get("pane_id")
	if err := herdr.CloseSession(paneID); err != nil {
		if errors.Is(err, herdr.ErrUnknownSession) {
			http.Error(w, "Session is no longer available", http.StatusNotFound)
		} else {
			http.Error(w, "Herdr could not close the session", http.StatusBadGateway)
		}
		return
	}
	s.mu.Lock()
	for key, v := range s.views {
		if v.pane == paneID {
			s.saveViewLocked(key, "")
		}
	}
	if s.adminPane == paneID {
		s.adminPane = ""
	}
	if s.mobilePane == paneID {
		s.mobilePane = ""
	}
	s.mu.Unlock()
	s.RecordAudit(s.effectiveRemoteIP(r), "PANE_CLOSE", paneID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) readSessionForm(w http.ResponseWriter, r *http.Request) bool {
	if !s.requirePostAndSameOrigin(w, r) || !s.checkRemoteAuth(w, r) {
		return false
	}
	if s.cfg.Backend == "core" {
		http.Error(w, "Operation requires a Herdr TUI session", 409)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request: invalid or oversized form", http.StatusBadRequest)
		return false
	}
	return true
}

// HandleManifest serves the PWA manifest.
func (s *Server) HandleManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(notify.ManifestJSON())
}

// HandleServiceWorker serves the PWA service worker.
func (s *Server) HandleServiceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(notify.ServiceWorkerJS())
}

// HandleWebPushSubscribe registers a browser push subscription.
func (s *Server) HandleWebPushSubscribe(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}
	if !s.checkRemoteAuth(w, r) {
		return
	}
	if s.cfg.WebPushStore == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var sub notify.WebPushSubscription
	if err := json.NewDecoder(r.Body).Decode(&sub); err != nil {
		http.Error(w, "Invalid subscription payload", http.StatusBadRequest)
		return
	}
	s.cfg.WebPushStore.Subscribe(sub)
	w.WriteHeader(http.StatusOK)
}

// HandleDisconnectClient allows the localhost admin to disconnect a client and revoke its session.
func (s *Server) HandleDisconnectClient(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}
	if !s.isLocalAdmin(r) {
		http.Error(w, "Forbidden: Localhost admin only", http.StatusForbidden)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	id := r.FormValue("id")
	s.mu.Lock()
	ip, found := s.hub.GetClientIP(id)
	var revokeErr error
	if found && !s.hub.hasOtherRemote(id) {
		revokeErr = s.revokeRemoteSessionLocked()
	}
	if found && revokeErr == nil {
		s.hub.Disconnect(id)
	}
	s.mu.Unlock()
	if revokeErr != nil {
		http.Error(w, "The session could not be revoked", http.StatusServiceUnavailable)
		return
	}
	if found {
		s.RecordAudit(ip, "CLIENT_KICK", "Disconnected client id="+id)
	}
	w.WriteHeader(http.StatusOK)
}

// HandleBanClient allows the localhost admin to permanently ban a client's IP and disconnect it.
func (s *Server) HandleBanClient(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}
	if !s.isLocalAdmin(r) {
		http.Error(w, "Forbidden: Localhost admin only", http.StatusForbidden)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	id := strings.TrimSpace(r.FormValue("id"))
	ip := strings.TrimSpace(r.FormValue("ip"))
	if ip == "" && id != "" {
		if foundIP, ok := s.hub.GetClientIP(id); ok {
			ip = foundIP
		}
	}
	if ip == "" {
		http.Error(w, "Missing client id or ip", http.StatusBadRequest)
		return
	}
	if err := s.BanIP(ip); err != nil {
		http.Error(w, "The session could not be revoked", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// HandleUnbanClient allows the localhost admin to remove an IP from the ban list.
func (s *Server) HandleUnbanClient(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}
	if !s.isLocalAdmin(r) {
		http.Error(w, "Forbidden: Localhost admin only", http.StatusForbidden)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	ip := strings.TrimSpace(r.FormValue("ip"))
	if ip != "" {
		s.UnbanIP(ip)
	}
	w.WriteHeader(http.StatusOK)
}

// HandleRegenerateToken generates a new one-time pairing token and revokes remote sessions.
func (s *Server) HandleRegenerateToken(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}
	if !s.isLocalAdmin(r) {
		http.Error(w, "Forbidden: Localhost admin only", http.StatusForbidden)
		return
	}

	newToken := generateRandomHex(16)
	if err := s.SetToken(newToken); err != nil {
		http.Error(w, "The session could not be revoked", http.StatusServiceUnavailable)
		return
	}
	s.RecordAudit("127.0.0.1", "TOKEN_REGENERATE", "Pairing token regenerated and remote sessions revoked")

	newURL := s.PairingURL()
	resp := map[string]string{
		"token":     newToken,
		"url":       newURL,
		"qr_base64": GenerateQRBase64(newURL),
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

type telegramPreference struct {
	Active     bool `json:"active"`
	Configured bool `json:"configured"`
}

type telegramSettings struct {
	telegramPreference
	AcceptedAt string `json:"accepted_at,omitempty"`
	LastError  string `json:"last_error,omitempty"`
}

func (s *Server) telegramSettings() telegramSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	settings := telegramSettings{telegramPreference: s.telegramPreferenceLocked()}
	if s.telegramNotifier != nil {
		settings.AcceptedAt, settings.LastError = s.telegramNotifier.DeliveryStatus()
	}
	return settings
}

func (s *Server) telegramPreferenceLocked() telegramPreference {
	return telegramPreference{
		Active:     s.telegramNotifier != nil,
		Configured: s.cfg.TelegramToken != "" && s.cfg.TelegramChatID != "",
	}
}

func (s *Server) enableTelegramLocked() {
	s.telegramNotifier = notify.NewTelegram(s.cfg.TelegramToken, s.cfg.TelegramChatID, s.HandleTelegramAction)
	if s.cfg.Dispatcher != nil {
		s.cfg.Dispatcher.RegisterOrReplace(s.telegramNotifier)
	}
}

// HandleTelegramConfig reads or changes the Telegram settings for the local admin.
func (s *Server) HandleTelegramConfig(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalAdmin(r) {
		http.Error(w, "Forbidden: Localhost admin only", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.telegramSettings())
		return
	}
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var payload struct {
		BotToken string `json:"bot_token"`
		ChatID   string `json:"chat_id"`
		Enabled  *bool  `json:"enabled"`
		Disable  bool   `json:"disable"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	token, chat := strings.TrimSpace(payload.BotToken), strings.TrimSpace(payload.ChatID)
	hasCredentials := token != "" && chat != ""
	if (token != "") != (chat != "") || (!hasCredentials && payload.Enabled == nil && !payload.Disable) {
		http.Error(w, "Provide both a bot token and a chat ID, or change the enabled setting.", http.StatusBadRequest)
		return
	}
	enabled := !payload.Disable
	if payload.Enabled != nil {
		enabled = *payload.Enabled
	}

	s.updateTelegramPreference(w, token, chat, enabled)
}

// HandleTelegramPreference exposes the on/off switch to an authenticated mobile or local session.
func (s *Server) HandleTelegramPreference(w http.ResponseWriter, r *http.Request) {
	if !s.checkRemoteAuth(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		s.mu.RLock()
		preference := s.telegramPreferenceLocked()
		s.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(preference)
		return
	}
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var payload struct {
		Enabled *bool `json:"enabled"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil || payload.Enabled == nil {
		http.Error(w, "Provide an enabled setting.", http.StatusBadRequest)
		return
	}
	s.updateTelegramPreference(w, "", "", *payload.Enabled)
}

func (s *Server) updateTelegramPreference(w http.ResponseWriter, token, chat string, enabled bool) {
	s.telegramActionMu.Lock()
	defer s.telegramActionMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	saveToken, saveChat := token, chat
	if token == "" && chat == "" {
		token, chat = s.cfg.TelegramToken, s.cfg.TelegramChatID
	}
	if enabled && (token == "" || chat == "") {
		http.Error(w, "Save a bot token and chat ID in the local dashboard first.", http.StatusBadRequest)
		return
	}
	if err := config.UpdateTelegram(s.cfg.ConfigPath, saveToken, saveChat, !enabled); err != nil {
		log.Printf("Failed to persist Telegram settings: %v", err)
		http.Error(w, "Could not save Telegram settings.", http.StatusInternalServerError)
		return
	}

	changed := token != s.cfg.TelegramToken || chat != s.cfg.TelegramChatID
	s.cfg.TelegramToken, s.cfg.TelegramChatID = token, chat
	if s.telegramNotifier != nil && (!enabled || changed) {
		if s.cfg.Dispatcher != nil {
			s.cfg.Dispatcher.Unregister("telegram")
		}
		s.telegramNotifier.Close()
		s.telegramNotifier = nil
	}
	if enabled && s.telegramNotifier == nil {
		s.enableTelegramLocked()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.telegramPreferenceLocked())
}

// HandleTelegramTest sends a test message when explicitly requested by the local admin.
func (s *Server) HandleTelegramTest(w http.ResponseWriter, r *http.Request) {
	if !s.requirePostAndSameOrigin(w, r) {
		return
	}
	if !s.isLocalAdmin(r) {
		http.Error(w, "Forbidden: Localhost admin only", http.StatusForbidden)
		return
	}
	s.mu.RLock()
	notifier := s.telegramNotifier
	s.mu.RUnlock()
	if notifier == nil {
		http.Error(w, "Enable Telegram notifications before testing.", http.StatusConflict)
		return
	}
	if err := notifier.SendTest(); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
