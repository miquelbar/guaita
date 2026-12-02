package herdr

import (
	"errors"
	"os/exec"
	"testing"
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
			err := sendCodexMessage("fixture-herdr", "w1:p2", fixtureSubmission, NativeSession{})
			if !errors.Is(err, tt.wantErr) || pasted != tt.pastes || entered != tt.enters {
				t.Fatalf("got %v, %d pastes, %d Enters; want %v, %d, %d", err, pasted, entered, tt.wantErr, tt.pastes, tt.enters)
			}
		})
	}
}
