package herdr

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Core is independent of the TUI's process-wide selection. Only explicitly
// enabled machines enter the paired device's inventory.
type Core struct {
	machines map[string]bool
	run      func(context.Context, ...string) ([]byte, error)
}

var coreMachine = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$")
var coreTerminal = regexp.MustCompile("^t[0-9a-z]+$")

func NewCore(names string) (*Core, error) {
	c := &Core{machines: map[string]bool{}, run: func(ctx context.Context, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, "hc", args...).Output()
	}}
	for _, name := range strings.Split(names, ",") {
		if !coreMachine.MatchString(name) || c.machines[name] {
			return nil, fmt.Errorf("invalid core machine")
		}
		c.machines[name] = true
	}
	return c, nil
}

type coreTerminalInfo struct {
	Address, State, Title string
	PID                   int64
	Created               int64  `json:"created_ms"`
	Changed               uint64 `json:"status_ms"`
	Turn                  uint64
	Status                struct{ App, State, Msg, Title string }
}

func (c *Core) allowed(addr string) bool {
	if c == nil {
		return false
	}
	machine, id, remote := strings.Cut(addr, "/")
	if !remote {
		machine, id = "local", addr
	} else if machine == "local" {
		return false
	}
	return c.machines[machine] && coreTerminal.MatchString(id)
}

func (t coreTerminalInfo) id() string {
	return fmt.Sprintf("core:%s:%d:%d", t.Address, t.Created, t.PID)
}
func (c *Core) get(ctx context.Context, addr string) (t coreTerminalInfo, err error) {
	if !c.allowed(addr) {
		return t, ErrUnknownSession
	}
	raw, err := c.run(ctx, "get", "--json", addr)
	if err != nil || json.Unmarshal(raw, &t) != nil || t.Address != addr || t.State != "live" || t.Created <= 0 || t.PID <= 0 {
		return t, ErrUnknownSession
	}
	return t, nil
}

func (c *Core) read(ctx context.Context, t coreTerminalInfo, lines int) (string, error) {
	var r struct {
		Text     *string
		Complete bool
	}
	raw, err := c.run(ctx, "read", "--json", "--lines", strconv.Itoa(lines), t.Address)
	if err != nil || json.Unmarshal(raw, &r) != nil || r.Text == nil {
		return "", ErrUnknownSession
	}
	after, err := c.get(ctx, t.Address)
	if err != nil || after.id() != t.id() || after.Changed != t.Changed || after.Turn != t.Turn {
		return "", ErrQuestionChanged
	}
	text := terminalEscapes.ReplaceAllString(*r.Text, "")
	if !r.Complete {
		text = "[Partial terminal capture]\n" + text
	}
	return text, nil
}

func (c *Core) observe(ctx context.Context, addr string) PaneSummary {
	t, err := c.get(ctx, addr)
	if err != nil {
		return PaneSummary{}
	}
	output, err := c.read(ctx, t, 0)
	title := t.Status.Title
	if title == "" {
		title = t.Title
	}
	if title == "" {
		title = addr
	}
	p := PaneSummary{
		Backend: "core", PaneID: t.id(), TerminalID: t.id(), Title: title,
		Agent: t.Status.App, AgentState: t.Status.State, CompletionSeq: t.Turn, StateSeq: t.Changed,
		CaptureMissing: err != nil, observation: &paneObservation{output: output},
	}
	if err != nil {
		p.observation.output = "Terminal capture unavailable"
	}
	if t.Status.State == "blocked" {
		p.Waiting = true
		p.PromptType = PromptTerminalReview
		p.PromptText = t.Status.Msg
		if p.PromptText == "" {
			p.PromptText = "Review the terminal on " + addr
		}
	}
	return p
}

// Merge keeps terminal output isolated from provider transcripts and preserves
// the original backend when Core goes offline.
func (c *Core) Merge(preferred string, st AgentStatus, waiting []AgentStatus, baseErr error) (AgentStatus, []AgentStatus, error) {
	if c == nil {
		return st, waiting, baseErr
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := c.run(ctx, "ls", "--json")
	var list struct {
		Terminals []struct{ Address, State string }
	}
	if err != nil || json.Unmarshal(raw, &list) != nil {
		return st, waiting, baseErr
	}
	var panes []PaneSummary
	seen := map[string]bool{}
	for _, t := range list.Terminals {
		if t.State != "live" || !c.allowed(t.Address) || seen[t.Address] {
			continue
		}
		seen[t.Address] = true
		panes = append(panes, PaneSummary{PaneID: t.Address})
	}
	// Reuse the bounded worker pool and keep the CLI inventory order.
	acquired := observeBatch(panes, func(p PaneSummary) PaneSummary { return c.observe(ctx, p.PaneID) })
	all := st.Panes
	for _, p := range acquired {
		if p.PaneID == "" {
			continue
		}
		all = append(all, p)
		s := p.status()
		if p.Waiting {
			waiting = append(waiting, s)
		}
		if p.PaneID == preferred || st.PaneID == "" || (preferred == "" && p.Waiting && !st.Waiting) {
			st = s
		}
		baseErr = nil
	}
	st.Panes = all
	return st, waiting, baseErr
}

func (c *Core) verify(ctx context.Context, id string) (coreTerminalInfo, error) {
	parts := strings.Split(id, ":")
	if len(parts) != 4 || parts[0] != "core" {
		return coreTerminalInfo{}, ErrUnknownSession
	}
	t, err := c.get(ctx, parts[1])
	if err != nil || t.id() != id {
		return t, ErrUnknownSession
	}
	return t, nil
}

func (c *Core) History(ctx context.Context, id string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	t, err := c.verify(ctx, id)
	if err != nil {
		return "", err
	}
	return c.read(ctx, t, 100000)
}

func (c *Core) Input(s AgentStatus, value string, key bool) error {
	// An idle program can receive the paste and never report working.
	// Leave room for hc to finish its own startup observation.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	t, err := c.verify(ctx, s.PaneID)
	if err != nil || t.Changed != s.StateSeq || t.Status.State != s.AgentState {
		return ErrQuestionChanged
	}
	if key {
		switch value {
		case "enter", "esc", "left", "right", "up", "down", "y", "n":
		default:
			return ErrQuestionChanged
		}
		if t.Status.State == "blocked" {
			text, e := c.read(ctx, t, 0)
			if e != nil || text != s.Output {
				return ErrQuestionChanged
			}
		}
		_, err = c.run(ctx, "keys", "--json", t.Address, value)
		return err
	}
	if s.Waiting || t.Status.State == "blocked" {
		return ErrAgentBlocked
	}
	args := []string{"send", "--json"}
	if s.AgentState == "idle" || s.AgentState == "working" {
		args = append(args, "--if", s.AgentState)
	}
	_, err = c.run(ctx, append(args, "--", t.Address, value)...)
	if err != nil {
		return ErrSubmissionUnconfirmed
	}
	return nil
}

// Coalesce events into invalidations. Polling still reconciles missed events.
func (c *Core) Watch(ctx context.Context, wake chan<- struct{}) {
	for ctx.Err() == nil {
		cmd := exec.CommandContext(ctx, "hc", "events", "--json")
		out, err := cmd.StdoutPipe()
		if err == nil && cmd.Start() == nil {
			scanner := bufio.NewScanner(out)
			for scanner.Scan() {
				select {
				case wake <- struct{}{}:
				default:
				}
			}
			out.Close()
			cmd.Wait()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}
