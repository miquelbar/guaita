package herdr

import (
	"context"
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
