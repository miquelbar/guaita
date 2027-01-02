package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type mockNotifier struct {
	mu     sync.Mutex
	calls  int
	events []NotificationEvent
}

type mockResolutionNotifier struct {
	mockNotifier
	resolved chan string
}

func (m *mockResolutionNotifier) Resolve(paneID, _ string, action string) error {
	m.resolved <- paneID + ":" + action
	return nil
}

func (m *mockNotifier) Name() string { return "mock" }
func (m *mockNotifier) Notify(e NotificationEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	m.events = append(m.events, e)
	return nil
}

func TestDispatcher_Deduplication(t *testing.T) {
	d := NewDispatcher()
	mock := &mockNotifier{}
	d.Register(mock)

	event := NotificationEvent{Title: "Test", Body: "Waiting"}

	// 1. Initial true -> should notify
	d.DispatchOnWaiting(true, event)
	time.Sleep(20 * time.Millisecond)

	mock.mu.Lock()
	if mock.calls != 1 {
		t.Fatalf("expected 1 call, got %d", mock.calls)
	}
	mock.mu.Unlock()

	// 2. Continuous true -> should NOT re-notify
	d.DispatchOnWaiting(true, event)
	time.Sleep(20 * time.Millisecond)

	mock.mu.Lock()
	if mock.calls != 1 {
		t.Fatalf("expected still 1 call, got %d", mock.calls)
	}
	mock.mu.Unlock()

	// 3. Reset to false
	d.DispatchOnWaiting(false, event)

	// 4. New transition to true -> should notify again
	d.DispatchOnWaiting(true, event)
	time.Sleep(20 * time.Millisecond)

	mock.mu.Lock()
	if mock.calls != 2 {
		t.Fatalf("expected 2 calls after reset, got %d", mock.calls)
	}
	mock.mu.Unlock()
}

type mockTransport func(req *http.Request) (*http.Response, error)

func (m mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return m(req)
}

func TestNtfyNotifier_Delivery(t *testing.T) {
	var capturedTitle, capturedPriority, capturedActions, capturedBody string

	client := &http.Client{
		Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
			capturedTitle = r.Header.Get("Title")
			capturedPriority = r.Header.Get("Priority")
			capturedActions = r.Header.Get("Actions")
			b, _ := io.ReadAll(r.Body)
			capturedBody = string(b)

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader([]byte("ok"))),
			}, nil
		}),
	}

	ntfy := NewNtfy("https://ntfy.sh", "test-topic")
	ntfy.Client = client

	err := ntfy.Notify(NotificationEvent{
		Title:            "Approval Needed",
		Body:             "Please confirm task",
		ActionApproveURL: "http://localhost:8085/action?token=123",
		ActionRejectURL:  "http://localhost:8085/action?token=123",
		PairingURL:       "http://localhost:8085/?token=123",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedTitle != "Approval Needed" {
		t.Errorf("unexpected title: %s", capturedTitle)
	}
	if capturedPriority != "high" {
		t.Errorf("expected high priority, got %s", capturedPriority)
	}
	expectedRedacted := "Agent paused waiting for human approval. Open Guaita to inspect and respond."
	if capturedBody != expectedRedacted {
		t.Errorf("expected redacted body for public ntfy.sh, got: %s", capturedBody)
	}
	if len(capturedActions) == 0 {
		t.Errorf("expected actions header to be set")
	}
	if strings.Contains(capturedActions, "token=123") {
		t.Errorf("expected ntfy Actions header to strip sensitive token query parameter, got: %s", capturedActions)
	}
}

func TestNtfyDefaultAndPublicRelayKeepTerminalOutputPrivate(t *testing.T) {
	const output = "Private fixture text"
	for _, tc := range []struct {
		relay   string
		optIn   bool
		include bool
	}{
		{"https://relay.example.test", false, false},
		{"https://relay.example.test", true, true},
		{"https://NTFY.SH.:443/", true, false},
		{"https://ｎｔｆｙ.sh", true, false},
	} {
		n := NewNtfy(tc.relay, "fixture")
		n.IncludeOutput = tc.optIn
		n.Client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
			body, err := io.ReadAll(r.Body)
			if err != nil || strings.Contains(string(body), output) != tc.include {
				t.Errorf("unexpected notification body for %q: %v", tc.relay, err)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		})
		if err := n.Notify(NotificationEvent{Body: output}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTelegramResolutionErrorsAreCredentialFree(t *testing.T) {
	const token = "fixture-credential"
	tg := NewTelegram(token, "123", nil)
	t.Cleanup(tg.Close)
	tg.messages["fixture-pane"] = telegramMessage{ID: 1, PromptKey: "fixture-request"}
	for _, transport := range []mockTransport{
		func(*http.Request) (*http.Response, error) { return nil, errors.New("fixture transport failure") },
		func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(strings.NewReader(token))}, nil
		},
	} {
		tg.Client.Transport = transport
		err := tg.Resolve("fixture-pane", "fixture-request", "approve")
		if err == nil || strings.Contains(err.Error(), token) {
			t.Fatal("expected a credential-free delivery error")
		}
	}
}

func TestTelegramCloseCancelsPendingPoll(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	tg := &TelegramNotifier{Token: "fixture-token", ChatID: "123", ctx: ctx, cancel: cancel}
	started := make(chan struct{})
	tg.Client = &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
		close(started)
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tg.pollUpdates()
	}()
	t.Cleanup(tg.Close)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("poll did not reach the in-memory transport")
	}
	tg.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("poll was not cancelled")
	}
}

