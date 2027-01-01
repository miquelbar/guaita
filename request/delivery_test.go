package request

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"guaita/config"
)

func TestDeliveryAcrossProviders(t *testing.T) {
	for _, adapter := range []string{"bridge", "open", "local"} {
		for _, scenario := range []string{"same-nonce", "different-nonces", "relink", "pending-question", "other-source"} {
			t.Run(adapter+"/"+scenario, func(t *testing.T) {
				var writes atomic.Int32
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch r.URL.Path {
					case "/v1/sessions", "/session":
						fmt.Fprint(w, `[{"id":"fixture","features":["send"]}]`)
					case "/provider":
						fmt.Fprint(w, `{}`)
					case "/v1/history":
						fmt.Fprint(w, `{"session":"fixture","revision":"r1","rows":[]}`)
					case "/session/fixture/message":
						fmt.Fprint(w, `[]`)
					case "/v1/send":
						var req map[string]string
						json.NewDecoder(r.Body).Decode(&req)
						writes.Add(1)
						fmt.Fprintf(w, `{"session":"fixture","nonce":%q,"receipt":"accepted"}`, req["nonce"])
					case "/session/fixture/prompt_async":
						writes.Add(1)
						w.WriteHeader(204)
					default:
						t.Error("unexpected route")
					}
				})
				var provider ChatProvider
				source := "Bridge"
				if adapter == "local" {
					source = Codex
					provider = CodexDaemon(deliveryDaemonFixture(t, &writes, false))
				} else if adapter == "bridge" {
					provider = BridgeProvider(fixtureSocket(t, handler))
				} else {
					srv := httptest.NewServer(handler)
					defer srv.Close()
					u, _ := url.Parse(srv.URL)
					provider = OpenCodeChat(u, "", "")
					source = OpenCode
				}
				store := NewStore([]string{source, "Other"}, nil)
				store.SetOnline(source, true)
				store.SetOnline("Other", true)
				ctx := t.Context()
				link := func() Conversation {
					c, err := provider.Link(ctx, "fixture", store)
					if err != nil {
						t.Fatal(err)
					}
					return c
				}
				c := link()
				defer c.Close()
				page, err := c.Page(ctx, "")
				if err != nil {
					t.Fatal(err)
				}
				want := int32(1)
				send := func(c Conversation, n string) { c.Send(ctx, page.Revision, n, "sample text", "") }
				switch scenario {
				case "relink":
					send(c, "a")
					c.Close()
					d := link()
					defer d.Close()
					send(d, "a")
				case "pending-question", "other-source":
					if scenario == "other-source" {
						source = "Other"
					} else {
						want = 0
					}
					store.Open(Request{ID: "ask", Session: "fixture", Source: source, Questions: []Question{{ID: "q", Text: "Sample?"}}}, nil)
					send(c, "a")
				default:
					var wg sync.WaitGroup
					start := make(chan struct{})
					for i := range 2 {
						n := "a"
						if scenario == "different-nonces" && i == 1 {
							n = "b"
						}
						wg.Add(1)
						go func() { defer wg.Done(); <-start; send(c, n) }()
					}
					close(start)
					wg.Wait()
				}
				if got := writes.Load(); got != want {
					t.Errorf("provider writes=%d expected=%d", got, want)
				}
			})
		}
	}
}

func TestOneQuestionTwoResponders(t *testing.T) {
	s := NewStore([]string{"demo"}, nil)
	s.SetOnline("demo", true)
	var calls atomic.Int32
	s.Open(Request{ID: "q", Session: "sample", Source: "demo", Questions: []Question{{ID: "a", Custom: true}}}, func(context.Context, Answers) error { calls.Add(1); return nil })
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); s.Submit(t.Context(), "q", Answers{"a": {"ok"}}) }()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func deliveryDaemonFixture(t *testing.T, writes *atomic.Int32, question bool) string {
	return fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			if len(m.ID) == 0 {
				continue
			}
			result := "{}"
			switch m.Method {
			case "thread/loaded/list":
				result = `{"data":["fixture"]}`
			case "thread/resume":
				result = `{"thread":{"id":"fixture"}}`
			case "thread/turns/list":
				result = `{"data":[]}`
				if question {
					result = `{"data":[{"id":"turn","status":"inProgress","items":[{"id":"item","type":"agentMessage","delivery":"async","text":"Pick a color","questions":[{"title":"Pick a color"}]}]}]}`
				}
			case "turn/start":
				writes.Add(1)
				result = `{"turn":{"id":"turn"}}`
			}
			if conn.WriteJSON(map[string]any{"id": m.ID, "result": json.RawMessage(result)}) != nil {
				return
			}
		}
	}))
}

