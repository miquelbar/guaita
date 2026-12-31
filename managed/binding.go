package managed

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"time"

	"guaita/herdr"
	"guaita/request"
)

type binding struct{ pane, terminal, agent string }

func (t *thread) WorkspacePane() (string, string, string) {
	b := t.binding
	return b.pane, b.terminal, b.agent
}

// Check the actual shell's pane and terminal before starting or advertising
// the child. Never infer identity from its title or working directory.
func (o owner) bind(b binding) (func(), error) {
	if b.pane != os.Getenv("HERDR_PANE_ID") || b.terminal == "" || b.agent == "" {
		return nil, request.ErrInvalid
	}
	bin := herdr.FindHerdrBinary()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, bin, "pane", "get", b.pane).Output()
	if err != nil {
		return nil, err
	}
	var info struct {
		Result struct {
			Pane struct {
				ID       string `json:"pane_id"`
				Terminal string `json:"terminal_id"`
			} `json:"pane"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &info) != nil || info.Result.Pane.ID != b.pane || info.Result.Pane.Terminal != b.terminal {
		return nil, request.ErrUnavailable
	}
	if _, err = o.db.Exec("INSERT INTO bindings VALUES(?,?,?,?)", o.id, b.pane, b.terminal, b.agent); err != nil {
		return nil, err
	}
	source := []string{"--source", "custom:guaita-" + o.id, "--agent", b.agent}
	args := append([]string{"pane", "report-agent", b.pane, "--state", "unknown"}, source...)
	if err = exec.CommandContext(ctx, bin, args...).Run(); err != nil {
		return nil, err
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		args := append([]string{"pane", "release-agent", b.pane}, source...)
		_ = exec.CommandContext(ctx, bin, args...).Run()
	}, nil
}
