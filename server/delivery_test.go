package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"guaita/config"
	"guaita/herdr"
	"guaita/notify"
)

func TestTargetDispatchDuringStalledInventory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FIXTURE_DIR", dir)
	script := `#!/bin/sh
case "$1 $2" in
 "status --json") echo '{}' ;;
 "agent list") echo '{"result":{"agents":[{"pane_id":"slow","agent":"sample","terminal_id":"one"},{"pane_id":"fast","agent":"sample","terminal_id":"two"}]}}' ;;
 "pane list") echo '{"result":{"panes":[]}}' ;;
 "pane read")
   if test "$3" = slow; then
     touch "$FIXTURE_DIR/started"
     while ! test -f "$FIXTURE_DIR/release"; do sleep 0.02; done
   fi
   echo 'Ready' ;;
 "agent prompt") test "$3" = fast && test "$4" = example && touch "$FIXTURE_DIR/written" ;;
 *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "herdr"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	s := New(Config{})
	done := make(chan error, 1)
	go func() { _, _, _, err := s.pollStatus(); done <- err }()
	defer func() {
		if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0600); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for until := time.Now().Add(2 * time.Second); ; {
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("inventory did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	session := herdr.ActivitySessionID(herdr.AgentStatus{PaneID: "fast", TerminalID: "two"})
	if err := s.sendConversationMessage(ctx, "fast", session, "", "example"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "written")); err != nil {
		t.Fatal("write waited for an unrelated terminal")
	}
}

func TestPromptCompletionCannotReplaceSuccessor(t *testing.T) {
	s := New(Config{Dispatcher: notify.NewDispatcher()})
	state := herdr.AgentStatus{PaneID: "one", TerminalID: "original", StateSeq: 1, Waiting: true, PromptType: herdr.PromptCodexReply, PromptText: "Which color?"}
	s.statusProvider = func() (herdr.AgentStatus, error) { return state, nil }
	started, release := make(chan struct{}), make(chan struct{})
	s.interactionSender = func(_, _, _ string, _ bool, observed herdr.AgentStatus) error {
		if observed.StateSeq == 1 {
			close(started)
			<-release
		}
		return nil
	}
	first, _, _, _ := s.pollStatus()
	done := make(chan error, 1)
	go func() { done <- s.sendObservedQuestion(t.Context(), "one", first.PromptID, "Blue", true) }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("first dispatch failed %v", err)
	case <-time.After(time.Second):
		t.Fatal("question stalled")
	}
	during, _, _, _ := s.pollStatus()
	if during.PromptOutcome != "sending" {
		t.Error("missing delivery state")
	}
	state.StateSeq++
	next, _, _, _ := s.pollStatus()
	if next.PromptID == first.PromptID || next.PromptOutcome != "" {
		t.Error("new interaction inherited pending delivery")
	}
	if err := s.sendObservedQuestion(t.Context(), "one", next.PromptID, "Green", true); !errors.Is(err, herdr.ErrQuestionChanged) {
		t.Error("concurrent write accepted")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := s.sendObservedQuestion(t.Context(), "one", next.PromptID, "Green", true); err != nil {
		t.Fatal("late acknowledgement consumed next question", err)
	}
}

func TestRestartRejectsOldControlsAndReusedDestination(t *testing.T) {
	state := herdr.AgentStatus{PaneID: "one", TerminalID: "original", StateSeq: 1, Waiting: true, PromptType: herdr.PromptCodexReply, PromptText: "Which color?", Panes: []herdr.PaneSummary{{PaneID: "one", Backend: "herdr"}}}
	create := func() *Server {
		s := New(Config{})
		s.statusProvider = func() (herdr.AgentStatus, error) { return state, nil }
		s.interactionSender = func(_, _, _ string, _ bool, _ herdr.AgentStatus) error {
			t.Fatal("old control wrote to new session")
			return nil
		}
		s.messageSender = func(context.Context, herdr.AgentStatus, string) error {
			t.Fatal("draft sent to reused pane")
			return nil
		}
		return s
	}
	original, _, _, _ := create().pollStatus()
	restarted := create()
	current, _, _, _ := restarted.pollStatus()
	if current.PromptID == "" || original.PromptID == current.PromptID {
		t.Fatal("restart reused question capability")
	}
	if err := restarted.sendObservedQuestion(t.Context(), "one", original.PromptID, "Blue", true); !errors.Is(err, herdr.ErrQuestionChanged) {
		t.Fatal(err)
	}
	state.TerminalID = "replacement"
	state.Waiting = false
	if err := restarted.sendConversationMessage(t.Context(), "one", herdr.ActivitySessionID(original), "", "draft"); !errors.Is(err, herdr.ErrAgentBlocked) {
		t.Fatal(err)
	}
}

func TestTerminalAttemptSurvivesProcessRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.json")
	state := herdr.AgentStatus{PaneID: "one", TerminalID: "sample", Panes: []herdr.PaneSummary{{PaneID: "one", Backend: "herdr"}}}
	calls := 0
	const nonce = "0123456789abcdef0123456789abcdef"
	for round := range 3 {
		profile, err := config.OpenProfileStore(path)
		if err != nil {
			t.Fatal(err)
		}
		cfg := Config{SessionStore: profile}
		if round == 1 {
			cfg.RequestSources = []string{"sample"}
		}
		s := New(cfg)
		s.statusProvider = func() (herdr.AgentStatus, error) { return state, nil }
		s.messageSender = func(context.Context, herdr.AgentStatus, string) error { calls++; return herdr.ErrSubmissionUnconfirmed }
		form := url.Values{"action": {"sample"}, "message": {"1"}, "pane_id": {"one"}, "session_id": {herdr.ActivitySessionID(state)}, "nonce": {nonce}}
		for range 20 {
			r := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(form.Encode()))
			r.RemoteAddr = "127.0.0.1:12345"
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			s.HandleAction(w, r)
			if w.Code != http.StatusGatewayTimeout {
				t.Fatalf("expected unconfirmed response, got %d", w.Code)
			}
		}
		if calls != 1 {
			t.Fatalf("round %d: %d writes", round, calls)
		}
		if err := profile.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
