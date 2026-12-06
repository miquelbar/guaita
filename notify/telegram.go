package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TelegramNotifier sends interactive messages with inline keyboards to Telegram.
type TelegramNotifier struct {
	Token      string
	ChatID     string
	Client     *http.Client
	onAction   func(*TelegramNotifier, TelegramAction) error
	ctx        context.Context
	cancel     context.CancelFunc
	mu         sync.Mutex
	messages   map[string]telegramMessage
	acceptedAt string
	lastError  string
}

type telegramMessage struct {
	ID        int64
	Text      string
	PromptKey string
	Actions   map[string]string
	Resolved  string
}

// TelegramAction is a server-issued choice from a pending notification.
type TelegramAction struct {
	PaneID    string
	PromptKey string
	Action    string
}

const telegramAlertHeading = "🛡️ <b>Guaita Sentinel Alert</b>\n\n"

// NewTelegram creates a TelegramNotifier and starts the callback query listener if enabled.
func NewTelegram(token, chatID string, onAction func(*TelegramNotifier, TelegramAction) error) *TelegramNotifier {
	ctx, cancel := context.WithCancel(context.Background())
	t := &TelegramNotifier{
		Token:    token,
		ChatID:   chatID,
		Client:   &http.Client{Timeout: 10 * time.Second},
		onAction: onAction,
		ctx:      ctx,
		cancel:   cancel,
		messages: make(map[string]telegramMessage),
	}

	if token != "" && chatID != "" && onAction != nil {
		go t.pollUpdates()
	}

	return t
}

// Name returns the channel identifier.
func (t *TelegramNotifier) Name() string {
	return "telegram"
}

// Close cancels pending Telegram HTTP requests and stops callback delivery.
func (t *TelegramNotifier) Close() {
	if t.cancel != nil {
		t.cancel()
	}
}

func (t *TelegramNotifier) context() context.Context {
	if t.ctx != nil {
		return t.ctx
	}
	return context.Background()
}

// BeginPending clears state from the preceding request before async delivery begins.
func (t *TelegramNotifier) BeginPending(paneID, promptKey string) {
	key := paneKey(paneID)
	t.mu.Lock()
	if t.messages == nil {
		t.messages = make(map[string]telegramMessage)
	}
	oldMsg := t.messages[key]
	t.messages[key] = telegramMessage{PromptKey: promptKey}
	t.mu.Unlock()

	if oldMsg.ID != 0 {
		go t.removeKeyboard(oldMsg.ID)
	}
}