func TestTelegramNotifier_Authorization(t *testing.T) {
	tg := &TelegramNotifier{
		Token:  "test-token",
		ChatID: "999999",
	}

	// Authorized chat ID
	msgAuth := &telegramMessageRef{}
	msgAuth.Chat.ID = 999999
	if !tg.isAuthorizedCallback(111111, msgAuth) {
		t.Errorf("expected authorized chat ID to pass")
	}

	// Unauthorized chat ID and user ID
	msgEvil := &telegramMessageRef{}
	msgEvil.Chat.ID = 888888
	if tg.isAuthorizedCallback(777777, msgEvil) {
		t.Errorf("expected unauthorized chat/user ID to be rejected")
	}
}

func TestTelegramNotifier_Delivery(t *testing.T) {
	var capturedBody map[string]interface{}

	client := &http.Client{
		Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
			_ = json.NewDecoder(r.Body).Decode(&capturedBody)
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader([]byte(`{"ok":true,"result":{"message_id":1}}`))),
			}, nil
		}),
	}

	tg := &TelegramNotifier{
		Token:  "test-token",
		ChatID: "12345",
		Client: client,
	}

	err := tg.Notify(NotificationEvent{
		Title:      "Agent Alert",
		Body:       "Approve changes?",
		PaneID:     "w1:p1",
		PairingURL: "http://localhost:8085/?token=abc",
	})

	if err != nil {
		t.Fatalf("unexpected telegram error: %v", err)
	}
	if capturedBody["chat_id"] != "12345" {
		t.Errorf("expected chat_id 12345, got %v", capturedBody["chat_id"])
	}
	if capturedBody["parse_mode"] != "HTML" {
		t.Errorf("expected parse_mode HTML, got %v", capturedBody["parse_mode"])
	}
}

func TestTelegramNotifier_HTMLAndErrorDetailsRegression(t *testing.T) {
	var capturedPayload map[string]interface{}

	client := &http.Client{
		Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
			_ = json.NewDecoder(r.Body).Decode(&capturedPayload)
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Body:       io.NopCloser(bytes.NewReader([]byte(`{"ok":false,"description":"Bad Request: chat not found"}`))),
			}, nil
		}),
	}

	tg := &TelegramNotifier{
		Token:  "test-token",
		ChatID: "12345",
		Client: client,
	}

	err := tg.Notify(NotificationEvent{
		Title:      "Alert",
		Body:       "check <tag> & _underscore_ *star* ```backticks```",
		PaneID:     "w1:p1",
		PairingURL: "https://192.168.10.1:8085/",
	})
	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("expected error containing Telegram description, got: %v", err)
	}

	text, _ := capturedPayload["text"].(string)
	if !strings.Contains(text, "&lt;tag&gt; &amp;") {
		t.Errorf("expected HTML-escaped body in Telegram payload, got: %s", text)
	}

	markup, _ := capturedPayload["reply_markup"].(map[string]interface{})
	kb, _ := markup["inline_keyboard"].([]interface{})
	if len(kb) != 1 {
		t.Errorf("expected 1 inline_keyboard row (no private-IP url button row), got %d", len(kb))
	}
}

