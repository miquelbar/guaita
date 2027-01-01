package request

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// BridgeProvider allows an external client to implement the conversation
// contract without linking Go code or exposing a TCP listener.
type BridgeProvider string

func (b BridgeProvider) call(ctx context.Context, route string, input, out any) error {
	path := string(b)
	if !filepath.IsAbs(path) || !privateSocketDirectory(path) {
		return ErrUnavailable
	}
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	verb := "GET"
	var body io.Reader
	if input != nil {
		verb = "POST"
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, verb, "http://localhost/v1/"+route, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return ErrUnavailable
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out)
}
func (b BridgeProvider) List(ctx context.Context) ([]ThreadInfo, error) {
	var list []ThreadInfo
	if b.call(ctx, "sessions", nil, &list) != nil {
		return nil, ErrUnavailable
	}
	ids := map[string]bool{}
	for _, info := range list {
		if info.ID == "" || len(info.ID) > 512 || ids[info.ID] {
			return nil, ErrInvalid
		}
		ids[info.ID] = true
	}
	return list, nil
}
func (b BridgeProvider) Link(ctx context.Context, id string, store *Store) (Conversation, error) {
	if store == nil {
		store = NewStore(nil, nil)
	}
	list, err := b.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, info := range list {
		if info.ID == id {
			return &bridgeChat{store: store, provider: b, info: info, done: make(chan struct{})}, nil
		}
	}
	return nil, ErrUnavailable
}

type bridgeChat struct {
	store    *Store
	provider BridgeProvider
	info     ThreadInfo
	done     chan struct{}
	once     sync.Once
	mu       sync.Mutex
}

func (c *bridgeChat) Metadata() ThreadInfo    { return c.info }
func (c *bridgeChat) Close()                  { c.once.Do(func() { close(c.done) }) }
func (c *bridgeChat) Done() <-chan struct{}   { return c.done }
func (c *bridgeChat) Events() <-chan struct{} { return nil }
func (c *bridgeChat) Page(ctx context.Context, cursor string) (ChatPage, error) {
	var response struct {
		Session string
		ChatPage
	}
	route := "history?" + url.Values{"session": {c.info.ID}, "cursor": {cursor}}.Encode()
	if c.provider.call(ctx, route, nil, &response) != nil || response.Session != c.info.ID || response.Revision == "" {
		return ChatPage{}, ErrUnavailable
	}
	ids := map[string]bool{}
	for _, m := range response.Rows {
		if m.ID == "" || ids[m.ID] || (m.Role != "agent" && m.Role != "user" && m.Role != "terminal") {
			return ChatPage{}, ErrInvalid
		}
		ids[m.ID] = true
	}
	return response.ChatPage, nil
}
func (c *bridgeChat) Send(ctx context.Context, revision, nonce, text, model string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if strings.TrimSpace(text) == "" || len(text) > 120<<10 || nonce == "" || len(nonce) > 128 || (model != "" && !slices.Contains(c.info.Models, model)) {
		return "", ErrInvalid
	}
	p, err := c.Page(ctx, "")
	if err != nil || p.Revision != revision || !slices.Contains(c.info.Features, "send") || (p.Turn != "" && !slices.Contains(c.info.Features, "steer")) {
		return "", ErrUnavailable
	}
	select {
	case <-c.done:
		return "", ErrUnavailable
	default:
	}
	if err := c.store.reserveDelivery("Bridge", c.info.ID, revision, nonce, text); err != nil {
		return "", err
	}
	var ack struct{ Session, Nonce, Receipt string }
	payload := map[string]string{"session": c.info.ID, "revision": revision, "nonce": nonce, "text": text, "model": model, "turn": p.Turn}
	if c.provider.call(ctx, "send", payload, &ack) != nil || ack.Session != c.info.ID || ack.Nonce != nonce || ack.Receipt == "" {
		c.store.markUnconfirmed("Bridge", c.info.ID, revision, nonce, text)
		return "", ErrUnknownDelivery
	}
	return ack.Receipt, nil
}
