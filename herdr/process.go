package herdr

import (
	"context"
	"os/exec"
	"time"
)

// Bound both the CLI and pipes inherited by descendants. A monitoring wait
// has its own 15 second protocol timeout and runs outside the poll lock.
func terminalExec(bin string, args ...string) terminalProcess {
	return terminalExecContext(context.Background(), bin, args...)
}

func terminalExecContext(ctx context.Context, bin string, args ...string) terminalProcess {
	if execCommand != nil {
		return terminalProcess{execCommand(bin, args...), func() {}}
	}
	limit := 3 * time.Second
	if len(args) >= 2 && args[0] == "agent" && args[1] == "wait" {
		limit = 17 * time.Second
	}
	return newTerminalProcess(ctx, limit, bin, args...)
}

type terminalProcess struct {
	*exec.Cmd
	cancel context.CancelFunc
}

func newTerminalProcess(parent context.Context, limit time.Duration, bin string, args ...string) terminalProcess {
	ctx, cancel := context.WithTimeout(parent, limit)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.WaitDelay = 250 * time.Millisecond
	return terminalProcess{cmd, cancel}
}

func (p terminalProcess) Output() ([]byte, error) {
	defer p.cancel()
	return p.Cmd.Output()
}

func (p terminalProcess) Run() error {
	defer p.cancel()
	return p.Cmd.Run()
}
