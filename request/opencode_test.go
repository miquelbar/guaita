package request

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOpenCodeReconcilesAndRepliesInQuestionOrder(t *testing.T) {
	const pendingQuestions = `[{"id":"que_fixture","sessionID":"fixture-session","questions":[
		{"question":"Choose a color","options":[{"label":"Blue"}],"custom":false},
		{"question":"Choose shapes","options":[{"label":"Circle"},{"label":"Square"}],"multiple":true}
	]}]`
	drop := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /event", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"server.connected\",\"properties\":{}}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-drop:
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("GET /question", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, pendingQuestions)
	})
	mux.HandleFunc("GET /permission", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "[]")
	})
	mux.HandleFunc("POST /question/que_fixture/reply", func(w http.ResponseWriter, r *http.Request) {
		var got struct{ Answers [][]string }
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil ||
			len(got.Answers) != 2 || strings.Join(got.Answers[0], ",") != "Blue" ||
			strings.Join(got.Answers[1], ",") != "Circle,Square" {
			t.Errorf("invalid reply: %+v, %v", got, err)
			http.Error(w, "Unexpected response", http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprint(w, "true")
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	endpoint, err := LoopbackURL(server.URL, "http")
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore([]string{OpenCode}, nil)
	go RunOpenCode(ctx, endpoint, "", "", store)
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for {
		current, changed := store.Watch()
		if len(current.Requests) == 1 {
			r := current.Requests[0]
			if r.ID != ID(OpenCode, "question", "que_fixture") {
				t.Fatalf("inventory did not preserve the request ID: %q", r.ID)
			}
			if err := store.Submit(ctx, r.ID, Answers{"0": {"Blue"}, "1": {"Circle", "Square"}}); err != nil {
				t.Fatal(err)
			}
			snapshot, _ := store.Watch()
			if len(snapshot.Requests) != 0 {
				t.Fatal("acknowledged request still pending")
			}
			close(drop)
			return
		}
		select {
		case <-timeout.C:
			close(drop)
			t.Fatal("pending request was not restored from the inventory")
		case <-changed:
		}
	}
}
