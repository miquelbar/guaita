package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"guaita/herdr"
	"guaita/notify"
)

func TestInteractionRoundTripAcrossAdapters(t *testing.T) {
	tests := []struct {
		name, kind, action  string
		input, adapterInput herdr.InteractionInput
		options             []herdr.PromptOption
	}{
		{name: "continue", kind: herdr.PromptTerminalContinue, input: "choice", action: "continue", options: []herdr.PromptOption{{Key: "continue", Label: "Continue"}}},
		{name: "cursor menu", kind: herdr.PromptCursorChoice, input: "choice", action: "2", options: []herdr.PromptOption{{Key: "2", Label: "Proceed"}}},
		{name: "multi select", kind: herdr.PromptMultipleChoice, input: "multi_choice", action: "1,3", options: []herdr.PromptOption{{Key: "1", Label: "First"}, {Key: "3", Label: "Third"}}},
		{name: "reply", kind: herdr.PromptCodexReply, input: "reply", action: "First line\nSecond line"},
		{name: "adapter reply", kind: "question", input: "reply", adapterInput: herdr.InteractionReply, action: "Fictional answer\nWith detail"},
		{name: "open", kind: herdr.PromptPendingQuestion, input: "open", action: "open"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const pane = "fixture-pane"
			srv := New(Config{Dispatcher: notify.NewDispatcher()})
			state := herdr.AgentStatus{Waiting: true, PaneID: pane, TerminalID: "fixture-terminal", StateSeq: 1,
				PromptType: tt.kind, PromptText: "Choose how to proceed", PromptOptions: tt.options, PromptInput: tt.adapterInput,
				Panes: []herdr.PaneSummary{{PaneID: pane, TerminalID: "fixture-terminal", StateSeq: 1}}}
			var sourceErr error
			srv.statusProvider = func() (herdr.AgentStatus, error) { return state, sourceErr }
			var sent []string
			srv.interactionSender = func(target, fingerprint, action string, reply bool, observed herdr.AgentStatus) error {
				if target != pane || fingerprint == "" || reply != (tt.input == "reply") || observed.StateSeq != state.StateSeq {
					t.Errorf("incorrect adapter dispatch for %q", target)
				}
				sent = append(sent, action)
				return herdr.ErrQuestionUnchanged
			}
			snapshot := func() wsPayload {
				req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
				req.RemoteAddr = "127.0.0.1:12345"
				rec := httptest.NewRecorder()
				srv.HandleStatus(rec, req)
				var got wsPayload
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				return got
			}
			submit := func(id, action string, reply bool) int {
				form := url.Values{"pane_id": {pane}, "question_id": {id}, "action": {action}}
				if reply {
					form.Set("message", "1")
					form.Set("multiline", "1")
				}
				req := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.RemoteAddr = "127.0.0.1:12345"
				rec := httptest.NewRecorder()
				srv.HandleAction(rec, req)
				return rec.Code
			}
			first := snapshot()
			if first.Interaction == nil || first.Interaction.Input != tt.input || first.QuestionID == "" {
				t.Fatalf("missing actionable snapshot: %+v", first)
			}
			if code := submit(first.QuestionID, "unoffered-action", false); code != http.StatusConflict {
				t.Fatalf("unoffered action returned %d", code)
			}
			if code := submit("", "approve", false); code != http.StatusConflict {
				t.Fatalf("unbound action returned %d", code)
			}
			if got := snapshot().QuestionID; got != first.QuestionID {
				t.Fatalf("refresh changed the request ID to %q", got)
			}
			var wg sync.WaitGroup
			codes := make(chan int, 2)
			for range 2 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					codes <- submit(first.QuestionID, tt.action, tt.input == "reply")
				}()
			}
			wg.Wait()
			a, b := <-codes, <-codes
			if a > b {
				a, b = b, a
			}
			if a != http.StatusConflict || b != http.StatusGatewayTimeout || len(sent) != 1 || sent[0] != tt.action {
				t.Fatalf("submissions returned %d and %d, adapter received %q", a, b, sent)
			}
			sourceErr = errors.New("fixture adapter disconnected")
			if code := submit(first.QuestionID, tt.action, tt.input == "reply"); code != http.StatusConflict {
				t.Fatalf("disconnected source returned %d", code)
			}
			sourceErr = nil
			state.Panes[0].CaptureMissing = true
			state.Waiting = false
			if missing := snapshot(); missing.Interaction != nil {
				t.Fatal("an unavailable capture presented actionable controls")
			}
			if code := submit(first.QuestionID, tt.action, tt.input == "reply"); code != http.StatusConflict {
				t.Fatalf("unavailable capture accepted a response, status %d", code)
			}
			state.Panes[0].CaptureMissing = false
			state.Waiting = true
			review := snapshot()
			if review.Interaction == nil || review.Interaction.ID != first.QuestionID ||
				review.Interaction.State != "unconfirmed" || review.Interaction.Input != "review" || review.QuestionID != "" {
				t.Fatalf("unconfirmed response was not preserved: %+v", review)
			}
			state.StateSeq++
			state.Panes[0].StateSeq++
			if next := snapshot(); next.QuestionID == "" || next.QuestionID == first.QuestionID {
				t.Fatalf("identical successor did not get a fresh ID: %+v", next)
			}
			if code := submit(first.QuestionID, tt.action, tt.input == "reply"); code != http.StatusConflict || len(sent) != 1 {
				t.Fatalf("stale response returned %d, adapter received %q", code, sent)
			}
		})
	}
}

