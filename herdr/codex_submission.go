package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ErrSubmissionUnconfirmed indicates that the draft must be retained for review.
var ErrSubmissionUnconfirmed = errors.New("The client did not confirm the submission")

// ErrSubmissionPending means the terminal write succeeded but acceptance is not visible yet.
var ErrSubmissionPending = errors.New("message sent to terminal; awaiting confirmation")

// ErrSubmissionInProgress prevents overlapping browser submissions to the same pane.
var ErrSubmissionInProgress = errors.New("a message is already being sent to this pane")

const (
	codexPasteSettle         = 220 * time.Millisecond
	codexConfirmationTimeout = 3 * time.Second
)

var codexSubmissions sync.Map

type codexSubmissionFrame struct {
	hasComposer bool
	draft       string
	accepted    int
}

func codexSubmissionFooter(line string) bool {
	if !strings.HasPrefix(line, "  ") {
		return false
	}
	model, context, ok := strings.Cut(strings.TrimSpace(line), " · ")
	model = strings.ToLower(model)
	return ok && model != "" && (strings.HasPrefix(model, "gpt-") || strings.HasPrefix(model, "codex") ||
		strings.HasPrefix(context, "/") || strings.HasPrefix(context, "~/"))
}

func codexSubmissionText(lines []string, start, end int, first, indent string) string {
	var body strings.Builder
	body.WriteString(strings.TrimPrefix(lines[start], first))
	for _, line := range lines[start+1 : end] {
		if strings.TrimSpace(line) == "" {
			body.WriteByte('\n')
			continue
		}
		if !strings.HasPrefix(line, indent) || strings.HasPrefix(strings.TrimSpace(line), "↳ ") ||
			strings.HasPrefix(strings.TrimSpace(line), "⇧← ") {
			break
		}
		body.WriteByte('\n')
		body.WriteString(strings.TrimPrefix(line, indent))
	}
	return strings.Trim(body.String(), "\n")
}

func normalizedSubmission(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func observeCodexSubmission(output, message string) codexSubmissionFrame {
	lines := strings.Split(strings.ReplaceAll(strings.TrimRight(withoutCodexSidebar(output), " \r\t\n"), "\r\n", "\n"), "\n")
	footer := -1
	for i := len(lines) - 1; i >= max(0, len(lines)-12); i-- {
		if codexSubmissionFooter(lines[i]) {
			footer = i
			break
		}
	}
	if footer < 0 {
		return codexSubmissionFrame{}
	}
	composer := -1
	for i := footer - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "› ") || strings.TrimSpace(lines[i]) == "›" {
			composer = i
			break
		}
		if line := lines[i]; strings.Trim(line, " ─━") != "" && !strings.HasPrefix(line, "  ") {
			break
		}
	}
	if composer < 0 {
		return codexSubmissionFrame{}
	}
	frame := codexSubmissionFrame{
		hasComposer: true,
		draft:       codexSubmissionText(lines, composer, footer, "› ", "  "),
	}
	if strings.TrimSpace(lines[composer]) == "›" {
		frame.draft = strings.TrimPrefix(frame.draft, "›")
	}
	expected := normalizedSubmission(message)
	queued := false
	for i, line := range lines[:composer] {
		switch {
		case strings.TrimLeft(line, "•● ") == "Queued follow-up inputs":
			queued = true
		case strings.HasPrefix(line, "› "):
			queued = false
			if normalizedSubmission(codexSubmissionText(lines, i, composer, "› ", "  ")) == expected {
				frame.accepted++
			}
		case queued && strings.HasPrefix(line, "  ↳ "):
			if normalizedSubmission(codexSubmissionText(lines, i, composer, "  ↳ ", "    ")) == expected {
				frame.accepted++
			}
		case strings.HasPrefix(line, "• "), strings.HasPrefix(line, "● "), strings.HasPrefix(strings.TrimSpace(line), "⇧← "):
			queued = false
		}
	}
	return frame
}

func codexSubmittedItems(ref NativeSession, message string, since time.Time) map[string]bool {
	if ref.Value == "" {
		return nil
	}
	items, ok := readNativeActivity(ref)
	if !ok {
		return nil
	}
	matching := make(map[string]bool)
	for _, item := range items {
		if item.Role == "user" && strings.TrimSpace(item.Text) == strings.TrimSpace(message) {
			stamp, _ := time.Parse(time.RFC3339Nano, item.Timestamp)
			if since.IsZero() || !stamp.Before(since) {
				matching[item.ID] = true
			}
		}
	}
	return matching
}

