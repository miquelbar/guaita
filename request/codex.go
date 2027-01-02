package request

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const Codex = "Codex"

type nativeRequest struct{ id, turn string }

type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

type rpcConnection struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (c *rpcConnection) write(message any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := c.conn.WriteJSON(message); err != nil {
		_ = c.conn.Close()
		return err
	}
	return nil
}

func RunCodex(ctx context.Context, endpoint *url.URL, token string, store *Store) {
	reconnect(ctx, func(ctx context.Context) error {
		return readCodex(ctx, endpoint, token, store)
	})
}

func readCodex(ctx context.Context, endpoint *url.URL, token string, store *Store) error {
	header := make(http.Header)
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, response, err := dialer.DialContext(ctx, endpoint.String(), header)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	conn.SetReadLimit(8 << 20)
	c := &rpcConnection{conn: conn}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	if err := c.write(map[string]any{"method": "initialize", "id": 1, "params": map[string]any{
		"clientInfo":   map[string]string{"name": "guaita", "version": "1"},
		"capabilities": map[string]bool{"experimentalApi": true},
	}}); err != nil {
		return err
	}
	var init rpcMessage
	if err := conn.ReadJSON(&init); err != nil || string(init.ID) != "1" || len(init.Error) != 0 {
		return errors.New("agent initialization failed")
	}
	if err := c.write(map[string]string{"method": "initialized"}); err != nil {
		return err
	}
	defer store.SetOnline(Codex, false)
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	})
	messages := make(chan rpcMessage)
	readerDone := make(chan struct{})
	defer close(readerDone)
	go func() {
		defer close(messages)
		for {
			var msg rpcMessage
			if conn.ReadJSON(&msg) != nil {
				return
			}
			select {
			case messages <- msg:
			case <-readerDone:
				return
			}
		}
	}()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	// Discovery also covers threads started by another client before we subscribed.
	type discovery struct {
		thread string
		sent   time.Time
	}
	pending := make(map[int]discovery)
	subscribed := make(map[string]bool)
	type nativeKey struct{ thread, id string }
	requests := make(map[nativeKey]nativeRequest)
	var seq = 1
	inventoryPending := false
	cursors := make(map[string]bool)
	ready := false
	call := func(method string, params any, thread string) error {
		seq++
		pending[seq] = discovery{thread, time.Now()}
		return c.write(map[string]any{"method": method, "id": seq, "params": params})
	}
	discover := func() error {
		clear(cursors)
		inventoryPending = true
		return call("thread/loaded/list", map[string]any{}, "")
	}
	if err := discover(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			// Pongs do not prove that the RPC loop is making progress.
			cutoff := time.Now().Add(-15 * time.Second)
			for _, rpc := range pending {
				if rpc.sent.Before(cutoff) {
					return ErrUnavailable
				}
			}
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				return err
			}
			if !inventoryPending {
				if err := discover(); err != nil {
					return err
				}
			}
		case msg, ok := <-messages:
			if !ok {
				return ErrUnavailable
			}
			switch msg.Method {
			case "":
				var id int
				if json.Unmarshal(msg.ID, &id) != nil {
					continue
				}
				rpc, exists := pending[id]
				thread := rpc.thread
				if !exists {
					continue
				}
				delete(pending, id)
				if thread != "" {
					if len(msg.Error) != 0 {
						delete(subscribed, thread)
					}
					continue
				}
				var list struct {
					Data       []string
					NextCursor string
				}
				if len(msg.Error) != 0 || json.Unmarshal(msg.Result, &list) != nil {
					return errors.New("agent session discovery failed")
				}
				inventoryPending = list.NextCursor != ""
				if inventoryPending {
					if cursors[list.NextCursor] || len(cursors) >= 1024 {
						return errors.New("invalid session inventory cursor")
					}
					cursors[list.NextCursor] = true
					if err := call("thread/loaded/list", map[string]string{"cursor": list.NextCursor}, ""); err != nil {
						return err
					}
				}
				if !ready {
					store.SetOnline(Codex, true)
					ready = true
				}
				for _, thread := range list.Data {
					if thread != "" && !subscribed[thread] {
						subscribed[thread] = true
						if err := call("thread/resume", map[string]any{"threadId": thread, "excludeTurns": true}, thread); err != nil {
							return err
						}
					}
				}
			case "item/tool/requestUserInput", "item/commandExecution/requestApproval":
				if r, response := codexRequest(msg); response != nil {
					key := nativeKey{r.Session, string(msg.ID)}
					requests[key] = nativeRequest{r.ID, r.turn}
					id := msg.ID
					store.Open(r, func(_ context.Context, answers Answers) error {
						return c.write(map[string]any{"id": id, "result": response(answers)})
					})
				}
			case "serverRequest/resolved", "thread/closed", "turn/completed":
				var resolved struct {
					Turn      struct{ ID string }
					ThreadID  string
					RequestID json.RawMessage
				}
				if json.Unmarshal(msg.Params, &resolved) != nil {
					continue
				}
				if msg.Method != "serverRequest/resolved" {
					closed := msg.Method == "thread/closed"
					if closed {
						delete(subscribed, resolved.ThreadID)
					}
					for key, req := range requests {
						if key.thread == resolved.ThreadID && (closed || req.turn != "" && resolved.Turn.ID == req.turn) {
							store.Resolve(req.id)
							delete(requests, key)
						}
					}
				} else {
					key := nativeKey{resolved.ThreadID, string(resolved.RequestID)}
					store.Resolve(requests[key].id)
					delete(requests, key)
				}
			}
		}
	}
}