func (t *TelegramNotifier) removeKeyboard(messageID int64) {
	if t.Token == "" || t.ChatID == "" || messageID == 0 {
		return
	}
	payload := map[string]interface{}{
		"chat_id":    t.ChatID,
		"message_id": messageID,
		"reply_markup": map[string]interface{}{
			"inline_keyboard": [][]map[string]string{},
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	url := fmt.Sprintf("https://api.telegram.org/bot%s/editMessageReplyMarkup", t.Token)
	req, err := http.NewRequestWithContext(t.context(), http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.Client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}

func truncateRunesTail(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[len(runes)-maxRunes:])
}

// Notify sends an alert message with inline buttons to the configured Telegram chat.
func (t *TelegramNotifier) Notify(event NotificationEvent) error {
	if t.Token == "" || t.ChatID == "" {
		return nil
	}

	body := truncateRunesTail(event.Body, 1800)

	headerLine := fmt.Sprintf("Agent in pane <code>%s</code> is paused awaiting human approval:", html.EscapeString(event.PaneID))
	if event.ReviewOnly {
		headerLine = fmt.Sprintf("Agent in pane <code>%s</code> needs your attention in its terminal:", html.EscapeString(event.PaneID))
	} else if strings.Contains(event.Title, "Continue Required") {
		headerLine = fmt.Sprintf("Agent in pane <code>%s</code> is waiting to continue:", html.EscapeString(event.PaneID))
	} else if strings.Contains(strings.ToLower(event.Title), "question") {
		headerLine = fmt.Sprintf("Agent in pane <code>%s</code> asked a question and is waiting for your reply:", html.EscapeString(event.PaneID))
	}

	messageText := telegramAlertHeading + fmt.Sprintf("%s\n\n<pre>%s</pre>",
		headerLine,
		html.EscapeString(body),
	)

	key := paneKey(event.PaneID)
	t.mu.Lock()
	if t.messages == nil {
		t.messages = make(map[string]telegramMessage)
	}
	pending, exists := t.messages[key]
	if !exists {
		pending.PromptKey = event.PromptKey
		t.messages[key] = pending
	}
	t.mu.Unlock()
	if pending.PromptKey != event.PromptKey {
		return nil
	}

	issued := make(map[string]string)
	button := func(label, action string) map[string]string {
		var entropy [16]byte
		_, _ = rand.Read(entropy[:])
		id := hex.EncodeToString(entropy[:])
		issued[id] = action
		return map[string]string{"text": label, "callback_data": id}
	}
	var keyboard [][]map[string]string
	hasURL := false
	switch {
	case event.ReviewOnly || strings.Contains(strings.ToLower(event.Title), "question") && event.PairingURL != "":
		if event.PairingURL != "" {
			hasURL = true
			keyboard = [][]map[string]string{{{"text": "Open Guaita", "url": event.PairingURL}}}
		}
	case len(event.Options) > 0:
		for _, opt := range event.Options {
			icon := map[string]string{"approve": "✓ ", "always": "⚡ ", "reject": "✕ "}[opt.Style]
			if icon == "" {
				icon = "• "
			}
			label := icon + opt.Label
			if len([]rune(label)) > 36 {
				label = string([]rune(label)[:33]) + "..."
			}
			keyboard = append(keyboard, []map[string]string{button(label, opt.Key)})
		}
	case strings.Contains(strings.ToLower(event.Title), "question"):
		keyboard = [][]map[string]string{{button("↵ Send Enter", "enter"), button("⎋ Cancel (Esc)", "esc")}}
	default:
		keyboard = [][]map[string]string{{button("✓ APPROVE (Y)", "approve"), button("✕ REJECT (N)", "reject")}}
	}
	if keyboard == nil {
		keyboard = [][]map[string]string{}
	}

	payload := map[string]interface{}{
		"chat_id":    t.ChatID,
		"text":       messageText,
		"parse_mode": "HTML",
		"reply_markup": map[string]interface{}{
			"inline_keyboard": keyboard,
		},
	}
	messageID, err := t.sendMessage(payload)
	if err != nil && hasURL && strings.Contains(strings.ToLower(err.Error()), "button_url_invalid") {
		// An invalid local or tunnel URL should not suppress the alert itself.
		delete(payload, "reply_markup")
		messageID, err = t.sendMessage(payload)
	}
	if err != nil {
		return err
	}

	t.mu.Lock()
	current := t.messages[key]
	if current.PromptKey != event.PromptKey || t.context().Err() != nil {
		t.mu.Unlock()
		t.removeKeyboard(messageID)
		return nil
	}
	current.ID, current.Text = messageID, messageText
	if current.Resolved == "" {
		current.Actions = issued
	}
	t.messages[key] = current
	t.mu.Unlock()
	if current.Resolved != "" {
		_ = t.Resolve(event.PaneID, event.PromptKey, current.Resolved)
	}

	return nil
}

// DeliveryStatus reports the latest outcome without exposing credentials.
func (t *TelegramNotifier) DeliveryStatus() (acceptedAt, lastError string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.acceptedAt, t.lastError
}

// SendTest sends a test alert without modifying any pending approval.
func (t *TelegramNotifier) SendTest() error {
	_, err := t.sendMessage(map[string]interface{}{
		"chat_id":    t.ChatID,
		"parse_mode": "HTML",
		"text":       telegramAlertHeading + "Telegram accepted delivery to this chat.\n\n✅ <b>TEST NOTIFICATION</b>",
	})
	return err
}

// NotifyTurnFinished sends a status message without approval buttons.
func (t *TelegramNotifier) NotifyTurnFinished(paneID string) error {
	_, err := t.sendMessage(map[string]interface{}{
		"chat_id":    t.ChatID,
		"parse_mode": "HTML",
		"text":       telegramAlertHeading + fmt.Sprintf("Codex finished its turn in pane <code>%s</code>.\n\n✅ <b>TURN COMPLETE</b>", html.EscapeString(paneID)),
	})
	return err
}

func (t *TelegramNotifier) sendMessage(payload map[string]interface{}) (id int64, err error) {
	defer func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if err != nil {
			t.lastError = err.Error()
		} else {
			t.acceptedAt = time.Now().Format(time.RFC3339)
			t.lastError = ""
		}
	}()

	select {
	case <-t.context().Done():
		return 0, fmt.Errorf("Telegram notifications are off")
	default:
	}
	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", t.Token)
	req, err := http.NewRequestWithContext(t.context(), http.MethodPost, endpoint, bytes.NewReader(jsonBytes))
	if err != nil {
		return 0, fmt.Errorf("invalid Telegram bot configuration")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.Client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("could not reach the Telegram API")
	}
	defer resp.Body.Close()

	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&result)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !result.OK || result.Result.MessageID == 0 || decodeErr != nil {
		if result.Description != "" && t.Token != "" {
			description := strings.ReplaceAll(result.Description, t.Token, "[redacted]")
			return 0, fmt.Errorf("Telegram HTTP %d: %s", resp.StatusCode, truncateRunesTail(description, 200))
		}
		return 0, fmt.Errorf("Telegram did not confirm delivery (HTTP %d)", resp.StatusCode)
	}
	return result.Result.MessageID, nil
}