func checkCodexDestination(ctx context.Context, bin, paneID string, expected paneMeta) error {
	out, err := terminalExecContext(ctx, bin, "agent", "get", paneID).Output()
	if err != nil {
		return ErrSubmissionUnconfirmed
	}
	var reply agentStatusReply
	if json.Unmarshal(out, &reply) != nil || !strings.EqualFold(reply.Result.Agent.Name, "codex") {
		return ErrSubmissionUnconfirmed
	}
	current := reply.Result.Agent
	if (expected.terminalID != "" && current.TerminalID != expected.terminalID) || sessionForAgent(current.Session, "codex") != expected.nativeSession {
		return ErrAgentBlocked
	}
	switch current.Status {
	case "idle", "done", "working", "unknown":
		return nil
	case "blocked":
		return ErrAgentBlocked
	default:
		return ErrSubmissionUnconfirmed
	}
}

func enterCodexDraft(ctx context.Context, bin, paneID string, expected paneMeta) error {
	if err := checkCodexDestination(ctx, bin, paneID, expected); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return terminalExecContext(ctx, bin, "agent", "send-keys", paneID, "enter").Run()
}

type agentStatusReply struct {
	Result struct {
		Agent struct {
			Name       string        `json:"agent"`
			TerminalID string        `json:"terminal_id"`
			Session    NativeSession `json:"agent_session"`
			Status     string        `json:"agent_status"`
		} `json:"agent"`
	} `json:"result"`
}

func sendCodexMessage(ctx context.Context, bin, paneID, message string, expected paneMeta) error {
	ref := expected.nativeSession
	if _, occupied := codexSubmissions.LoadOrStore(paneID, struct{}{}); occupied {
		return ErrSubmissionInProgress
	}
	defer codexSubmissions.Delete(paneID)

	read := func() codexSubmissionFrame {
		// Read a passive pane snapshot. The agent read operation can refuse scrollback while Codex is busy.
		out, err := terminalExecContext(ctx, bin, "pane", "read", paneID, "--source", "recent-unwrapped", "--format", "ansi", "--lines", "120").Output()
		if err != nil {
			return codexSubmissionFrame{}
		}
		return observeCodexSubmission(string(terminalEscapes.ReplaceAll(out, nil)), message)
	}
	before := read()
	originalItems := codexSubmittedItems(ref, message, time.Time{})
	sentAt := time.Now()
	exact := strings.Trim(message, "\n")
	pastePlaceholder := fmt.Sprintf("[Pasted Content %d chars]", utf8.RuneCountInString(message))
	if before.hasComposer && before.draft == pastePlaceholder {
		return ErrSubmissionUnconfirmed
	}

	retried := false
	if before.hasComposer && before.draft == exact && before.draft != "Ask Codex to do anything" {
		if err := enterCodexDraft(ctx, bin, paneID, expected); err != nil {
			return err
		}
		retried = true
	} else {
		if expected.terminalID != "" || ref.Value != "" {
			if err := checkCodexDestination(ctx, bin, paneID, expected); err != nil {
				return err
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := sendHerdrAgentMessage(ctx, bin, paneID, message, "codex"); err != nil {
			return err
		}
	}

	start := time.Now()
	nextNative := start
	var frame codexSubmissionFrame
	for time.Since(start) < codexConfirmationTimeout {
		select {
		case <-ctx.Done():
			return ErrSubmissionPending
		case <-time.After(110 * time.Millisecond):
		}
		frame = read()
		if before.hasComposer && frame.hasComposer && frame.accepted > before.accepted {
			return nil
		}
		if ref.Value != "" && time.Now().After(nextNative) {
			var since time.Time
			if originalItems == nil {
				since = sentAt
			}
			for id := range codexSubmittedItems(ref, message, since) {
				if !originalItems[id] {
					return nil
				}
			}
			nextNative = time.Now().Add(400 * time.Millisecond)
		}
		if !retried && time.Since(start) >= codexPasteSettle && before.hasComposer && frame.hasComposer &&
			(frame.draft == exact || frame.draft == pastePlaceholder) {
			if err := enterCodexDraft(ctx, bin, paneID, expected); err != nil {
				return ErrSubmissionUnconfirmed
			}
			retried = true
			nextNative = time.Time{}
		}
		if time.Since(start) >= 2*codexPasteSettle && before.hasComposer && frame.hasComposer &&
			(frame.draft == "" || (frame.draft == before.draft && frame.draft != exact)) {
			return ErrSubmissionPending
		}
	}
	if frame.hasComposer && (frame.draft == exact || frame.draft == pastePlaceholder) {
		return ErrSubmissionUnconfirmed
	}
	return ErrSubmissionPending
}
