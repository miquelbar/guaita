package herdr

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

const fixtureComposerFooter = "\n\n  Fixture default · /fixture\n  ← for agents · ? for shortcuts\n"
const fixtureSubmission = "First fixture line.\n\n  Second line."
const fixtureDraft = "› First fixture line.\n\n    Second line."

func TestCodexSubmissionKeepsDraftAndAcceptancesSeparate(t *testing.T) {
	frame := observeCodexSubmission(fixtureDraft+fixtureComposerFooter, fixtureSubmission)
	if !frame.hasComposer || frame.draft != fixtureSubmission || frame.accepted != 0 {
		t.Fatalf("unexpected draft observation: %+v", frame)
	}
	output := fixtureDraft + "\n\n• Queued follow-up inputs\n  ↳ First fixture line.\n\n      Second line.\n" +
		"    ⇧← edit last queued message\n\n› Other draft" + fixtureComposerFooter
	frame = observeCodexSubmission(output, fixtureSubmission)
	if frame.draft != "Other draft" || frame.accepted != 2 {
		t.Fatalf("unexpected accepted observation: %+v", frame)
	}
	frame = observeCodexSubmission(fixtureDraft+"\n\n• Working", fixtureSubmission)
	if frame.hasComposer || frame.accepted != 0 {
		t.Fatalf("the active composer must be identified before inferring acceptance: %+v", frame)
	}
}

func TestCodexLongSubmissionUsesNewNativeHistory(t *testing.T) {
	oldExec := execCommand
	t.Cleanup(func() { execCommand = oldExec })
	message := strings.Repeat("Long fixture line with café and a symbol ✨.\n", 2500)
	for _, withHistory := range []bool{true, false} {
		name := "keep an unverified terminal write pending"
		if withHistory {
			name = "confirm from a newly created transcript"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CODEX_HOME", dir)
			ref := NativeSession{Agent: "codex", Kind: "id", Value: "fixture-session"}
			output := "› Ask Codex to do anything" + fixtureComposerFooter
			pastes := 0
			execCommand = func(_ string, args ...string) *exec.Cmd {
				switch strings.Join(args[:2], " ") {
				case "pane read":
					return exec.Command("/usr/bin/printf", "%s", output)
				case "agent get":
					return exec.Command("printf", "%s", `{"result":{"agent":{"agent":"codex","agent_status":"idle","agent_session":{"kind":"id","value":"fixture-session"}}}}`)
				case "agent prompt":
					if args[3] != message {
						t.Fatal("terminal did not receive the intact message")
					}
					pastes++
					output = fmt.Sprintf("› [Pasted Content %d chars]\n\n• Working\n\n›", utf8.RuneCountInString(message)) + fixtureComposerFooter
					if withHistory {
						row, err := json.Marshal(map[string]any{
							"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
							"type":      "event_msg",
							"payload":   map[string]string{"type": "user_message", "message": message},
						})
						if err != nil {
							t.Fatal(err)
						}
						writeActivityFixture(t, dir, "sessions/2026/01/02/rollout-2026-01-02T12-00-00-fixture-session.jsonl", string(row)+"\n")
					}
					return exec.Command("/usr/bin/true")
				default:
					t.Fatalf("unexpected command %v", args[:2])
					return nil
				}
			}
			var want error
			if !withHistory {
				want = ErrSubmissionPending
			}
			if err := sendCodexMessage(t.Context(), "fixture-herdr", "w1:p2", message, paneMeta{nativeSession: ref}); !errors.Is(err, want) || pastes != 1 {
				t.Fatalf("got %v and %d pastes, want %v and one paste", err, pastes, want)
			}
		})
	}
}

func TestCodexPastesOnceWhenEnterIsMissed(t *testing.T) {
	oldExec := execCommand
	t.Cleanup(func() { execCommand = oldExec })
	for _, tt := range []struct {
		name        string
		draft       bool
		agentStatus string
		pastes      int
		enters      int
		wantErr     error
	}{
		{"recover a missed Enter", false, "idle", 1, 1, nil},
		{"submit an existing identical draft without pasting again", true, "idle", 0, 1, nil},
		{"leave a blocked agent alone", true, "blocked", 0, 0, ErrAgentBlocked},
		{"retain a visible draft when Enter is refused after pasting", false, "blocked", 1, 0, ErrSubmissionUnconfirmed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			composer := "› Ask Codex to do anything" + fixtureComposerFooter
			output := composer
			if tt.draft {
				output = fixtureDraft + fixtureComposerFooter
			}
			var pasted, entered int
			execCommand = func(_ string, args ...string) *exec.Cmd {
				if len(args) < 2 {
					t.Fatalf("unexpected command %v", args)
				}
				if args[0] == "pane" && args[1] == "read" {
					return exec.Command("/usr/bin/printf", "%s", output)
				}
				if args[0] != "agent" {
					t.Fatalf("unexpected command %v", args)
				}
				switch args[1] {
				case "prompt":
					if len(args) != 4 || args[3] != fixtureSubmission {
						t.Fatalf("expected one intact draft, got %v", args)
					}
					pasted++
					output = fixtureDraft + fixtureComposerFooter
					return exec.Command("/usr/bin/true")
				case "get":
					return exec.Command("/usr/bin/printf", "%s", `{"result":{"agent":{"agent":"codex","agent_status":"`+tt.agentStatus+`"}}}`)
				case "send-keys":
					if len(args) != 4 || args[3] != "enter" {
						t.Fatalf("expected only Enter, got %v", args)
					}
					entered++
					output = fixtureDraft + "\n\n• Working (0s)\n\n" + composer
				default:
					t.Fatalf("unexpected command %v", args)
				}
				return exec.Command("/usr/bin/true")
			}
			err := sendCodexMessage(t.Context(), "fixture-herdr", "w1:p2", fixtureSubmission, paneMeta{})
			if !errors.Is(err, tt.wantErr) || pasted != tt.pastes || entered != tt.enters {
				t.Fatalf("got %v, %d pastes, %d Enters; want %v, %d, %d", err, pasted, entered, tt.wantErr, tt.pastes, tt.enters)
			}
		})
	}
}

func TestCodexSubmissionChecksThreadBeforePasteAndRetry(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = func(_ string, args ...string) *exec.Cmd {
		switch args[1] {
		case "get":
			return exec.Command("printf", "%s", `{"result":{"agent":{"agent":"codex","agent_status":"idle","terminal_id":"fixture","agent_session":{"kind":"id","value":"second"}}}}`)
		case "read":
			return exec.Command("printf", "%s", "› Ask Codex to do anything"+fixtureComposerFooter)
		default:
			t.Fatalf("unexpected write: %s", args[1])
			return nil
		}
	}
	meta := paneMeta{terminalID: "fixture", nativeSession: NativeSession{Agent: "codex", Kind: "id", Value: "first"}}
	if !errors.Is(sendCodexMessage(t.Context(), "fixture", "pane", "draft", meta), ErrAgentBlocked) || !errors.Is(enterCodexDraft(t.Context(), "fixture", "pane", meta), ErrAgentBlocked) {
		t.Fatal("thread switch accepted")
	}
	meta.nativeSession.Value = "second"
	if err := checkCodexDestination(t.Context(), "fixture", "pane", meta); err != nil {
		t.Fatal(err)
	}
}
