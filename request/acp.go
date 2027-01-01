package request

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Each configured client owns one session grant. Neither the command nor
// the working directory is supplied by a browser or a discovery response.
type acpProfile struct {
	Name, Command, Cwd, SessionID string
	Args                          []string
}

func (p acpProfile) source() string { return "ACP/" + p.Name }
func (p acpProfile) info() ThreadInfo {
	return ThreadInfo{ID: p.SessionID, Name: p.Name, Features: []string{"send", "owned-worker"}}
}

func ACPProviders(path string) (map[string]ChatProvider, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm()&0077 != 0 || stat.Size() > 1<<20 {
		return nil, ErrInvalid
	}
	var profiles []acpProfile
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if dec.Decode(&profiles) != nil || dec.Decode(new(any)) != io.EOF || len(profiles) == 0 {
		return nil, ErrInvalid
	}
	providers := map[string]ChatProvider{}
	targets := map[string]bool{}
	names := regexp.MustCompile("^[A-Za-z0-9_-]{1,48}$")
	for _, p := range profiles {
		if !names.MatchString(p.Name) || providers[p.source()] != nil || !filepath.IsAbs(p.Cwd) || !filepath.IsAbs(p.Command) || strings.TrimSpace(p.SessionID) == "" || len(p.SessionID) > 512 || strings.ContainsRune(p.SessionID, 0) {
			return nil, ErrInvalid
		}
		args, _ := json.Marshal(p.Args)
		target := ID(filepath.Clean(p.Command), string(args), filepath.Clean(p.Cwd), p.SessionID)
		if targets[target] {
			return nil, ErrInvalid
		}
		targets[target] = true
		providers[p.source()] = p
	}
	return providers, nil
}
func (p acpProfile) List(context.Context) ([]ThreadInfo, error) { return []ThreadInfo{p.info()}, nil }

type acpMessage struct {
	JSONRPC               string
	ID                    json.RawMessage
	Method                string
	Params, Result, Error json.RawMessage
}
type acpChat struct {
	output   io.ReadCloser
	accepted chan struct{}
	prompt   string
	echo     string
	matched  int
	dirty    bool
	text     strings.Builder
	seen     map[string]bool

	acpProfile
	store        *Store
	cmd          *exec.Cmd
	input        io.WriteCloser
	events, done chan struct{}
	ready        chan struct{}
	mu           sync.Mutex
	phase        string
	generation   string
	sequence     int
	page         ChatPage
	size         int
	boundary     bool
	pending      map[string]string
}

func (p acpProfile) connect(ctx context.Context, id string, store *Store) (*acpChat, error) {
	if id != p.SessionID || store == nil || ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	cmd := exec.Command(p.Command, p.Args...)
	cmd.Dir = p.Cwd
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	var salt [16]byte
	rand.Read(salt[:])
	c := &acpChat{
		acpProfile: p, store: store, cmd: cmd, input: in, output: out,
		events: make(chan struct{}, 1), done: make(chan struct{}), ready: make(chan struct{}),
		phase: "init", generation: hex.EncodeToString(salt[:]), pending: map[string]string{},
	}
	go c.read(out)
	c.mu.Lock()
	err = c.call(1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": struct{}{}})
	c.mu.Unlock()
	if err == nil {
		select {
		case <-ctx.Done():
		case <-c.done:
		case <-c.ready:
			return c, nil
		}
	}
	c.Close()
	return nil, ErrUnavailable
}
func (c *acpChat) Metadata() ThreadInfo    { return c.info() }
func (c *acpChat) Events() <-chan struct{} { return c.events }
func (c *acpChat) Done() <-chan struct{}   { return c.done }
func (c *acpChat) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phase == "closed" {
		return
	}
	c.phase = "closed"
	c.clearRequests()
	c.input.Close()
	c.output.Close()
	c.cmd.Process.Kill()
	close(c.done)
}
func (c *acpChat) clearRequests() {
	for id := range c.pending {
		c.store.Resolve(id)
		delete(c.pending, id)
	}
}
func (c *acpChat) Page(_ context.Context, cursor string) (ChatPage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cursor != "" || c.phase != "live" {
		return ChatPage{}, ErrUnavailable
	}
	c.revise()
	p := c.page
	p.Rows = append([]ChatRow(nil), p.Rows...)
	return p, nil
}
func (c *acpChat) revise() {
	if !c.dirty {
		return
	}
	c.dirty = false
	// Revisions depend on the materialized transcript, never on chunk boundaries.
	raw, _ := json.Marshal(c.page.Rows)
	c.page.Revision = ID(c.source(), c.SessionID, string(raw), c.page.Turn)
}
func (c *acpChat) changed() {
	c.dirty = true
	select {
	case c.events <- struct{}{}:
	default:
	}
}
func (c *acpChat) write(m map[string]any) error {
	m["jsonrpc"] = "2.0"
	timer := time.AfterFunc(3*time.Second, func() { c.cmd.Process.Kill(); c.input.Close() })
	defer timer.Stop()
	return json.NewEncoder(c.input).Encode(m)
}
func (c *acpChat) call(id int, method string, params any) error {
	return c.write(map[string]any{"id": id, "method": method, "params": params})
}
func (c *acpChat) begin(ctx context.Context, rev, nonce, text, model string) (<-chan struct{}, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if model != "" || nonce == "" || len(nonce) > 128 || strings.TrimSpace(text) == "" || len(text) > 120<<10 {
		return nil, ErrInvalid
	}
	c.revise()
	if ctx.Err() != nil || c.phase != "live" || rev != c.page.Revision || c.page.Turn != "" {
		return nil, ErrUnavailable
	}
	if err := c.store.reserveDelivery(c.source(), c.SessionID, rev, nonce, text); err != nil {
		return nil, err
	}
	c.seen = map[string]bool{}
	c.sequence++
	err := c.call(c.sequence, "session/prompt", map[string]any{"sessionId": c.SessionID, "prompt": []map[string]string{{"type": "text", "text": text}}})
	if err != nil {
		c.store.markUnconfirmed(c.source(), c.SessionID, rev, nonce, text)
		c.cmd.Process.Kill()
		return nil, ErrUnknownDelivery
	}
	c.page.Turn = strconv.Itoa(c.sequence)
	c.accepted = make(chan struct{})
	c.prompt = text
	c.echo = ""
	c.matched = 0
	c.changed()
	return c.accepted, nil
}

