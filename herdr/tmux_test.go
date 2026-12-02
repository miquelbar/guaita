package herdr

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTmuxActivityIgnoresAReusedForeground(t *testing.T) {
	oldExec := execCommand
	t.Cleanup(func() { execCommand = oldExec })
	group := "202"
	execCommand = func(_ string, _ ...string) *exec.Cmd {
		return exec.Command("/usr/bin/printf", "%s\n", group)
	}
	marker := "codex:example-session:202"
	if got := tmuxNativeSession("codex", marker, "101"); got.Value != "example-session" {
		t.Fatal("the current foreground process should retain the registered session")
	}
	group = "203"
	if got := tmuxNativeSession("codex", marker, "101"); got.Value != "" {
		t.Fatal("a replacement foreground process cannot inherit the old session")
	}
}

func TestTmuxMultilineLoadsOneLiteralBuffer(t *testing.T) {
	oldExec, oldLook := execCommand, lookPath
	t.Cleanup(func() { execCommand, lookPath = oldExec, oldLook })
	capture := filepath.Join(t.TempDir(), "paste")
	lookPath = func(_ string) (string, error) { return "fixture-tmux", nil }
	var calls [][]string
	ready := true
	execCommand = func(_ string, args ...string) *exec.Cmd {
		calls = append(calls, args)
		switch args[0] {
		case "load-buffer":
			return exec.Command("/bin/sh", "-c", `cat > "$1"`, "fixture", capture)
		case "if-shell":
			if ready {
				return exec.Command("/usr/bin/printf", "guaita-submitted\n")
			}
		}
		return exec.Command("/usr/bin/true")
	}
	meta := paneMeta{command: "codex", panePID: "101", serverPID: "99"}
	message := "  First line.\n\n\tSecond line.\n"
	if err := sendTmuxMessage("%1", message, meta); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(capture)
	if err != nil || string(body) != message {
		t.Fatalf("the paste buffer must preserve the whole message, got %q, %v", body, err)
	}
	if len(calls) != 2 || !strings.Contains(calls[1][4], "#{bracket_paste_flag}") ||
		!strings.Contains(calls[1][5], "paste-buffer -dpr") || !strings.Contains(calls[1][5], "send-keys -t %1 Enter") {
		t.Fatalf("the paste and Enter must run together behind the tmux guard, got %v", calls)
	}
	calls = nil
	ready = false
	if err := sendTmuxMessage("%1", message, meta); !errors.Is(err, ErrMultilineUnsupported) {
		t.Fatalf("the rejected paste returned %v", err)
	}
	if len(calls) != 3 || calls[2][0] != "delete-buffer" {
		t.Fatalf("the rejected paste must clean up its temporary buffer, got %v", calls)
	}
}
