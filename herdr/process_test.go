package herdr

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestTerminalProcessTimeout(t *testing.T) {
	for _, output := range []bool{false, true} {
		cmd := newTerminalProcess(context.Background(), 100*time.Millisecond, "sleep", "5")
		start := time.Now()
		var err error
		if output {
			_, err = cmd.Output()
		} else {
			err = cmd.Run()
		}
		if err == nil || cmd.ProcessState == nil || time.Since(start) > 2*time.Second {
			t.Fatalf("process did not stop on deadline: %v", err)
		}
	}
}

func TestFailedCaptureCannotSupplyPartialPrompt(t *testing.T) {
	original := execCommand
	t.Cleanup(func() { execCommand = original })
	execCommand = func(_ string, args ...string) *exec.Cmd {
		return exec.Command("sh", "-c", "echo 'Proceed? [y/n]'; exit 1")
	}
	if readPane("fixture", "sample") != "" {
		t.Fatal("failed capture returned partial data")
	}
}
