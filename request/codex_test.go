package request

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"
)

func TestCodexApprovalOnlyOffersExplicitSingleRequestChoices(t *testing.T) {
	message := rpcMessage{
		Method: "item/commandExecution/requestApproval", ID: json.RawMessage("5"),
		Params: json.RawMessage(`{"threadId":"fixture-thread","itemId":"fixture-item","turnId":"fixture-turn",
			"command":"printf fictional","cwd":"/workspace","availableDecisions":["acceptForSession","decline"]}`),
	}
	r, encode := codexRequest(message)
	if encode == nil || len(r.Questions) != 1 || len(r.Questions[0].Options) != 1 ||
		r.Questions[0].Options[0].Value != "decline" {
		t.Fatalf("unexpected approval choices: %+v", r.Questions)
	}
	got, err := json.Marshal(encode(Answers{"decision": {"decline"}}))
	if err != nil || string(got) != `{"decision":"decline"}` {
		t.Fatalf("invalid wire decision: %s (%v)", got, err)
	}
}

func TestCodexQuestionOnSecondInventoryPage(t *testing.T) {
	for _, event := range []string{"serverRequest/resolved", "turn/completed"} {
		t.Run(event, func(t *testing.T) { checkCompletion(t, event) })
	}
}

func checkCompletion(t *testing.T, event string) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	replies := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			var m rpcMessage
			if conn.ReadJSON(&m) != nil {
				return
			}
			switch m.Method {
			case "initialize":
				conn.WriteJSON(map[string]any{"id": m.ID, "result": map[string]string{}})
			case "thread/loaded/list":
				var page struct{ Cursor string }
				json.Unmarshal(m.Params, &page)
				rows := map[string]any{"data": []string{"thread-a"}, "nextCursor": "page2"}
				if page.Cursor == "page2" {
					rows = map[string]any{"data": []string{"thread-b"}}
				}
				conn.WriteJSON(map[string]any{"id": m.ID, "result": rows})
			case "thread/resume":
				conn.WriteJSON(map[string]any{"id": m.ID, "result": map[string]string{}})
				if strings.Contains(string(m.Params), "thread-b") {
					conn.WriteJSON(map[string]any{"id": 71, "method": "item/tool/requestUserInput", "params": map[string]any{"threadId": "thread-b", "turnId": "turn", "itemId": "item", "questions": []any{map[string]string{"id": "color", "question": "Which color?"}}}})
				}
			case "":
				replies <- string(m.Result)
				conn.WriteJSON(map[string]any{"id": 72, "method": "item/tool/requestUserInput", "params": map[string]any{"threadId": "thread-b", "turnId": "next", "itemId": "new", "questions": []any{map[string]string{"id": "size", "question": "Which size?"}}}})
				conn.WriteJSON(map[string]any{"method": event, "params": map[string]any{"threadId": "thread-b", "requestId": 71, "turn": map[string]string{"id": "turn"}}})
			}
		}
	}))
	defer server.Close()
	u, _ := url.Parse("ws" + strings.TrimPrefix(server.URL, "http"))
	store := NewStore([]string{Codex}, nil)
	go readCodex(ctx, u, "", store)
	submitted := false
	for {
		snapshot, changed := store.Watch()
		if len(snapshot.Requests) == 1 && !submitted {
			q := snapshot.Requests[0]
			if q.Session != "thread-b" || store.Submit(ctx, q.ID, Answers{"color": {"Blue"}}) != nil {
				t.Fatal("wrong session or response rejected")
			}
			submitted = true
		}
		if submitted && len(snapshot.Requests) == 1 && snapshot.Requests[0].turn == "next" {
			select {
			case answer := <-replies:
				if answer != `{"answers":{"color":{"answers":["Blue"]}}}` {
					t.Fatal(answer)
				}
			case <-ctx.Done():
				t.Fatal("answer missing")
			}
			return
		}
		select {
		case <-changed:
		case <-ctx.Done():
			t.Fatal("question lifecycle incomplete")
		}
	}
}

func TestMissingResolutionAndLateReplay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := NewStore([]string{Codex}, nil)
		store.SetOnline(Codex, true)
		r := Request{Source: Codex, Session: "sample", turn: "first", ID: "one", Questions: []Question{{ID: "a", Custom: true}}}
		replies := 0
		send := func(context.Context, Answers) error { replies++; return nil }
		store.Open(r, send)
		answers := Answers{"a": {"example"}}
		if err := store.Submit(t.Context(), r.ID, answers); err != nil {
			t.Fatal(err)
		}
		time.Sleep(14 * time.Second)
		if !store.HasSession(Codex, r.Session) {
			t.Fatal("released too early")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		state, _ := store.Watch()
		if store.HasSession(Codex, r.Session) || state.Requests[0].State != "unconfirmed" {
			t.Fatal("lost confirmation blocked the session")
		}
		store.Resolve(r.ID)
		store.Open(r, send)
		if store.Submit(t.Context(), r.ID, answers) == nil || replies != 1 {
			t.Fatal("replayed a resolved form")
		}
		r.ID = "two"
		r.turn = "second"
		store.Open(r, send)
		if !store.HasSession(Codex, r.Session) {
			t.Fatal("successor lost")
		}
	})
}