// Resolve replaces an active Telegram keyboard with a permanent action result.
func (t *TelegramNotifier) Resolve(paneID, promptKey, action string) error {
	if t.Token == "" || t.ChatID == "" {
		return nil
	}

	key := paneKey(paneID)
	t.mu.Lock()
	message, ok := t.messages[key]
	if !ok || message.PromptKey != promptKey {
		t.mu.Unlock()
		return nil
	}
	message.Actions = nil
	message.Resolved = action
	t.messages[key] = message
	t.mu.Unlock()
	if message.ID == 0 {
		return nil
	}

	label := "✅ RESPONSE SENT"
	switch strings.ToLower(action) {
	case "approve", "yes", "y":
		label = "✅ APPROVED"
	case "reject", "no", "n":
		label = "❌ REJECTED"
	case "completed", "resolved", "done":
		label = "REQUEST CLOSED"
	case "continue":
		label = "✅ AGENT ADVANCED"
	case "answered":
		label = "✅ ANSWERED"
	case "unconfirmed":
		label = "⚠️ RESPONSE DELIVERY UNCONFIRMED"
	default:
		label = fmt.Sprintf("✅ OPTION SELECTED (%s)", html.EscapeString(action))
	}
	payload := map[string]interface{}{
		"chat_id":    t.ChatID,
		"message_id": message.ID,
		"text":       message.Text + "\n\n<b>" + label + "</b>",
		"parse_mode": "HTML",
		"reply_markup": map[string]interface{}{
			"inline_keyboard": [][]map[string]string{},
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/editMessageText", t.Token)
	req, err := http.NewRequestWithContext(t.context(), http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("invalid Telegram bot configuration")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.Client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the Telegram API")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Telegram resolution update returned HTTP %d", resp.StatusCode)
	}
	return nil
}

type telegramMessageRef struct {
	ID   int64 `json:"message_id"`
	Chat struct {
		ID int64 `json:"id"`
	} `json:"chat"`
}

// callbackAction maps an opaque button ID back to the exact message and issued choice.
func (t *TelegramNotifier) callbackAction(msg *telegramMessageRef, data string) (TelegramAction, bool) {
	if msg == nil || msg.ID == 0 || strconv.FormatInt(msg.Chat.ID, 10) != t.ChatID || t.context().Err() != nil {
		return TelegramAction{}, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for pane, pending := range t.messages {
		if pending.ID == msg.ID && pending.PromptKey != "" && pane != "_default" {
			action, ok := pending.Actions[data]
			return TelegramAction{PaneID: pane, PromptKey: pending.PromptKey, Action: action}, ok
		}
	}
	return TelegramAction{}, false
}

type telegramUpdate struct {
	UpdateID      int64 `json:"update_id"`
	CallbackQuery *struct {
		ID   string `json:"id"`
		Data string `json:"data"`
		From struct {
			ID        int64  `json:"id"`
			FirstName string `json:"first_name"`
		} `json:"from"`
		Message *telegramMessageRef `json:"message"`
	} `json:"callback_query"`
}

type telegramUpdatesResponse struct {
	OK     bool             `json:"ok"`
	Result []telegramUpdate `json:"result"`
}

func (t *TelegramNotifier) pollUpdates() {
	var offset int64 = 0

	for {
		select {
		case <-t.context().Done():
			return
		default:
		}

		url := fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?offset=%d&timeout=5", t.Token, offset)
		req, err := http.NewRequestWithContext(t.context(), http.MethodGet, url, nil)
		if err != nil {
			select {
			case <-t.context().Done():
				return
			case <-time.After(3 * time.Second):
				continue
			}
		}

		resp, err := t.Client.Do(req)
		if err != nil {
			select {
			case <-t.context().Done():
				return
			case <-time.After(3 * time.Second):
				continue
			}
		}

		var data telegramUpdatesResponse
		if err := json.NewDecoder(resp.Body).Decode(&data); err == nil && data.OK {
			for _, u := range data.Result {
				if u.UpdateID >= offset {
					offset = u.UpdateID + 1
				}

				if u.CallbackQuery != nil && t.onAction != nil {
					if !t.isAuthorizedCallback(u.CallbackQuery.From.ID, u.CallbackQuery.Message) {
						t.answerCallbackQuery(u.CallbackQuery.ID, "Unauthorized")
						continue
					}
					action, ok := t.callbackAction(u.CallbackQuery.Message, u.CallbackQuery.Data)
					if !ok {
						t.answerCallbackQuery(u.CallbackQuery.ID, "This approval request is no longer available")
						continue
					}
					if err := t.onAction(t, action); err != nil {
						t.answerCallbackQuery(u.CallbackQuery.ID, err.Error())
					} else {
						t.answerCallbackQuery(u.CallbackQuery.ID, "Response sent")
					}
				}
			}
		}
		resp.Body.Close()
	}
}

func (t *TelegramNotifier) isAuthorizedCallback(fromID int64, msg *telegramMessageRef) bool {
	if msg != nil && strconv.FormatInt(msg.Chat.ID, 10) == t.ChatID {
		return true
	}
	return strconv.FormatInt(fromID, 10) == t.ChatID
}

func (t *TelegramNotifier) answerCallbackQuery(queryID, text string) {
	url := fmt.Sprintf("https://api.telegram.org/bot%s/answerCallbackQuery", t.Token)
	payload := map[string]string{
		"callback_query_id": queryID,
		"text":              text,
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(t.context(), http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if resp, err := t.Client.Do(req); err == nil {
		resp.Body.Close()
	}
}
