package request

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"guaita/internal/questionreply"
)

// LocalSocket only discovers an existing user daemon. Never start or reconfigure it.
func LocalSocket() string {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		dir, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(dir, ".codex")
	}
	path := filepath.Join(home, "app-server-control", "app-server-control.sock")
	if fi, err := os.Stat(path); err == nil && filepath.IsAbs(path) && fi.Mode()&os.ModeSocket != 0 {
		return path
	}
	return ""
}

type CodexDaemon string

func (d CodexDaemon) List(ctx context.Context) ([]ThreadInfo, error) {
	return LoadedThreads(ctx, string(d))
}
func (d CodexDaemon) Link(ctx context.Context, id string, store *Store) (Conversation, error) {
	return connectPinned(ctx, id, func(ctx context.Context) (reconnectable, error) { return LinkThread(ctx, string(d), id, store) })
}
func (t *LocalThread) Metadata() ThreadInfo { return t.Info }

var localGeneration atomic.Uint64

type LocalThread struct {
	closedByProvider bool
	owner            uint64
	Info             ThreadInfo
	rpc              *rpcConnection
	mu               sync.Mutex
	seq              int
	responses        chan rpcMessage
	events           chan struct{}
	done             chan struct{}
	store            *Store

	active  map[string]bool
	issued  map[string]bool
	pending map[string]nativeRequest
}