func TestWebPushStore_ManifestAndSW(t *testing.T) {
	store := NewWebPushStore()
	store.Subscribe(WebPushSubscription{Endpoint: "https://push.apple.com/test"})
	subs := store.Subscriptions()
	if len(subs) != 1 {
		t.Fatalf("expected 1 subscription, got %d", len(subs))
	}

	manifest := ManifestJSON()
	if len(manifest) == 0 {
		t.Errorf("manifest should not be empty")
	}

	sw := ServiceWorkerJS()
	if len(sw) == 0 {
		t.Errorf("service worker should not be empty")
	}
}

func TestDispatcher_SyncWaitingPanes(t *testing.T) {
	d := NewDispatcher()
	mock := &mockNotifier{}
	d.Register(mock)

	getCalls := func() int {
		mock.mu.Lock()
		defer mock.mu.Unlock()
		return mock.calls
	}

	// Two distinct panes become waiting simultaneously -> 2 notifications
	d.SyncWaitingPanes([]NotificationEvent{
		{Title: "Pane 1", PaneID: "w1:p1"},
		{Title: "Pane 2", PaneID: "w2:p1"},
	})
	time.Sleep(30 * time.Millisecond)
	if getCalls() != 2 {
		t.Fatalf("expected 2 notifications for 2 waiting panes, got %d", getCalls())
	}

	// Same 2 panes still waiting -> deduplicated (still 2)
	d.SyncWaitingPanes([]NotificationEvent{
		{Title: "Pane 1", PaneID: "w1:p1"},
		{Title: "Pane 2", PaneID: "w2:p1"},
	})
	time.Sleep(30 * time.Millisecond)
	if getCalls() != 2 {
		t.Fatalf("expected deduplicated count 2, got %d", getCalls())
	}

	// w1:p1 resolved, w2:p1 still waiting -> still 2
	d.SyncWaitingPanes([]NotificationEvent{
		{Title: "Pane 2", PaneID: "w2:p1"},
	})
	time.Sleep(30 * time.Millisecond)
	if getCalls() != 2 {
		t.Fatalf("expected count 2 after w1:p1 resolved, got %d", getCalls())
	}

	// w1:p1 becomes waiting again -> fires 3rd notification
	d.SyncWaitingPanes([]NotificationEvent{
		{Title: "Pane 1", PaneID: "w1:p1"},
		{Title: "Pane 2", PaneID: "w2:p1"},
	})
	time.Sleep(30 * time.Millisecond)
	if getCalls() != 3 {
		t.Fatalf("expected 3 notifications after w1:p1 re-blocked, got %d", getCalls())
	}
}

func TestDispatcher_ApprovalCanOnlyBeConsumedOnce(t *testing.T) {
	d := NewDispatcher()
	notifier := &mockResolutionNotifier{resolved: make(chan string, 1)}
	d.Register(notifier)
	d.SyncWaitingPanes([]NotificationEvent{{PaneID: "%7", Body: "Approve?"}})

	claim := d.ClaimWaiting("%7")
	if got := claim.Result; got != ClaimAcquired {
		t.Fatalf("expected first claim to acquire request, got %v", got)
	}
	if got := d.ClaimWaiting("%7"); got.Result != ClaimConsumed {
		t.Fatalf("expected concurrent claim to be consumed, got %v", got)
	}
	d.FinishWaiting(claim, "approve", true)
	if !d.IsWaitingConsumed("%7") {
		t.Fatal("expected successful request to remain consumed while source is still waiting")
	}

	select {
	case got := <-notifier.resolved:
		if got != "%7:approve" {
			t.Fatalf("unexpected resolution: %s", got)
		}
	case <-time.After(time.Second):
		t.Fatal("expected notifier resolution update")
	}

	d.SyncWaitingPanes([]NotificationEvent{{PaneID: "%7", Body: "Still stale"}})
	if got := d.ClaimWaiting("%7"); got.Result != ClaimConsumed {
		t.Fatalf("expected stale waiting state to stay consumed, got %v", got)
	}
	d.SyncWaitingPanes(nil)
	d.SyncWaitingPanes([]NotificationEvent{{PaneID: "%7", Body: "New request"}})
	if got := d.ClaimWaiting("%7"); got.Result != ClaimAcquired {
		t.Fatalf("expected a new request after source cleared, got %v", got)
	}
}

func TestDispatcher_FailedActionReopensRequest(t *testing.T) {
	d := NewDispatcher()
	d.SyncWaitingPanes([]NotificationEvent{{PaneID: "%3"}})
	claim := d.ClaimWaiting("%3")
	if got := claim.Result; got != ClaimAcquired {
		t.Fatalf("expected claim, got %v", got)
	}
	d.FinishWaiting(claim, "reject", false)
	if got := d.ClaimWaiting("%3"); got.Result != ClaimAcquired {
		t.Fatalf("expected retry after failure, got %v", got)
	}
}

