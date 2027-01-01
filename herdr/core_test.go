package herdr

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCoreMergeAndIsolation(t *testing.T) {
	c, err := NewCore("local,lab")
	if err != nil {
		t.Fatal(err)
	}
	var sends atomic.Int32
	var changed atomic.Bool
	c.run = func(ctx context.Context, args ...string) ([]byte, error) {
		addr := args[len(args)-1]
		switch args[0] {
		case "ls":
			return []byte(`{"terminals":[{"address":"t1","state":"live"},{"address":"lab/t1","state":"live"},{"address":"other/t1","state":"live"},{"address":"t1","state":"live"},{"address":"../t1","state":"live"}]}`), nil
		case "get":
			if addr != "t1" && addr != "lab/t1" {
				t.Errorf("unauthorized read %s", addr)
			}
			pid := 12
			if changed.Load() {
				pid++
			}
			state := "idle"
			if addr == "lab/t1" {
				state = "blocked"
			}
			return fmt.Appendf(nil, `{"address":%q,"pid":%d,"created_ms":1,"state":"live","status_ms":2,"status":{"state":%q,"app":"sample"}}`, addr, pid, state), nil
		case "read":
			return fmt.Appendf(nil, `{"text":%q,"complete":true}`, addr), nil
		case "send", "keys":
			sends.Add(1)
			return nil, nil
		}
		return nil, ErrUnknownSession
	}
	base := AgentStatus{PaneID: "w1:p1", Panes: []PaneSummary{{PaneID: "w1:p1"}}}
	st, waiting, err := c.Merge("", base, nil, nil)
	if err != nil || len(st.Panes) != 3 || len(waiting) != 1 || st.Output != "lab/t1" || st.NativeSession.Value != "" || st.Interaction() != InteractionReview {
		t.Fatal(st, err)
	}
	if err := c.Input(st, "unapproved", false); err != ErrAgentBlocked {
		t.Fatal(err)
	}
	if err := c.Input(st, "enter", true); err != nil {
		t.Fatal(err)
	}
	local, _, _ := c.Merge(st.Panes[1].PaneID, base, nil, nil)
	if local.Output != "t1" || local.PaneID == st.PaneID {
		t.Fatal(local)
	}
	if err := c.Input(local, "hello", false); err != nil {
		t.Fatal(err)
	}
	changed.Store(true)
	if c.Input(local, "hello", false) == nil || c.Input(st, "enter", true) == nil || sends.Load() != 2 {
		t.Fatal("replaced terminal")
	}
	for _, id := range []string{local.PaneID, "core:other/t1:1:13", "core:local/t1:1:13", "core:--help:1:13"} {
		if _, err := c.History(t.Context(), id); err == nil {
			t.Fatal(id)
		}
	}
}
func TestCoreRealCLI(t *testing.T) {
	if os.Getenv("GUAITA_TEST_CORE") != "1" {
		t.Skip("requires hc with an isolated home")
	}
	bin, err := exec.LookPath("hc")
	if err != nil {
		t.Fatal(err)
	}
	home, err := os.MkdirTemp("/tmp", "gc.")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	c, _ := NewCore("local")
	c.run = func(ctx context.Context, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = home
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
		return cmd.Output()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	_, err = c.run(ctx, "run", "--bg", "--no-parent", "--rm", "--json", "/bin/sh", "-c", `printf '\033]7501;state=idle:app=sample\033\\'; echo ready; read -r line; echo "received-$line"; sleep 10`)
	if err != nil {
		t.Fatal(err)
	}
	defer c.run(context.Background(), "server", "stop", "--json")
	var st AgentStatus
	for ctx.Err() == nil {
		st, _, _ = c.Merge("", AgentStatus{}, nil, nil)
		if st.AgentState == "idle" && strings.Contains(st.Output, "ready") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if st.PaneID == "" || st.AgentState != "idle" {
		t.Fatal(st)
	}
	if err := c.Input(st, "--fixture", false); err != nil {
		t.Fatal(err)
	}
	for ctx.Err() == nil {
		history, err := c.History(ctx, st.PaneID)
		if err == nil && strings.Contains(history, "received---fixture") {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("missing terminal input")
}

func TestCoreSlowPeer(t *testing.T) {
	c, _ := NewCore("local,lab")
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var calls atomic.Int32
	c.run = func(ctx context.Context, args ...string) ([]byte, error) {
		a := args[len(args)-1]
		switch args[0] {
		case "ls":
			return []byte(`{"terminals":[{"address":"lab/t1","state":"live"},{"address":"t1","state":"live"}]}`), nil
		case "get":
			if a == "lab/t1" {
				calls.Add(1)
				select {
				case <-release:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return fmt.Appendf(nil, `{"address":%q,"pid":12,"created_ms":1,"state":"live"}`, a), nil
		case "read":
			return []byte(`{"text":"ready","complete":true}`), nil
		}
		return nil, ErrUnknownSession
	}
	start := time.Now()
	for range 3 {
		rows := c.snapshot("core:t1:1:12")
		if len(rows) != 1 || rows[0].PaneID != "core:t1:1:12" {
			t.Fatal(rows)
		}
	}
	if time.Since(start) > time.Second || calls.Load() > 1 {
		t.Fatal("blocked or duplicated remote observation")
	}
	close(release)
	if rows := c.snapshot("core:lab/t1:1:12"); len(rows) != 2 {
		t.Fatal(rows)
	}
}

func TestCoreSlowInventory(t *testing.T) {
	c, _ := NewCore("local")
	release := make(chan struct{})
	defer close(release)
	var calls atomic.Int32
	c.run = func(ctx context.Context, args ...string) ([]byte, error) {
		if args[0] == "ls" {
			if calls.Add(1) > 1 {
				select {
				case <-release:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return []byte(`{"terminals":[{"address":"t1","state":"live"}]}`), nil
		}
		if args[0] == "read" {
			return []byte(`{"text":"ready","complete":true}`), nil
		}
		return []byte(`{"address":"t1","pid":12,"created_ms":1,"state":"live"}`), nil
	}
	for range 2 {
		if len(c.snapshot("")) != 1 {
			t.Fatal("lost recent observation")
		}
	}
	c.mu.Lock()
	c.lastList.updated = time.Now().Add(-coreRefreshLimit)
	c.mu.Unlock()
	if len(c.snapshot("")) != 0 || calls.Load() != 2 {
		t.Fatal("used expired inventory or started duplicate work")
	}
}
