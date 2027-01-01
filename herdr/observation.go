package herdr

import (
	"strings"
	"sync"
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