func TestTelegramNotifier_ResolveEditsMessageAndRemovesButtons(t *testing.T) {
	var requests []struct {
		path    string
		payload map[string]interface{}
	}
	client := &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
		var payload map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		requests = append(requests, struct {
			path    string
			payload map[string]interface{}
		}{path: r.URL.Path, payload: payload})
		body := `{"ok":true}`
		if strings.HasSuffix(r.URL.Path, "/sendMessage") {
			body = `{"ok":true,"result":{"message_id":42}}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	tg := &TelegramNotifier{Token: "token", ChatID: "123", Client: client, messages: make(map[string]telegramMessage)}

	if err := tg.Notify(NotificationEvent{PaneID: "%3", Body: "Approve changes?"}); err != nil {
		t.Fatalf("notify failed: %v", err)
	}
	if err := tg.Resolve("%3", "", "approve"); err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if len(requests) != 2 || !strings.HasSuffix(requests[1].path, "/editMessageText") {
		t.Fatalf("expected send followed by edit, got %+v", requests)
	}
	if !strings.Contains(requests[1].payload["text"].(string), "APPROVED") {
		t.Fatalf("expected approved label, got %v", requests[1].payload["text"])
	}
	markup := requests[1].payload["reply_markup"].(map[string]interface{})
	if buttons := markup["inline_keyboard"].([]interface{}); len(buttons) != 0 {
		t.Fatalf("expected inline buttons to be removed, got %v", buttons)
	}
}

func TestTelegramNotifier_ResolutionBeforeMessageRegistration(t *testing.T) {
	var paths []string
	client := &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		body := `{"ok":true}`
		if strings.HasSuffix(r.URL.Path, "/sendMessage") {
			body = `{"ok":true,"result":{"message_id":73}}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	tg := &TelegramNotifier{Token: "token", ChatID: "123", Client: client, messages: make(map[string]telegramMessage)}
	tg.BeginPending("%5", "")
	if err := tg.Resolve("%5", "", "reject"); err != nil {
		t.Fatalf("early resolution failed: %v", err)
	}
	if err := tg.Notify(NotificationEvent{PaneID: "%5", Body: "Reject changes?"}); err != nil {
		t.Fatalf("notify failed: %v", err)
	}
	if len(paths) != 2 || !strings.HasSuffix(paths[0], "/sendMessage") || !strings.HasSuffix(paths[1], "/editMessageText") {
		t.Fatalf("expected late message registration to trigger resolution edit, got %v", paths)
	}
}

func TestTelegramNotifier_PendingQuestionHasNoActionCallbacks(t *testing.T) {
	var captured struct {
		Text   string `json:"text"`
		Markup struct {
			Keyboard [][]map[string]string `json:"inline_keyboard"`
		} `json:"reply_markup"`
	}
	client := &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			return nil, err
		}
		body := `{"ok":true,"result":{"message_id":99}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	tg := NewTelegram("token", "123", nil)
	tg.Client = client
	if err := tg.Notify(NotificationEvent{
		PaneID: "w1:p1", ReviewOnly: true, PairingURL: "https://example.org/",
		Body: "1 question pending. Press Shift+Left in Codex to open the question form.",
	}); err != nil {
		t.Fatal(err)
	}
	keyboard := captured.Markup.Keyboard
	if len(keyboard) != 1 || len(keyboard[0]) != 1 || keyboard[0][0]["url"] != "https://example.org/" || keyboard[0][0]["callback_data"] != "" {
		t.Fatalf("expected only an Open Guaita link, got %+v", keyboard)
	}
	if !strings.Contains(captured.Text, "question pending") || strings.Contains(captured.Text, "approval") {
		t.Fatalf("unexpected text: %s", captured.Text)
	}
}

func TestTelegramNotifier_CustomOptionsKeyboard(t *testing.T) {
	var requests []struct {
		path    string
		payload map[string]interface{}
	}
	client := &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
		var payload map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		requests = append(requests, struct {
			path    string
			payload map[string]interface{}
		}{path: r.URL.Path, payload: payload})
		body := `{"ok":true}`
		if strings.HasSuffix(r.URL.Path, "/sendMessage") {
			body = `{"ok":true,"result":{"message_id":99}}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	tg := &TelegramNotifier{Token: "token", ChatID: "123", Client: client, messages: make(map[string]telegramMessage)}

	event := NotificationEvent{
		PaneID:    "%4",
		PromptKey: "fixture-request",
		Body:      "Select action:",
		Options: []NotificationOption{
			{Key: "1", Label: "Yes, proceed", Style: "approve"},
			{Key: "2", Label: "Always allow", Style: "always"},
			{Key: "esc", Label: "Cancel", Style: "reject"},
		},
	}
	if err := tg.Notify(event); err != nil {
		t.Fatalf("notify failed: %v", err)
	}

	if len(requests) != 1 || !strings.HasSuffix(requests[0].path, "/sendMessage") {
		t.Fatalf("expected 1 sendMessage request, got %+v", requests)
	}
	markup := requests[0].payload["reply_markup"].(map[string]interface{})
	keyboard := markup["inline_keyboard"].([]interface{})
	if len(keyboard) != len(event.Options) {
		t.Fatalf("expected only the offered options, got %d rows: %+v", len(keyboard), keyboard)
	}

	ref := &telegramMessageRef{ID: 99}
	ref.Chat.ID = 123
	var firstToken string
	for index, want := range []string{"1", "2", "esc"} {
		row := keyboard[index].([]interface{})
		token := row[0].(map[string]interface{})["callback_data"].(string)
		action, ok := tg.callbackAction(ref, token)
		if !ok || action != (TelegramAction{PaneID: "%4", PromptKey: event.PromptKey, Action: want}) {
			t.Fatalf("issued choice %q was not bound to the message: %+v", want, action)
		}
		if index == 0 {
			firstToken = token
		}
	}
	otherMessage := *ref
	otherMessage.ID++
	if _, ok := tg.callbackAction(&otherMessage, firstToken); ok {
		t.Fatal("a button cannot be transferred to a different message")
	}
	if _, ok := tg.callbackAction(ref, "unissued-choice"); ok {
		t.Fatal("an unissued callback was accepted")
	}

	if err := tg.Resolve("%4", event.PromptKey, "2"); err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if _, ok := tg.callbackAction(ref, firstToken); ok {
		t.Fatal("a resolved message still accepted callbacks")
	}
	if len(requests) != 2 || !strings.HasSuffix(requests[1].path, "/editMessageText") {
		t.Fatalf("expected 2nd request to be editMessageText, got %+v", requests)
	}
	text := requests[1].payload["text"].(string)
	if !strings.Contains(text, "OPTION SELECTED (2)") {
		t.Errorf("expected resolution text to contain 'OPTION SELECTED (2)', got %q", text)
	}
}

