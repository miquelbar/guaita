package herdr

import (
	"errors"
	"os/exec"
	"testing"
)

func TestTargetReadIsIndependentOfOtherCaptures(t *testing.T) {
	oldExec, oldPane, oldKnown := execCommand, lastActivePane, knownPanes
	t.Cleanup(func() { execCommand, lastActivePane, knownPanes = oldExec, oldPane, oldKnown })
	lastActivePane = "slow"
	knownPanes = map[string]paneMeta{}
	var captures []string
	execCommand = func(_ string, args ...string) *exec.Cmd {
		reply := "{}"
		switch args[0] + " " + args[1] {
		case "agent list":
			reply = `{"result":{"agents":[{"pane_id":"slow","terminal_id":"old","agent":"sample"},{"pane_id":"fast","terminal_id":"two","agent":"sample","terminal_title":"✓ Sample","terminal_title_stripped":"Sample"}]}}`
		case "pane list":
			reply = `{"result":{"panes":[{"pane_id":"slow","terminal_id":"replacement"},{"pane_id":"fast","terminal_id":"two","agent":"sample"}]}}`
		case "pane read":
			captures = append(captures, args[2])
			reply = "Ready"
		}
		return exec.Command("printf", "%s", reply)
	}
	st, err := ReadTarget(t.Context(), "auto", nil, "fast")
	if err != nil || st.PaneID != "fast" || st.Title != "Sample" || len(st.Panes) != 1 || len(captures) != 1 || captures[0] != "fast" || lastActivePane != "slow" {
		t.Fatal(st, err, captures, lastActivePane)
	}
	if _, err := ReadTarget(t.Context(), "auto", nil, "slow"); err == nil {
		t.Fatal("accepted a replacement during observation")
	}
	if _, err := ReadTarget(t.Context(), "auto", nil, "missing"); !errors.Is(err, ErrUnknownSession) {
		t.Fatal(err)
	}
	if len(captures) != 1 {
		t.Fatal("redirected a target read")
	}
	rememberPane("fast", paneMeta{terminalID: "old"}, 0)
	if knownPanes["fast"].terminalID != "two" {
		t.Fatal("stale observation replaced a newer terminal")
	}
}