func TestContinuationSharesWebAndNotificationLifecycle(t *testing.T) {
	const pane = "fixture-pane"
	srv := New(Config{Dispatcher: notify.NewDispatcher()})
	source := notify.NewTelegram("", "", nil)
	srv.telegramNotifier = source
	srv.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{Waiting: true, PaneID: pane, PromptType: herdr.PromptTerminalContinue,
			PromptOptions: []herdr.PromptOption{{Key: "continue", Label: "Continue"}}}, nil
	}
	calls := 0
	srv.interactionSender = func(_, _, _ string, _ bool, _ herdr.AgentStatus) error { calls++; return nil }
	status, _, _, _ := srv.pollStatus()
	action := notify.TelegramAction{PaneID: pane, PromptKey: status.PromptID, Action: "continue"}
	if err := srv.HandleTelegramAction(source, action); err != nil {
		t.Fatal(err)
	}
	if err := srv.sendObservedQuestion(t.Context(), pane, status.PromptID, "continue", false); !errors.Is(err, herdr.ErrQuestionChanged) || calls != 1 {
		t.Fatalf("web dispatched a duplicate notification response, err=%v calls=%d", err, calls)
	}
	updated, _, _, _ := srv.pollStatus()
	if got := srv.sessionSnapshot(updated, pane).Interaction; got == nil || got.State != "advanced" || got.Input != "review" {
		t.Fatalf("missing shared acknowledgement: %+v", got)
	}
}