// Only a matching live update, permission request or prompt result proves
// that the peer processed the turn. Never retry a write on reconnection.
func (c *acpChat) Send(ctx context.Context, rev, nonce, text, model string) (string, error) {
	accepted, err := c.begin(ctx, rev, nonce, text, model)
	if err != nil {
		return "", err
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	select {
	case <-accepted:
		return "", nil
	case <-ctx.Done():
	case <-c.done:
	case <-timer.C:
	}
	select {
	case <-accepted:
		return "", nil
	default:
	}
	c.store.markUnconfirmed(c.source(), c.SessionID, rev, nonce, text)
	// A mobile disconnect does not cancel a running agent. Keep following
	// its updates while refusing another prompt until the turn ends.
	return "", ErrUnknownDelivery
}

func (c *acpChat) accept(echo bool) {
	if c.accepted == nil {
		return
	}
	c.boundary = true
	if !echo {
		c.echo = c.prompt
		c.chunk("user", c.prompt)
		c.boundary = true
	}
	c.prompt = ""
	close(c.accepted)
	c.accepted = nil
	c.changed()
}

func (c *acpChat) read(out io.Reader) {
	defer c.cmd.Wait()
	defer c.Close()
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		var m acpMessage
		if json.Unmarshal(scanner.Bytes(), &m) != nil || m.JSONRPC != "2.0" {
			return
		}
		c.mu.Lock()
		err := c.handle(m)
		c.mu.Unlock()
		if err != nil {
			return
		}
	}
}

func (c *acpChat) handle(m acpMessage) error {
	if c.phase == "closed" {
		return ErrUnavailable
	}
	if m.Method != "" {
		switch m.Method {
		case "session/update":
			if len(m.ID) > 0 {
				return ErrInvalid
			}
			return c.update(m.Params)
		case "session/request_permission":
			return c.permission(m)
		default:
			if len(m.ID) > 0 {
				return c.write(map[string]any{"id": m.ID, "error": map[string]any{"code": -32601, "message": "Unsupported client method"}})
			}
			return nil
		}
	}
	if len(m.Error) > 0 || len(m.Result) == 0 {
		return ErrUnavailable
	}
	switch c.phase {
	case "init":
		var hello struct {
			ProtocolVersion   int
			AgentCapabilities struct{ LoadSession bool }
		}
		if string(m.ID) != "1" || json.Unmarshal(m.Result, &hello) != nil || hello.ProtocolVersion != 1 || !hello.AgentCapabilities.LoadSession {
			return ErrUnavailable
		}
		c.phase = "loading"
		return c.call(2, "session/load", map[string]any{"sessionId": c.SessionID, "cwd": c.Cwd, "mcpServers": []string{}})
	case "loading":
		if string(m.ID) != "2" || m.Result[0] != '{' {
			return ErrUnavailable
		}
		c.phase = "live"
		c.sequence = 2
		c.boundary = true
		c.changed()
		close(c.ready)
	case "live":
		if c.page.Turn == "" || string(m.ID) != c.page.Turn {
			return ErrUnavailable
		}
		var result struct{ StopReason string }
		if json.Unmarshal(m.Result, &result) != nil || result.StopReason == "" {
			return ErrInvalid
		}
		c.accept(false)
		if c.matched > 0 {
			if c.size+c.matched > 16<<20 || len(c.page.Rows) >= 100000 {
				return ErrUnavailable
			}
			c.chunk("user", c.echo[:c.matched])
		}
		c.echo = ""
		c.matched = 0
		c.clearRequests()
		c.page.Turn = ""
		c.boundary = true
		c.changed()
	}
	return nil
}