type flakyNotifier struct {
	mu       sync.Mutex
	attempts int
	failTime int
}

func (f *flakyNotifier) Name() string { return "flaky" }
func (f *flakyNotifier) Notify(e NotificationEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	if f.attempts <= f.failTime {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func TestDispatcher_RetriesFailedDeliveryAndNewPromptKey(t *testing.T) {
	d := NewDispatcher()
	flaky := &flakyNotifier{failTime: 1}
	d.Register(flaky)

	ev1 := NotificationEvent{PaneID: "w1:p2", PromptKey: "confirm:Allow file A?", Body: "Allow file A?"}
	// First poll fails delivery
	d.SyncWaitingPanes([]NotificationEvent{ev1})
	time.Sleep(30 * time.Millisecond)

	// Second poll retries and succeeds
	d.SyncWaitingPanes([]NotificationEvent{ev1})
	time.Sleep(30 * time.Millisecond)

	// Third poll with same promptKey is deduplicated
	d.SyncWaitingPanes([]NotificationEvent{ev1})
	time.Sleep(30 * time.Millisecond)

	flaky.mu.Lock()
	if flaky.attempts != 2 {
		t.Fatalf("expected 2 attempts (1 fail + 1 retry), got %d", flaky.attempts)
	}
	flaky.mu.Unlock()

	// New promptKey on the same pane while still waitingPending triggers a new notification
	ev2 := NotificationEvent{PaneID: "w1:p2", PromptKey: "question:What file name?", Body: "What file name?"}
	d.SyncWaitingPanes([]NotificationEvent{ev2})
	time.Sleep(30 * time.Millisecond)

	flaky.mu.Lock()
	if flaky.attempts != 3 {
		t.Fatalf("expected 3rd delivery on new PromptKey, got %d", flaky.attempts)
	}
	flaky.mu.Unlock()
}

func TestDispatcher_TerminalResolutionCleansUpWaitingState(t *testing.T) {
	d := NewDispatcher()
	resNotifier := &mockResolutionNotifier{resolved: make(chan string, 2)}
	d.Register(resNotifier)

	ev := NotificationEvent{PaneID: "w1:p1", PromptKey: "confirm:test"}
	d.SyncWaitingPanes([]NotificationEvent{ev})

	// When pane disappears from active waiting list (user answered in terminal)
	d.SyncWaitingPanes([]NotificationEvent{})

	select {
	case got := <-resNotifier.resolved:
		if got != "w1:p1:completed" {
			t.Fatalf("expected w1:p1:completed resolution, got %s", got)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timed out waiting for terminal resolution notification")
	}
}

func TestTelegramNotifier_RetriesRejectedURLWithoutKeyboard(t *testing.T) {
	calls := 0
	tg := &TelegramNotifier{Token: "token", ChatID: "123", Client: &http.Client{
		Transport: mockTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			var body map[string]any
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if calls == 1 {
				if body["reply_markup"] == nil {
					t.Fatal("expected question URL button")
				}
				return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"ok":false,"description":"Bad Request: BUTTON_URL_INVALID"}`))}, nil
			}
			if body["reply_markup"] != nil {
				t.Fatal("retry must omit invalid inline keyboard")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"message_id":42}}`))}, nil
		}),
	}}
	if err := tg.Notify(NotificationEvent{Title: "Question", PairingURL: "https://localhost:8085/"}); err != nil || calls != 2 {
		t.Fatalf("expected accepted retry, got %d calls and %v", calls, err)
	}
	at, lastError := tg.DeliveryStatus()
	if at == "" || lastError != "" {
		t.Fatal("expected recorded delivery acceptance")
	}
}