func dialLocal(ctx context.Context, path, id string, store *Store) (*LocalThread, error) {
	d := websocket.Dialer{HandshakeTimeout: 4 * time.Second, NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	c, _, err := d.DialContext(ctx, "ws://localhost/", nil)
	if err != nil {
		return nil, ErrUnavailable
	}
	c.SetReadLimit(32 << 20)
	t := &LocalThread{owner: localGeneration.Add(1), Info: ThreadInfo{ID: id}, store: store, rpc: &rpcConnection{conn: c}, responses: make(chan rpcMessage, 1), events: make(chan struct{}, 1), done: make(chan struct{}), issued: make(map[string]bool), pending: make(map[string]nativeRequest)}
	go t.read()
	var init struct{ UserAgent string }
	if t.call(ctx, "initialize", map[string]any{"clientInfo": map[string]string{"name": "guaita", "version": "1"}, "capabilities": map[string]bool{"experimentalApi": true}}, &init) != nil || t.rpc.write(map[string]string{"method": "initialized"}) != nil {
		t.Close()
		return nil, ErrUnavailable
	}
	return t, nil
}

// Only queried after Done closes. Reattaching to a loaded thread never starts a turn.
func (t *LocalThread) mayReconnect() bool      { return !t.closedByProvider }
func (t *LocalThread) Close()                  { _ = t.rpc.conn.Close() }
func (t *LocalThread) Done() <-chan struct{}   { return t.done }
func (t *LocalThread) Events() <-chan struct{} { return t.events }
func (t *LocalThread) signal() {
	select {
	case t.events <- struct{}{}:
	default:
	}
}

// One reader and one serialized caller per linked thread. A response timeout
// closes the connection instead of allowing an ambiguous write to be retried.
func (t *LocalThread) call(ctx context.Context, method string, params, out any) error {
	t.seq++
	if err := t.rpc.write(map[string]any{"method": method, "id": t.seq, "params": params}); err != nil {
		return ErrUnavailable
	}
	select {
	case <-ctx.Done():
		t.Close()
		return ErrUnavailable
	case <-time.After(8 * time.Second):
		t.Close()
		return ErrUnavailable
	case <-t.done:
		return ErrUnavailable
	case m := <-t.responses:
		if string(m.ID) != strconv.Itoa(t.seq) || len(m.Error) != 0 || json.Unmarshal(m.Result, out) != nil {
			return ErrUnavailable
		}
		return nil
	}
}

func (t *LocalThread) read() {
	defer func() {
		t.Close()
		close(t.done)
		for _, req := range t.pending {
			t.store.dropOwned(t.owner, req.id)
		}
		t.mu.Lock()
		for id := range t.active {
			t.store.resolveOwned(t.owner, id)
		}
		t.mu.Unlock()
	}()
	for {
		var m rpcMessage
		if t.rpc.conn.ReadJSON(&m) != nil {
			return
		}
		if m.Method == "" {
			select {
			case t.responses <- m:
			default:
				return
			}
			continue
		}
		var p struct {
			ThreadID  string
			RequestID json.RawMessage
			Turn      struct{ ID string }
		}
		if json.Unmarshal(m.Params, &p) != nil || p.ThreadID == "" {
			continue
		}
		if p.ThreadID != t.Info.ID {
			continue
		}
		switch m.Method {
		case "thread/closed":
			t.closedByProvider = true
			return
		case "item/tool/requestUserInput", "item/commandExecution/requestApproval":
			r, respond := codexRequest(m)
			if respond == nil || r.Session != t.Info.ID || t.store == nil {
				continue
			}
			t.pending[string(m.ID)] = nativeRequest{r.ID, r.turn}
			t.store.openOwned(t.owner, r, func(_ context.Context, a Answers) error {
				return t.rpc.write(map[string]any{"id": m.ID, "result": respond(a)})
			})
		case "serverRequest/resolved":
			k := string(p.RequestID)
			if id := t.pending[k].id; id != "" {
				t.store.resolveOwned(t.owner, id)
				delete(t.pending, k)
			}
		case "turn/completed":
			for k, req := range t.pending {
				if req.turn != "" && req.turn == p.Turn.ID {
					t.store.resolveOwned(t.owner, req.id)
					delete(t.pending, k)
				}
			}
		case "item/completed", "turn/started", "thread/status/changed":
		default:
			continue
		}
		t.signal()
	}
}

func (t *LocalThread) loaded(ctx context.Context) ([]string, error) {
	var ids []string
	cursor := ""
	for range 32 {
		params := map[string]any{"limit": 64}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var page struct {
			Data       []string
			NextCursor string
		}
		if err := t.call(ctx, "thread/loaded/list", params, &page); err != nil {
			return nil, err
		}
		ids = append(ids, page.Data...)
		cursor = page.NextCursor
		if cursor == "" {
			return ids, nil
		}
	}
	return nil, ErrUnavailable
}

// LoadedThread keeps host-only metadata out of the public chat catalog.
type LoadedThread struct {
	ThreadInfo
	Cwd, Originator, ParentThreadID string
}

func LoadedThreads(ctx context.Context, path string) ([]ThreadInfo, error) {
	rows, err := loadedMetadata(ctx, path, false)
	if err != nil {
		return nil, err
	}
	var list []ThreadInfo
	for _, row := range rows {
		list = append(list, row.ThreadInfo)
	}
	return list, nil
}

// HistoryCandidates only reads metadata. An incomplete list cannot establish
// a unique match, even if the first page contains an apparently exact title.
func (d CodexDaemon) HistoryCandidates(ctx context.Context) ([]LoadedThread, error) {
	return loadedMetadata(ctx, string(d), true)
}

func loadedMetadata(ctx context.Context, path string, complete bool) ([]LoadedThread, error) {
	t, err := dialLocal(ctx, path, "", nil)
	if err != nil {
		return nil, err
	}
	defer t.Close()
	ids, err := t.loaded(ctx)
	if err != nil {
		return nil, err
	}
	if complete && len(ids) > 64 {
		return nil, ErrUnavailable
	}
	var list []LoadedThread
	for _, id := range ids[:min(len(ids), 64)] {
		var r struct{ Thread LoadedThread }
		if t.call(ctx, "thread/read", map[string]string{"threadId": id}, &r) != nil || r.Thread.ID != id {
			if complete {
				return nil, ErrUnavailable
			}
			continue
		}
		if r.Thread.ParentThreadID == "" {
			list = append(list, r.Thread)
		}
	}
	return list, nil
}

// Only the local administrator can explicitly subscribe to a loaded thread.
func LinkThread(ctx context.Context, path, id string, store *Store) (*LocalThread, error) {
	t, err := dialLocal(ctx, path, id, store)
	if err != nil {
		return nil, err
	}
	ids, err := t.loaded(ctx)
	if err != nil || !slices.Contains(ids, id) || id == "" {
		t.Close()
		return nil, ErrUnavailable
	}

	var r struct {
		Thread ThreadInfo
		Model  string
	}
	if t.call(ctx, "thread/resume", map[string]any{"threadId": id, "excludeTurns": true}, &r) != nil || r.Thread.ID != id {
		t.Close()
		return nil, ErrUnavailable
	}
	t.Info.Name = r.Thread.Name
	t.Info.Model = r.Model
	t.Info.Features = []string{"send", "history", "events", "steer", "questions", "receipts"}
	var catalog struct {
		Data []struct {
			Model  string
			Hidden bool
		}
	}
	if t.call(ctx, "model/list", map[string]any{}, &catalog) == nil {
		for _, m := range catalog.Data {
			if !m.Hidden && m.Model != "" {
				t.Info.Models = append(t.Info.Models, m.Model)
			}
		}
	}
	t.signal()
	return t, nil
}

type threadItem struct {
	ID, Type, Text, Delivery string
	Content                  []struct{ Type, Text string }
	Questions                []struct {
		Title   string
		Options []string
	}
}

func (t *LocalThread) page(ctx context.Context, cursor string) (ChatPage, error) {
	params := map[string]any{"threadId": t.Info.ID, "limit": 8, "itemsView": "full", "deferImages": true, "sortDirection": "desc"}
	if cursor != "" {
		params["cursor"] = cursor
	}
	var r struct {
		Data []struct {
			ID, Status string
			Items      []threadItem
		}
		NextCursor string
	}
	if err := t.call(ctx, "thread/turns/list", params, &r); err != nil {
		return ChatPage{}, err
	}
	page := ChatPage{Cursor: r.NextCursor}
	if len(r.Data) > 0 && r.Data[0].Status == "inProgress" && cursor == "" {
		page.Turn = r.Data[0].ID
	}
	previous := t.active
	if cursor == "" {
		t.active = make(map[string]bool)
	}
	for _, turn := range slices.Backward(r.Data) {
		answered := answeredQuestions(turn.Items)
		for _, item := range turn.Items {
			row := ChatRow{ID: ID(turn.ID, item.ID)}
			switch item.Type {
			case "userMessage":
				row.Role = "user"
				row.Text = userText(item)
				if replies := questionreply.Parse(row.Text); len(replies) > 0 {
					var lines []string
					for _, reply := range replies {
						lines = append(lines, reply.Answer)
					}
					row.Text = strings.Join(lines, "\n")
				}
			case "agentMessage":
				row.Role = "agent"
				row.Text = item.Text
				if item.Delivery == "async" && item.ID != "" && len(item.Questions) > 0 {
					t.projectQuestion(&row, turn.ID, item, answered[item.ID], page.Turn != "" && turn.ID == page.Turn)
				}
			default:
				continue
			}
			if row.Text != "" {
				page.Rows = append(page.Rows, row)
			}
		}
	}
	for key := range previous {
		if !t.active[key] {
			t.store.resolveOwned(t.owner, key)
		}
	}
	raw, _ := json.Marshal(page)
	page.Revision = ID(t.Info.ID, string(raw))
	return page, nil
}
func (t *LocalThread) Page(ctx context.Context, cursor string) (ChatPage, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.page(ctx, cursor)
}

var ErrUnknownDelivery = errors.New("delivery unconfirmed")

func (t *LocalThread) Send(ctx context.Context, revision, nonce, text, model string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if (model != "" && !slices.Contains(t.Info.Models, model)) || strings.TrimSpace(text) == "" || len(text) > 120<<10 || nonce == "" || len(nonce) > 128 {
		return "", ErrInvalid
	}
	p, err := t.page(ctx, "")
	if err != nil || p.Revision != revision || (p.Turn != "" && model != "") {
		return "", ErrUnavailable
	}
	if err := t.store.reserveDelivery(Codex, t.Info.ID, revision, nonce, text); err != nil {
		return "", err
	}
	receipt, err := t.send(ctx, p.Turn, text, model, nonce)
	if errors.Is(err, ErrUnknownDelivery) {
		t.store.markUnconfirmed(Codex, t.Info.ID, revision, nonce, text)
	}
	return receipt, err
}

func (t *LocalThread) send(ctx context.Context, turn, text, model, nonce string) (string, error) {
	params := map[string]any{"threadId": t.Info.ID, "clientUserMessageId": nonce, "input": []any{map[string]string{"type": "text", "text": text}}}
	var result struct {
		TurnID string
		Turn   struct{ ID string }
	}
	method := "turn/start"
	if turn != "" {
		method = "turn/steer"
		params["expectedTurnId"] = turn
	}
	if model != "" {
		params["model"] = model
	}
	if t.call(ctx, method, params, &result) != nil {
		return "", ErrUnknownDelivery
	}
	if turn != "" && result.TurnID == turn {
		return turn, nil
	}
	if turn == "" && result.Turn.ID != "" {
		return result.Turn.ID, nil
	}
	return "", ErrUnknownDelivery
}

// Async questions are agent items, not JSON-RPC requests. Preserve their item
// identity and require the same turn to be running at the point of submission.
func (t *LocalThread) openAsync(turn string, item threadItem, answered map[int]bool) string {
	if t.store == nil {
		return ""
	}
	id := ID(Codex, t.Info.ID, turn, item.ID, "async")
	// A partial answer retires the previous form. Keep each original field
	// index on the wire and reject submissions from an obsolete form.
	if len(answered) > 0 {
		var remaining []string
		for i := range item.Questions {
			if !answered[i] {
				remaining = append(remaining, strconv.Itoa(i))
			}
		}
		id = ID(id, strings.Join(remaining, ","))
	}
	t.active[id] = true
	if t.issued[id] {
		return id
	}
	t.issued[id] = true
	req := Request{ID: id, Source: Codex, Session: t.Info.ID, inTranscript: true}
	for i, q := range item.Questions {
		if answered[i] {
			continue
		}
		question := Question{ID: strconv.Itoa(i), Text: q.Title, Custom: true}
		for _, o := range q.Options {
			question.Options = append(question.Options, Option{Value: o, Label: o})
		}
		req.Questions = append(req.Questions, question)
	}
	t.store.openOwned(t.owner, req, func(ctx context.Context, a Answers) error {
		t.mu.Lock()
		defer t.mu.Unlock()
		p, err := t.page(ctx, "")
		if err != nil || p.Turn != turn || !t.active[id] {
			return ErrUnavailable
		}
		var answers []map[string]string
		for _, q := range req.Questions {
			i, _ := strconv.Atoi(q.ID)
			key, _ := json.Marshal([]any{"request_user_input_async", item.ID, i})
			answers = append(answers, map[string]string{"answer": a[q.ID][0], "question": q.Text, "questionItemId": string(key)})
		}
		raw, _ := json.Marshal(answers)
		text := "<send_user_message_question_reply>\n" + string(raw) + "\n</send_user_message_question_reply>"
		if _, err := t.send(ctx, turn, text, "", id); err != nil {
			return err
		}
		t.store.resolveOwned(t.owner, id)
		t.signal()
		return nil
	})
	return id
}