func codexRequest(msg rpcMessage) (Request, func(Answers) any) {
	if msg.Method == "item/commandExecution/requestApproval" {
		if r, ok := codexCommandApproval(msg); ok {
			return r, func(values Answers) any { return map[string]string{"decision": values["decision"][0]} }
		}
		return Request{}, nil
	}
	if r, ok := codexQuestion(msg); ok {
		return r, func(values Answers) any {
			type answer struct {
				Answers []string `json:"answers"`
			}
			encoded := make(map[string]answer, len(values))
			for key, value := range values {
				encoded[key] = answer{Answers: value}
			}
			return map[string]any{"answers": encoded}
		}
	}
	return Request{}, nil
}

func codexCommandApproval(msg rpcMessage) (Request, bool) {
	var p struct {
		ThreadID               string
		ItemID                 string
		TurnID                 string
		Command                string
		Cwd                    string
		Reason                 string
		AvailableDecisions     []json.RawMessage
		NetworkApprovalContext *struct{ Host, Protocol string }
		AdditionalPermissions  *json.RawMessage
	}
	if len(msg.ID) == 0 || string(msg.ID) == "null" ||
		json.Unmarshal(msg.Params, &p) != nil || p.ThreadID == "" || p.AdditionalPermissions != nil {
		return Request{}, false
	}
	var title, description string
	if p.NetworkApprovalContext != nil && p.NetworkApprovalContext.Host != "" {
		title = "Network access request"
		description = strings.TrimSpace(p.NetworkApprovalContext.Protocol + " " + p.NetworkApprovalContext.Host)
	} else if p.Command != "" && p.Cwd != "" {
		title = "Command approval"
		description = p.Command + "\nWorking directory: " + p.Cwd
	} else {
		return Request{}, false
	}
	if p.Reason != "" {
		description += "\n" + p.Reason
	}
	if p.AvailableDecisions == nil {
		p.AvailableDecisions = []json.RawMessage{json.RawMessage(`"accept"`), json.RawMessage(`"decline"`)}
	}
	q := Question{ID: "decision", Header: title, Text: description}
	for _, decision := range p.AvailableDecisions {
		switch string(decision) {
		case `"accept"`:
			q.Options = append(q.Options, Option{Value: "accept", Label: "Allow once"})
		case `"decline"`:
			q.Options = append(q.Options, Option{Value: "decline", Label: "Deny"})
		case `"cancel"`:
			q.Options = append(q.Options, Option{Value: "cancel", Label: "Cancel request"})
		}
	}
	id := ID(Codex, p.ThreadID, p.TurnID, p.ItemID, string(msg.ID))
	return Request{turn: p.TurnID, Permission: true, ID: id, Source: Codex, Session: p.ThreadID, Questions: []Question{q}}, len(q.Options) > 0
}

func codexQuestion(msg rpcMessage) (Request, bool) {
	var params struct {
		ThreadID  string
		TurnID    string
		ItemID    string
		Questions []struct {
			ID       string
			Header   string
			Question string
			IsOther  bool
			Options  []struct {
				Label       string
				Description string
			}
		}
	}
	if len(msg.ID) == 0 || string(msg.ID) == "null" ||
		json.Unmarshal(msg.Params, &params) != nil || params.ThreadID == "" || len(params.Questions) == 0 {
		return Request{}, false
	}
	r := Request{turn: params.TurnID, ID: ID(Codex, params.ThreadID, params.TurnID, params.ItemID, string(msg.ID)), Source: Codex, Session: params.ThreadID}
	seen := make(map[string]bool, len(params.Questions))
	for _, q := range params.Questions {
		if q.ID == "" || q.Question == "" || seen[q.ID] {
			return Request{}, false
		}
		seen[q.ID] = true
		next := Question{ID: q.ID, Header: q.Header, Text: q.Question, Custom: q.IsOther || len(q.Options) == 0}
		for _, option := range q.Options {
			next.Options = append(next.Options, Option{Value: option.Label, Label: option.Label, Detail: option.Description})
		}
		r.Questions = append(r.Questions, next)
	}
	return r, true
}
