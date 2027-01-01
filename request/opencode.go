package request

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const OpenCode = "OpenCode"

type openCodeSource struct {
	endpoint  *url.URL
	directory string
	password  string
	client    *http.Client
	store     *Store
}

func RunOpenCode(ctx context.Context, endpoint *url.URL, directory, password string, store *Store) {
	s := openCodeSource{
		endpoint: endpoint, directory: directory, password: password, store: store,
		client: &http.Client{
			Transport:     &http.Transport{ResponseHeaderTimeout: 8 * time.Second, IdleConnTimeout: 30 * time.Second},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	defer s.client.CloseIdleConnections()
	reconnect(ctx, s.stream)
}

func (s openCodeSource) call(ctx context.Context, method, path string, body any) (*http.Response, error) {
	u := *s.endpoint
	u.Path = strings.TrimRight(u.Path, "/") + path
	if s.directory != "" {
		u.RawQuery = url.Values{"directory": {s.directory}}.Encode()
	}
	var content io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		content = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), content)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.password != "" {
		req.SetBasicAuth("opencode", s.password)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && !(method == http.MethodPost && strings.HasSuffix(path, "/prompt_async") && resp.StatusCode == http.StatusNoContent) {
		resp.Body.Close()
		return nil, ErrUnavailable
	}
	return resp, nil
}

type openCodeQuestion struct {
	ID        string
	SessionID string
	Questions []struct {
		Question string
		Header   string
		Multiple bool
		Custom   *bool
		Options  []struct {
			Label       string
			Description string
		}
	}
}

type openCodePermission struct {
	ID         string
	SessionID  string
	Permission string
	Patterns   []string
	Metadata   map[string]json.RawMessage
}

func (s openCodeSource) stream(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := s.call(ctx, http.MethodGet, "/event", nil)
	if err != nil {
		return err
	}
	defer stream.Body.Close()
	watchdog := time.AfterFunc(50*time.Second, cancel)
	defer watchdog.Stop()
	reader := bufio.NewScanner(stream.Body)
	reader.Buffer(make([]byte, 4096), 8<<20)
	var data []string
	ready := false
	for reader.Scan() {
		watchdog.Reset(50 * time.Second)
		line := reader.Text()
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
		if line != "" || len(data) == 0 {
			continue
		}
		var event struct {
			Type       string
			Properties json.RawMessage
		}
		err := json.Unmarshal([]byte(strings.Join(data, "\n")), &event)
		data = nil
		if err != nil {
			continue
		}
		if event.Type == "server.connected" && !ready {
			// The stream is subscribed before inventory. Follow-up events are read in order.
			if err := s.inventory(ctx, cancel); err != nil {
				return err
			}
			ready = true
			defer s.store.SetOnline(OpenCode, false)
		}
		if !ready {
			continue
		}
		switch event.Type {
		case "question.asked":
			var q openCodeQuestion
			if json.Unmarshal(event.Properties, &q) == nil {
				s.openQuestion(ctx, cancel, q)
			}
		case "permission.asked":
			var p openCodePermission
			if json.Unmarshal(event.Properties, &p) == nil {
				s.openPermission(ctx, cancel, p)
			}
		case "question.replied", "question.rejected", "permission.replied":
			var resolved struct{ RequestID string }
			if json.Unmarshal(event.Properties, &resolved) == nil {
				kind, _, _ := strings.Cut(event.Type, ".")
				s.store.Resolve(ID(OpenCode, kind, resolved.RequestID))
			}
		}
	}
	return reader.Err()
}

func (s openCodeSource) inventory(ctx context.Context, cancel context.CancelFunc) error {
	ctxLoad, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	var questions []openCodeQuestion
	var permissions []openCodePermission
	for path, values := range map[string]any{"/question": &questions, "/permission": &permissions} {
		resp, err := s.call(ctxLoad, http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(values)
		resp.Body.Close()
		if err != nil {
			return err
		}
	}
	s.store.SetOnline(OpenCode, true)
	for _, q := range questions {
		s.openQuestion(ctx, cancel, q)
	}
	for _, p := range permissions {
		s.openPermission(ctx, cancel, p)
	}
	return nil
}

func (s openCodeSource) openQuestion(ctx context.Context, cancel context.CancelFunc, q openCodeQuestion) {
	if q.ID == "" || q.SessionID == "" || len(q.Questions) == 0 {
		return
	}
	r := Request{ID: ID(OpenCode, "question", q.ID), Source: OpenCode, Session: q.SessionID}
	for index, question := range q.Questions {
		item := Question{
			ID: strconv.Itoa(index), Header: question.Header, Text: question.Question,
			Multiple: question.Multiple, Custom: question.Custom == nil || *question.Custom,
		}
		for _, option := range question.Options {
			item.Options = append(item.Options, Option{Value: option.Label, Label: option.Label, Detail: option.Description})
		}
		r.Questions = append(r.Questions, item)
	}
	s.store.Open(r, func(_ context.Context, answers Answers) error {
		ordered := make([][]string, len(r.Questions))
		for i, question := range r.Questions {
			ordered[i] = answers[question.ID]
		}
		return s.reply(ctx, cancel, r, "/question", q.ID, map[string]any{"answers": ordered})
	})
}

func (s openCodeSource) openPermission(ctx context.Context, cancel context.CancelFunc, p openCodePermission) {
	if p.ID == "" || p.SessionID == "" || p.Permission == "" {
		return
	}
	details := append([]string{p.Permission}, p.Patterns...)
	if len(p.Metadata) > 0 {
		if raw, err := json.MarshalIndent(p.Metadata, "", "  "); err == nil {
			details = append(details, string(raw))
		}
	}
	r := Request{
		Permission: true, ID: ID(OpenCode, "permission", p.ID), Source: OpenCode, Session: p.SessionID,
		Questions: []Question{{
			ID: "decision", Header: "Permission request",
			Text:    strings.Join(details, "\n"),
			Options: []Option{{Value: "once", Label: "Allow once"}, {Value: "reject", Label: "Deny"}},
		}},
	}
	s.store.Open(r, func(_ context.Context, answers Answers) error {
		return s.reply(ctx, cancel, r, "/permission", p.ID, map[string]string{"reply": answers["decision"][0]})
	})
}

func (s openCodeSource) reply(ctx context.Context, cancel context.CancelFunc, r Request, path, id string, body any) error {
	if strings.ContainsAny(id, "/\\%") || id == "." || id == ".." {
		return ErrUnavailable
	}
	ctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	resp, err := s.call(ctx, http.MethodPost, path+"/"+id+"/reply", body)
	if err == nil {
		var acknowledged bool
		err = json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&acknowledged)
		resp.Body.Close()
		if err == nil && acknowledged {
			s.store.Resolve(r.ID)
			return nil
		}
	}
	cancel()
	return errors.New("agent did not confirm the response")
}
