package request

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestRequestsRecoverAndClaimIndependently(t *testing.T) {
	store := NewStore([]string{"fixture"}, nil)
	store.SetOnline("fixture", true)
	question := Question{ID: "color", Text: "Choose a color", Options: []Option{{Value: "blue", Label: "Blue"}}}
	first := Request{ID: ID("first"), Source: "fixture", Session: "first", Questions: []Question{question}}
	second := Request{ID: ID("second"), Source: "fixture", Session: "second", Questions: []Question{question}}
	answers := Answers{"color": {"blue"}}
	var submitted []string
	var mu sync.Mutex
	open := func(r Request) {
		store.Open(r, func(_ context.Context, _ Answers) error {
			mu.Lock()
			defer mu.Unlock()
			submitted = append(submitted, r.ID)
			return nil
		})
	}
	open(first)
	open(second)
	_, changed := store.Watch()
	store.SetOnline("fixture", false)
	select {
	case <-changed:
	default:
		t.Fatal("disconnect did not wake the inbox")
	}
	if err := store.Submit(t.Context(), first.ID, answers); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("disconnected source accepted response: %v", err)
	}

	store.SetOnline("fixture", true)
	open(first)
	open(first)
	open(second)
	snapshot, _ := store.Watch()
	if len(snapshot.Requests) != 2 {
		t.Fatalf("inventory did not recover both requests: %+v", snapshot)
	}
	if err := store.Submit(t.Context(), first.ID, Answers{"color": {"invalid"}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unoffered option was accepted: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 3)
	for _, id := range []string{first.ID, first.ID, second.ID} {
		wg.Go(func() { results <- store.Submit(t.Context(), id, answers) })
	}
	wg.Wait()
	close(results)
	conflicts := 0
	for err := range results {
		if errors.Is(err, ErrUnavailable) {
			conflicts++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if conflicts != 1 || len(submitted) != 2 {
		t.Fatalf("wanted one conflict and two replies, got %d conflicts and %v", conflicts, submitted)
	}
	store.Resolve(first.ID)
	snapshot, _ = store.Watch()
	if len(snapshot.Requests) != 1 || snapshot.Requests[0].ID != second.ID {
		t.Fatalf("resolution changed the other session: %+v", snapshot)
	}
}

func TestReconnectDoesNotReopenDispatchedReply(t *testing.T) {
	store := NewStore([]string{"fixture"}, nil)
	q := Request{ID: "first", Source: "fixture", Session: "session", Questions: []Question{{ID: "q", Text: "Question", Custom: true}}}
	writes := 0
	send := func(context.Context, Answers) error { writes++; return nil }
	answers := Answers{"q": {"answer"}}
	store.SetOnline("fixture", true)
	store.Open(q, send)
	if err := store.Submit(t.Context(), q.ID, answers); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		store.SetOnline("fixture", false)
		store.SetOnline("fixture", true)
		// Lose the connection before the first replay.
		store.SetOnline("fixture", false)
		store.SetOnline("fixture", true)
		store.Open(q, send)
		state, _ := store.Watch()
		if len(state.Requests) != 1 || state.Requests[0].State != "unconfirmed" {
			t.Fatal("replay lost the previous claim")
		}
		if store.Submit(t.Context(), q.ID, answers) == nil || writes != 1 {
			t.Fatal("duplicate response after reconnect")
		}
	}
	store.Resolve(q.ID)
	q.ID = "second"
	store.Open(q, send)
	if err := store.Submit(t.Context(), q.ID, answers); err != nil || writes != 2 {
		t.Fatal("new request incorrectly blocked")
	}
}

func TestResponseMatchesBrowserLength(t *testing.T) {
	questions := []Question{{ID: "q", Custom: true}}
	for _, test := range []struct {
		unit  string
		count int
	}{
		{"a", 8000}, {"é", 8000}, {"界", 8000}, {"🙂", 4000},
	} {
		value := strings.Repeat(test.unit, test.count)
		if !validAnswers(questions, Answers{"q": {value}}) || validAnswers(questions, Answers{"q": {value + "a"}}) {
			t.Errorf("wrong field boundary for %q", test.unit)
		}
	}
}