func TestQuestionOwnershipAcrossRelink(t *testing.T) {
	for _, overlap := range []bool{false, true} {
		t.Run(fmt.Sprint(overlap), func(t *testing.T) {
			var writes atomic.Int32
			path := deliveryDaemonFixture(t, &writes, true)
			store := NewStore([]string{Codex}, nil)
			store.SetOnline(Codex, true)
			link := func() *LocalThread {
				c, err := LinkThread(t.Context(), path, "fixture", store)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := c.Page(t.Context(), ""); err != nil {
					t.Fatal(err)
				}
				return c
			}
			prev := link()
			if !store.HasSession(Codex, "fixture") {
				t.Fatal("no initial form")
			}
			_, changed := store.Watch()
			// Simulate a previous connection retiring after its replacement
			// has already received the same question.
			if overlap {
				prev.mu.Lock()
			}
			prev.Close()
			<-prev.Done()
			waitCleanup := func() {
				select {
				case <-changed:
				case <-time.After(time.Second):
					t.Fatal("cleanup not observed")
				}
			}
			if !overlap {
				waitCleanup()
			}
			next := link()
			defer next.Close()
			if overlap {
				prev.mu.Unlock()
				waitCleanup()
			}
			for range 3 {
				page, err := next.Page(t.Context(), "")
				if err != nil || len(page.Rows) != 1 || page.Rows[0].QuestionState != "pending" {
					t.Fatal("fixture invalid")
				}
			}
			_, forms, _ := store.ChatQuestions(Codex, "fixture")
			if len(forms) != 1 {
				t.Errorf("provider pending after 3 refreshes, actionable forms=%d", len(forms))
			}
		})
	}
}

func TestDeliverySurvivesProcessRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile")
	open := func() (*Store, *config.ProfileStore) {
		profile, err := config.OpenProfileStore(path)
		if err != nil {
			t.Fatal(err)
		}
		s := NewStore(nil, nil)
		if err := s.RestoreDeliveries(profile); err != nil {
			t.Fatal(err)
		}
		return s, profile
	}
	s, profile := open()
	if err := s.reserveDelivery("one", "thread", "base", "first", "message"); err != nil {
		t.Fatal(err)
	}
	profile.Close()
	s, profile = open()
	defer profile.Close()
	if s.reserveDelivery("one", "thread", "new", "first", "message") == nil || s.reserveDelivery("one", "thread", "base", "second", "message") == nil {
		t.Fatal("delivery replayed after restart")
	}
	if s.reserveDelivery("two", "thread", "base", "first", "message") != nil || s.reserveDelivery("one", "thread", "new", "second", "message") != nil {
		t.Fatal("new revision or independent provider blocked")
	}
}

func TestBridgeFailureAllowsDifferentMessageWithoutReplay(t *testing.T) {
	var calls atomic.Int32
	path := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/sessions":
			fmt.Fprint(w, `[{"id":"one","features":["send"]}]`)
		case "/v1/history":
			fmt.Fprint(w, `{"session":"one","revision":"current","rows":[]}`)
		case "/v1/send":
			if calls.Add(1) == 1 {
				w.WriteHeader(503)
			} else {
				fmt.Fprint(w, `{"session":"one","nonce":"b","receipt":"ok"}`)
			}
		}
	}))
	ctx := t.Context()
	c, e := BridgeProvider(path).Link(ctx, "one", nil)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.Send(ctx, "current", "a", "first", ""); e != ErrUnknownDelivery {
		t.Fatal("setup", e)
	}
	if _, err := c.Send(ctx, "current", "other", "first", ""); err != ErrUnavailable || calls.Load() != 1 {
		t.Fatal("duplicate")
	}
	_, e = c.Send(ctx, "current", "b", "a different text", "")
	if e != nil || calls.Load() != 2 {
		t.Errorf("new text after 503: %v, requests %d", e, calls.Load())
	}
}

func TestUnconfirmedDeliverySurvivesRestart(t *testing.T) {
	profile, err := config.OpenProfileStore(filepath.Join(t.TempDir(), "profile"))
	if err != nil {
		t.Fatal(err)
	}
	defer profile.Close()
	open := func() *Store {
		s := NewStore(nil, nil)
		if err := s.RestoreDeliveries(profile); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	if err = s.reserveDelivery("source", "one", "base", "a", "example"); err != nil {
		t.Fatal(err)
	}
	s.markUnconfirmed("source", "one", "base", "a", "example")
	s = open()
	if s.reserveDelivery("source", "one", "base", "b", "example") == nil || s.reserveDelivery("source", "one", "new", "a", "different") == nil {
		t.Fatal("replayed uncertain write")
	}
	if err = s.reserveDelivery("source", "one", "base", "b", "different"); err != nil {
		t.Fatal(err)
	}
	if s.reserveDelivery("source", "one", "base", "c", "third") == nil {
		t.Fatal("in-flight reservation lost")
	}
}
