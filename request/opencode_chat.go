package request

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// OpenCodeChat reuses the configured server, credentials and directory. It
// never accepts a URL from a browser or follows redirects to another instance.
func OpenCodeChat(endpoint *url.URL, directory, password string) ChatProvider {
	return &openCodeSource{endpoint: endpoint, directory: directory, password: password, client: &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{IdleConnTimeout: 30 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

var openSessionID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,160}$`)

func (s *openCodeSource) getJSON(ctx context.Context, path string, out any) error {
	resp, err := s.call(ctx, "GET", path, nil)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, 24<<20)).Decode(out)
}
func (s *openCodeSource) List(ctx context.Context) ([]ThreadInfo, error) {
	var sessions []struct{ ID, Title, ParentID string }
	if s.getJSON(ctx, "/session", &sessions) != nil {
		return nil, ErrUnavailable
	}
	var out []ThreadInfo
	for _, item := range sessions {
		if item.ParentID == "" && openSessionID.MatchString(item.ID) {
			out = append(out, ThreadInfo{ID: item.ID, Name: item.Title})
		}
	}
	return out, nil
}

type openChat struct {
	source       *openCodeSource
	store        *Store
	info         ThreadInfo
	mu           sync.Mutex
	lastRevision string
	claims       map[string]bool
	done         chan struct{}
	once         sync.Once
}

func (s *openCodeSource) Link(ctx context.Context, id string, store *Store) (Conversation, error) {
	items, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, info := range items {
		if info.ID != id {
			continue
		}
		info.Features = []string{"send", "history", "questions", "transport acknowledgement"}
		var providers struct {
			Connected []string
			All       []struct {
				ID     string
				Models map[string]json.RawMessage
			}
		}
		if s.getJSON(ctx, "/provider", &providers) == nil {
			for _, p := range providers.All {
				if slices.Contains(providers.Connected, p.ID) {
					for name := range p.Models {
						info.Models = append(info.Models, p.ID+"/"+name)
					}
				}
			}
			slices.Sort(info.Models)
		}
		return &openChat{source: s, store: store, info: info, claims: make(map[string]bool), done: make(chan struct{})}, nil
	}
	return nil, ErrUnavailable
}
func (c *openChat) Metadata() ThreadInfo    { return c.info }
func (c *openChat) Close()                  { c.once.Do(func() { close(c.done) }) }
func (c *openChat) Done() <-chan struct{}   { return c.done }
func (c *openChat) Events() <-chan struct{} { return nil }
func (c *openChat) Page(ctx context.Context, cursor string) (ChatPage, error) {
	if cursor != "" {
		return ChatPage{}, ErrInvalid
	}
	var data []struct {
		Info  struct{ ID, SessionID, Role string }
		Parts []struct {
			Type, Text         string
			Synthetic, Ignored bool
		}
	}
	if c.source.getJSON(ctx, "/session/"+c.info.ID+"/message", &data) != nil {
		return ChatPage{}, ErrUnavailable
	}
	var p ChatPage
	for _, m := range data {
		if m.Info.SessionID != c.info.ID || m.Info.ID == "" {
			return ChatPage{}, ErrUnavailable
		}
		role := m.Info.Role
		if role == "assistant" {
			role = "agent"
		} else if role != "user" {
			continue
		}
		var text []string
		for _, part := range m.Parts {
			if part.Type == "text" && !part.Synthetic && !part.Ignored {
				text = append(text, part.Text)
			}
		}
		if len(text) > 0 {
			p.Rows = append(p.Rows, ChatRow{ID: m.Info.ID, Role: role, Text: strings.Join(text, "\n")})
		}
	}
	raw, _ := json.Marshal(p.Rows)
	p.Revision = ID(c.info.ID, string(raw))
	return p, nil
}
func (c *openChat) Send(ctx context.Context, rev, nonce, text, model string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-c.done:
		return "", ErrUnavailable
	default:
	}
	if nonce == "" || len(nonce) > 128 || c.claims[nonce] || len(c.claims) >= 4096 || strings.TrimSpace(text) == "" || len(text) > 120<<10 {
		return "", ErrInvalid
	}
	p, err := c.Page(ctx, "")
	if err != nil || rev != p.Revision || c.lastRevision == rev || c.store.HasSession(OpenCode, c.info.ID) {
		return "", ErrUnavailable
	}
	body := map[string]any{"parts": []any{map[string]string{"type": "text", "text": text}}}
	if model != "" {
		if !slices.Contains(c.info.Models, model) {
			return "", ErrInvalid
		}
		provider, name, _ := strings.Cut(model, "/")
		body["model"] = map[string]string{"providerID": provider, "modelID": name}
	}
	c.claims[nonce] = true
	c.lastRevision = rev
	resp, err := c.source.call(ctx, "POST", "/session/"+c.info.ID+"/prompt_async", body)
	if err != nil {
		return "", ErrUnknownDelivery
	}
	resp.Body.Close()
	return "", nil
}
