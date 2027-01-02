package herdr

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type paneObservation struct {
	output, directory string
	session           NativeSession
}

// Bound subprocess concurrency and preserve inventory order even when reads
// finish out of order. Prompt parsing runs after the complete batch.
func readPaneBatch(bin string, panes []PaneSummary, read func(string, string) string) []string {
	return observeBatch(panes, func(p PaneSummary) string { return read(bin, p.PaneID) })
}
func observeBatch[T any](panes []PaneSummary, read func(PaneSummary) T) []T {
	outputs := make([]T, len(panes))
	jobs := make(chan int)
	var workers sync.WaitGroup
	for range min(4, len(panes)) {
		workers.Go(func() {
			for i := range jobs {
				outputs[i] = read(panes[i])
			}
		})
	}
	for i := range panes {
		jobs <- i
	}
	close(jobs)
	workers.Wait()
	return outputs
}

func (p PaneSummary) status() AgentStatus {
	return AgentStatus{
		PaneID: p.PaneID, TerminalID: p.TerminalID, Title: p.Title, AgentState: p.AgentState,
		StateSeq: p.StateSeq, Waiting: p.Waiting, PromptType: p.PromptType, PromptText: p.PromptText,
		PromptOptions: p.PromptOptions, HerdrOnline: true, CodexActivity: p.Backend != "core" && strings.EqualFold(p.Agent, "codex"),
		Output: p.observation.output, NativeSession: p.observation.session, WorkingDir: p.observation.directory,
	}
}

// ObservedStatus selects another view of the same acquisition. A backend
// without per-pane evidence requires a fresh read instead.
func (p PaneSummary) ObservedStatus() (AgentStatus, bool) {
	if p.observation == nil {
		return AgentStatus{}, false
	}
	return p.status(), true
}

var inventorySequence atomic.Uint64

// Caller holds activePaneMu. A slow inventory may finish after a targeted
// validation has already seen a replacement terminal.
func rememberPane(id string, meta paneMeta, generation uint64) {
	if knownPanes[id].generation > generation {
		return
	}
	meta.generation = generation
	knownPanes[id] = meta
}

// ReadTarget captures only the requested destination. A partial inventory
// never changes the automatic selection or represents a full monitor tick.
func ReadTarget(ctx context.Context, backend string, core *Core, id string) (AgentStatus, error) {
	if id == "" {
		return AgentStatus{}, ErrUnknownSession
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var status AgentStatus
	switch {
	case strings.HasPrefix(id, "core:"):
		parts := strings.Split(id, ":")
		if core == nil || len(parts) != 4 || !core.allowed(parts[1]) {
			return AgentStatus{}, ErrUnknownSession
		}
		p := core.observe(ctx, parts[1])
		if p.PaneID != id {
			return AgentStatus{}, ErrUnknownSession
		}
		status = p.status()
		status.Panes = []PaneSummary{p}
	case backend == "core":
		return AgentStatus{}, ErrUnknownSession
	case backend == "tmux":
		status, _, _ = readTmux(ctx, id, true, inventorySequence.Add(1))
	default:
		var err error
		status, _, err = readInventory(ctx, id, true)
		if err != nil {
			return AgentStatus{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return AgentStatus{}, err
	}
	if status.PaneID != id || len(status.Panes) != 1 || status.Panes[0].PaneID != id || status.Panes[0].CaptureMissing {
		return AgentStatus{}, ErrUnknownSession
	}
	return status, nil
}