func (c *acpChat) chunk(role, text string) {
	n := len(c.page.Rows)
	if n == 0 || c.boundary || c.page.Rows[n-1].Role != role {
		c.text.Reset()
		c.page.Rows = append(c.page.Rows, ChatRow{ID: ID(c.source(), c.SessionID, strconv.Itoa(n)), Role: role})
	}
	c.text.WriteString(text)
	c.page.Rows[len(c.page.Rows)-1].Text = c.text.String()
	c.boundary = false
	c.size += len(text)
}
func (c *acpChat) update(raw json.RawMessage) error {
	var params struct {
		SessionID string
		Update    struct {
			SessionUpdate string
			Content       struct{ Type, Text string }
		}
	}
	if json.Unmarshal(raw, &params) != nil || params.SessionID != c.SessionID || c.phase == "init" {
		return ErrUnavailable
	}
	u := params.Update
	role := "agent"
	switch u.SessionUpdate {
	case "user_message_chunk":
		role = "user"
	case "agent_message_chunk":
	case "agent_thought_chunk", "tool_call":
		// Recognize progress without publishing reasoning or tool inputs.
		c.accept(false)
		return nil
	default:
		return nil
	}
	if u.Content.Type != "text" || u.Content.Text == "" {
		return nil
	}
	// Progress can precede the protocol's user echo. Match only the
	// prompt already projected for this turn, even across split chunks.
	// Never deduplicate history, other turns, or agent text by content.
	if role == "user" && c.echo != "" {
		remaining := c.echo[c.matched:]
		if strings.HasPrefix(remaining, u.Content.Text) {
			c.matched += len(u.Content.Text)
			if c.matched == len(c.echo) {
				c.echo = ""
				c.matched = 0
			}
			return nil
		}
		u.Content.Text = c.echo[:c.matched] + u.Content.Text
		c.echo = ""
		c.matched = 0
	}
	if c.size+len(c.prompt)+len(u.Content.Text) > 16<<20 || len(c.page.Rows) >= 100000 {
		return ErrUnavailable
	}
	c.accept(role == "user")
	c.chunk(role, u.Content.Text)
	if c.phase == "live" {
		c.changed()
	}
	return nil
}

func (c *acpChat) permission(m acpMessage) error {
	var p struct {
		SessionID string
		ToolCall  struct{ Title, ToolCallID string }
		Options   []struct{ OptionID, Name, Kind string }
	}
	if c.phase != "live" || c.page.Turn == "" || len(m.ID) == 0 || json.Unmarshal(m.Params, &p) != nil || p.SessionID != c.SessionID || len(p.Options) == 0 || len(p.Options) > 128 || p.ToolCall.Title == "" || p.ToolCall.ToolCallID == "" {
		return ErrUnavailable
	}
	id := ID(c.generation, c.page.Turn, string(m.ID), p.ToolCall.ToolCallID)
	if c.seen[string(m.ID)] || len(c.seen) >= 1024 || string(m.ID) == "null" {
		return ErrInvalid
	}
	c.seen[string(m.ID)] = true
	q := Question{ID: "permission", Text: p.ToolCall.Title}
	seen := map[string]bool{}
	for _, o := range p.Options {
		if o.OptionID == "" || o.Name == "" || seen[o.OptionID] {
			return ErrInvalid
		}
		seen[o.OptionID] = true
		q.Options = append(q.Options, Option{Value: o.OptionID, Label: o.Name, Detail: o.Kind})
	}
	c.accept(false)
	c.pending[id] = string(m.ID)
	c.store.Open(Request{Permission: true, ID: id, Source: c.source(), Session: c.SessionID, Questions: []Question{q}}, func(ctx context.Context, a Answers) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		if ctx.Err() != nil || c.phase != "live" || c.pending[id] == "" {
			return ErrUnavailable
		}
		result := map[string]any{"outcome": map[string]string{"outcome": "selected", "optionId": a[q.ID][0]}}
		if err := c.write(map[string]any{"id": m.ID, "result": result}); err != nil {
			return ErrUnknownDelivery
		}
		delete(c.pending, id)
		c.store.Resolve(id)
		return nil
	})
	return nil
}