func TestTelegramNotifier_TestRequiresDeliveryConfirmation(t *testing.T) {
	tg := &TelegramNotifier{Token: "token", ChatID: "123", Client: &http.Client{
		Transport: mockTransport(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}, nil
		}),
	}}
	if err := tg.SendTest(); err == nil {
		t.Fatal("expected an error for an incomplete Telegram response")
	}
	at, lastError := tg.DeliveryStatus()
	if at != "" || lastError == "" {
		t.Fatal("expected recorded delivery failure")
	}
}

func TestTelegramNotifier_CompletionUsesAlertFormatWithoutApprovalButtons(t *testing.T) {
	tg := &TelegramNotifier{Token: "token", ChatID: "123", Client: &http.Client{
		Transport: mockTransport(func(req *http.Request) (*http.Response, error) {
			var data map[string]any
			if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
				t.Fatal(err)
			}
			want := "🛡️ <b>Guaita Sentinel Alert</b>\n\nCodex finished its turn in pane <code>w1:p1&lt;&amp;</code>.\n\n✅ <b>TURN COMPLETE</b>"
			if data["reply_markup"] != nil || data["parse_mode"] != "HTML" || data["text"] != want {
				t.Fatalf("unexpected payload: %+v", data)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"message_id":42}}`))}, nil
		}),
	}}
	if err := tg.NotifyTurnFinished("w1:p1<&"); err != nil {
		t.Fatal(err)
	}
}

func TestLateCompletionCannotConsumeReplacementClaim(t *testing.T) {
	d := NewDispatcher()
	acquire := func() Claim {
		d.SyncWaitingPanes([]NotificationEvent{{PaneID: "p", PromptKey: "same"}})
		claim := d.ClaimPrompt("p", "same")
		if claim.Result != ClaimAcquired {
			t.Fatal("claim not acquired")
		}
		return claim
	}
	old := acquire()
	d.SyncWaitingPanes(nil)
	next := acquire()
	d.FinishWaiting(old, "yes", true)
	d.FinishWaiting(next, "no", false)
	retry := acquire()
	d.FinishWaiting(next, "yes", true)
	d.FinishWaiting(retry, "no", false)
	acquire()
}

func TestNewPromptWhilePreviousDeliveryIsResolving(t *testing.T) {
	d := NewDispatcher()
	claim := func(id string) Claim {
		d.SyncWaitingPanes([]NotificationEvent{{PaneID: "one", PromptKey: id}})
		c := d.ClaimPrompt("one", id)
		if c.Result != ClaimAcquired {
			t.Fatal("unable to claim", id)
		}
		return c
	}
	old := claim("first")
	current := claim("second")
	d.FinishWaiting(old, "answered", true)
	d.FinishWaiting(current, "retry", false)
	claim("second")
}