func TestCodexApprovalSurvivesRedrawWithoutAcceptingStaleClicks(t *testing.T) {
	const pane = "fixture-pane"
	srv := New(Config{Dispatcher: notify.NewDispatcher()})
	state := herdr.AgentStatus{
		Waiting: true, PaneID: pane, TerminalID: "fixture-terminal", StateSeq: 4,
		PromptType: herdr.PromptCodexApproval, PromptText: "Allow the example operation?",
		PromptOptions: []herdr.PromptOption{{Key: "1", Label: "Yes, proceed"}, {Key: "2", Label: "No"}},
		Panes:         []herdr.PaneSummary{{PaneID: pane, TerminalID: "fixture-terminal", StateSeq: 4, Waiting: true}},
	}
	srv.statusProvider = func() (herdr.AgentStatus, error) { return state, nil }
	calls := 0
	srv.interactionSender = func(_, _, _ string, _ bool, _ herdr.AgentStatus) error {
		calls++
		return nil
	}

	first, _, _, _ := srv.pollStatus()
	state.Waiting, state.Panes[0].Waiting = false, false
	if err := srv.sendObservedQuestion(t.Context(), pane, first.PromptID, "1", false); !errors.Is(err, herdr.ErrQuestionChanged) || calls != 0 {
		t.Fatalf("redraw accepted an unverified approval: %v, %d writes", err, calls)
	}
	state.Waiting, state.Panes[0].Waiting = true, true
	if err := srv.sendObservedQuestion(t.Context(), pane, first.PromptID, "1", false); err != nil || calls != 1 {
		t.Fatalf("restored picker rejected the original approval: %v, %d writes", err, calls)
	}
	if err := srv.sendObservedQuestion(t.Context(), pane, first.PromptID, "1", false); !errors.Is(err, herdr.ErrQuestionChanged) || calls != 1 {
		t.Fatalf("consumed approval was sent twice: %v, %d writes", err, calls)
	}
	state.StateSeq++
	state.Panes[0].StateSeq++
	if err := srv.sendObservedQuestion(t.Context(), pane, first.PromptID, "1", false); !errors.Is(err, herdr.ErrQuestionChanged) || calls != 1 {
		t.Fatalf("new picker accepted its predecessor's approval: %v, %d writes", err, calls)
	}
}

func TestQuestionLifecycleBinding(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    string
		change  func(*herdr.AgentStatus)
		allowed bool
	}{
		{"first blocked observation", herdr.PromptCodexReply, func(*herdr.AgentStatus) {}, true},
		{"new thread", herdr.PromptCodexReply, func(s *herdr.AgentStatus) { s.NativeSession.Value = "second" }, false},
		{"new sequence", herdr.PromptCodexReply, func(s *herdr.AgentStatus) { s.StateSeq = 2 }, false},
		{"different terminal", herdr.PromptCodexReply, func(s *herdr.AgentStatus) { s.TerminalID = "other" }, false},
		{"completed turn", herdr.PromptCodexReply, func(s *herdr.AgentStatus) { s.Panes[0].CompletionSeq++ }, false},
		{"edited", herdr.PromptCodexReply, func(s *herdr.AgentStatus) { s.PromptText = "Different" }, false},
		{"approval", herdr.PromptCodexApproval, func(*herdr.AgentStatus) {}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(Config{})
			st := herdr.AgentStatus{Waiting: true, PaneID: "p", TerminalID: "t", AgentState: "unknown", PromptText: "Which color?", PromptType: tc.kind, NativeSession: herdr.NativeSession{Agent: "codex", Kind: "id", Value: "first"}, Panes: []herdr.PaneSummary{{PaneID: "p"}}}
			s.statusProvider = func() (herdr.AgentStatus, error) { return st, nil }
			sent := 0
			s.interactionSender = func(_ string, _ string, _ string, _ bool, observed herdr.AgentStatus) error {
				sent++
				if observed.StateSeq != 1 {
					t.Error("stale dispatch")
				}
				return nil
			}
			before, _, _, _ := s.pollStatus()
			st.StateSeq = 1
			st.AgentState = "blocked"
			tc.change(&st)
			next, _, _, _ := s.pollStatus()
			if (before.PromptID == next.PromptID) != tc.allowed {
				t.Fatal("incorrect request identity")
			}
			err := s.sendObservedQuestion(t.Context(), "p", before.PromptID, "Blue", true)
			if tc.allowed && (err != nil || sent != 1) || !tc.allowed && (err == nil || sent != 0) {
				t.Fatalf("writes=%d err=%v", sent, err)
			}
			if s.sendObservedQuestion(t.Context(), "p", before.PromptID, "Blue", true) == nil {
				t.Error("duplicate response accepted")
			}
		})
	}
}
