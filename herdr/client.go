package herdr

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// PromptOption represents a selectable choice extracted from an interactive CLI menu or prompt.
type PromptOption struct {
	Key      string `json:"key"`             // Value to dispatch when clicked: e.g. "1", "2", "p", "esc"
	Label    string `json:"label"`           // Clean human-readable button text: e.g. "1. Yes, proceed (y)"
	Style    string `json:"style,omitempty"` // "approve", "always", "reject", "secondary"
	Selected bool   `json:"selected,omitempty"`
	Manual   bool   `json:"manual,omitempty"`
}

// PaneSummary describes an active Herdr or tmux pane for multi-session selection.
type PaneSummary struct {
	PaneID         string         `json:"pane_id"`
	Title          string         `json:"title,omitempty"`
	Agent          string         `json:"agent,omitempty"`
	AgentState     string         `json:"agent_state,omitempty"`
	Waiting        bool           `json:"waiting"`
	Decision       string         `json:"decision,omitempty"`
	PromptType     string         `json:"prompt_type,omitempty"`
	PromptText     string         `json:"prompt_text,omitempty"`
	PromptOptions  []PromptOption `json:"prompt_options,omitempty"`
	Focused        bool           `json:"focused,omitempty"`
	Backend        string         `json:"backend,omitempty"`
	TerminalID     string         `json:"-"`
	CompletionSeq  uint64         `json:"-"`
	StateSeq       uint64         `json:"-"`
	TmuxSession    NativeSession  `json:"-"`
	CaptureMissing bool           `json:"capture_missing,omitempty"`
	CloseVersion   string         `json:"close_version,omitempty"`
	// Keep every pane in the same observation without publishing its contents.
	observation *paneObservation
}

// AgentStatus represents the state of the monitored AI agent via Herdr or tmux.
type AgentStatus struct {
	Output           string           `json:"output"`
	Waiting          bool             `json:"waiting"`
	PromptType       string           `json:"prompt_type,omitempty"`
	PromptText       string           `json:"prompt_text,omitempty"`
	PromptOptions    []PromptOption   `json:"prompt_options,omitempty"`
	PaneID           string           `json:"pane_id,omitempty"`
	AgentState       string           `json:"agent_state,omitempty"`
	Title            string           `json:"title,omitempty"`
	HerdrOnline      bool             `json:"herdr_online"`
	Panes            []PaneSummary    `json:"panes,omitempty"`
	CodexActivity    bool             `json:"-"`
	NativeSession    NativeSession    `json:"-"`
	WorkingDir       string           `json:"-"`
	TerminalID       string           `json:"-"`
	PromptID         string           `json:"-"`
	PromptOutcome    string           `json:"-"`
	PromptInput      InteractionInput `json:"-"`
	NativeRequest    bool             `json:"-"`
	NativeRequestIDs []string         `json:"-"`
	StateSeq         uint64           `json:"-"`
}

type paneMeta struct {
	generation    uint64
	isAgent       bool
	backend       string
	agent         string
	command       string
	panePID       string
	serverPID     string
	blocked       bool
	nativeSession NativeSession
	terminalID    string
}

// ErrMultilineUnsupported indicates that a pane cannot safely submit multiline input.
var ErrMultilineUnsupported = errors.New("pane does not support multiline input")

// ErrAgentBlocked indicates that the agent is waiting for its own prompt controls.
var ErrAgentBlocked = errors.New("agent needs input")

var terminalEscapes = regexp.MustCompile("\x1b(?:\\[[0-?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|[@-_])")

// ReadScrollback reads the terminal buffer without moving the agent viewport.
func ReadScrollback(paneID string) (string, error) {
	activePaneMu.RLock()
	meta, ok := knownPanes[paneID]
	activePaneMu.RUnlock()
	if !ok {
		return "", errors.New("unknown pane")
	}
	if meta.backend == "tmux" {
		bin, err := lookPath("tmux")
		if err != nil {
			return "", err
		}
		out, err := terminalExec(bin, "capture-pane", "-p", "-t", paneID, "-S", "-").Output()
		return string(out), err
	}
	// ANSI reads are passive even when the requested history exceeds the screen height.
	out, err := terminalExec(FindHerdrBinary(), "pane", "read", paneID, "--source", "recent", "--format", "ansi", "--lines", "100000").Output()
	return string(terminalEscapes.ReplaceAll(out, nil)), err
}

var (
	execCommand       func(string, ...string) *exec.Cmd
	lookPath          = exec.LookPath
	activePaneMu      sync.RWMutex
	lastActivePane    string
	lastActiveIsAgent bool
	activeBackend     = "herdr"
	knownPanes        = make(map[string]paneMeta)
)

// FindHerdrBinary locates the Herdr CLI binary on the machine.
func FindHerdrBinary() string {
	if p, err := lookPath("herdr"); err == nil {
		return p
	}
	if p, err := lookPath("herdr-core"); err == nil {
		return p
	}

	home, err := os.UserHomeDir()
	if err == nil {
		userLocal := filepath.Join(home, ".local", "bin", "herdr")
		if _, err := os.Stat(userLocal); err == nil {
			return userLocal
		}
	}

	standardLocations := []string{
		"/usr/local/bin/herdr",
		"/opt/homebrew/bin/herdr",
		"/usr/bin/herdr",
	}
	for _, path := range standardLocations {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	return "herdr"
}

type herdrStatusOutput struct {
	Server struct {
		Status  string `json:"status"`
		Running bool   `json:"running"`
		Socket  string `json:"socket"`
	} `json:"server"`
}

type agentListOutput struct {
	Result struct {
		Agents []struct {
			Agent         string        `json:"agent"`
			AgentStatus   string        `json:"agent_status"`
			Focused       bool          `json:"focused"`
			PaneID        string        `json:"pane_id"`
			TerminalID    string        `json:"terminal_id"`
			TerminalTitle string        `json:"terminal_title"`
			StrippedTitle string        `json:"terminal_title_stripped"`
			CompletionSeq uint64        `json:"completion_seq"`
			StateSeq      uint64        `json:"state_change_seq"`
			NativeSession NativeSession `json:"agent_session"`
			Directory     string        `json:"cwd"`
			ForegroundDir string        `json:"foreground_cwd"`
		} `json:"agents"`
	} `json:"result"`
}

type paneListOutput struct {
	Result struct {
		Panes []struct {
			PaneID        string        `json:"pane_id"`
			Agent         string        `json:"agent"`
			AgentStatus   string        `json:"agent_status"`
			Focused       bool          `json:"focused"`
			TerminalTitle string        `json:"terminal_title"`
			StrippedTitle string        `json:"terminal_title_stripped"`
			TerminalID    string        `json:"terminal_id"`
			WorkspaceID   string        `json:"workspace_id"`
			Directory     string        `json:"cwd"`
			NativeSession NativeSession `json:"agent_session"`
		} `json:"panes"`
	} `json:"result"`
}

var (
	promptRegex               = regexp.MustCompile(`(?i)(\([yY]/[nN]\)|\[[yY]/[nN]\]|\([yY]es/[nN]o\)|\[[yY]es/[nN]o\]|\[[yY]\]es|proceed\?|are you sure\??|press enter|enter to confirm|allow once|allow always|always allow|allow this|yes,\s*allow|do you want to (run|execute|allow|create|edit|delete|proceed)|approval required)`)
	yesNoChoiceRegex          = regexp.MustCompile(`(?i)(\([yY]/[nN]\)|\[[yY]/[nN]\]|\([yY]es/[nN]o\)|\[[yY]es/[nN]o\]|\[[yY]\]es|proceed\?|are you sure\??|allow once|allow always|always allow|allow this|yes,\s*allow|do you want to (run|execute|allow|create|edit|delete|proceed)|approval required|\b[123]\.\s*(yes|no|allow|always allow|approve|reject|confirm|cancel)\b)`)
	numberedMenuOptionRegex   = regexp.MustCompile(`^[>❯›»*]?\s*\d+\.\s+\S+`)
	numberedOptionLineRegex   = regexp.MustCompile(`^[>❯›»*•\-]?\s*(?:\[(\d+)\]|(\d+)[\.\)\:\-])\s+(.+)$`)
	letteredOptionLineRegex   = regexp.MustCompile(`^[>❯›»*•\-]?\s*(?:\[([a-zA-Z])\]|\(([a-zA-Z])\)|([a-zA-Z])[\.\)\:\-])\s+(.+)$`)
	trailingHotkeyRegex       = regexp.MustCompile(`\s*[\(\[]([a-zA-Z0-9]|esc|escape|enter)[\)\]]\s*$`)
	footerHintRegex           = regexp.MustCompile(`(?i)(press enter|enter to confirm|esc to cancel|use arrow keys|navigate with|arrow keys|\?\s+for\s+shortcuts|shift\+tab)`)
	inlineSlashChoiceRegex    = regexp.MustCompile(`(?i)[\[\(]([a-z0-9]+(?:/[a-z0-9]+)+)[\]\)]`)
	inputPromptRegex          = regexp.MustCompile(`(?i)(^(please\s+|por\s+favor\s+)?(enter|type|input|specify|provide|write|escribe|introduce|indica|ingresa|especifica)\b[^.!?\n]{2,90}[:?]\s*$|\b(enter|type|input|specify|provide|write|escribe|introduce|indica|ingresa|especifica)\s+(your|the|a|an|tu|el|la|los|las|un|una)\s+[^.!?\n]{2,70}[:?]\s*$)`)
	shellPromptRegex          = regexp.MustCompile(`(?m)(\S+@\S+.*[%$#]\s*$|^[\w.-]+:\S*\s*[%$#]\s*$|^bash-[0-9.]+[$#]\s*$|^[❯➜›»>]\s*$|^[\w@~.-]+\s*[$#%❯➜›»>]\s*$)`)
	menuCursorPrefixRegex     = regexp.MustCompile(`^[>❯›»*]\s*`)
	tuiBorderRegex            = regexp.MustCompile(`^[\s─━═╌╍┄┅┈┉╭╮╯╰┌┐┘└├┤┬┴┼│┃║\-_=*]+$`)
	tuiInputPlaceholderRegex  = regexp.MustCompile(`(?i)^[│┃║]?\s*[>❯›»]\s*(type a message.*|reply.*|send a message.*|ask anything.*|enter a prompt.*)?\s*[│┃║]?$`)
	tuiFooterHintRegex        = regexp.MustCompile(`(?i)^\s*(\?\s+for\s+shortcuts|shift\+tab\b|ctrl\+[cd]\s+to\b|esc\s+to\s+(interrupt|cancel)\b|context:\s*\d+%|tokens:\s*\d+)`)
	activeWorkingSpinnerRegex = regexp.MustCompile(`(?m)^[│┃║]?\s*[⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏⡿⣟⣯⣷⣾⣽⣻⢿]\s+(Working|Running|Managing|Thinking|Executing|Building|Testing|Compiling)\b`)
)

var questionProgress = regexp.MustCompile(`^Question [0-9]+/[0-9]+(?: |$)`)
var questionSubmitHint = regexp.MustCompile(`(?i)\bto submit (answer|all)\b`)
var confirmationHeading = regexp.MustCompile(`(?i)^would you like to (run|make|apply|allow|execute)\b.*\?$`)
var queuedQuestion = regexp.MustCompile(`^\?\s+([1-9][0-9]* questions?)(?:\s+·\s+\d+s)?$`)
var queuedQuestionShortcut = regexp.MustCompile(`(?i)^(?:⇧\s*←|shift\+left)\s+to answer$`)
var codexQuestionFooter = regexp.MustCompile(`(?i)^(?:[>❯›»]\s*ask codex to do anything$|(?:gpt-|codex)\S*(?: [^·]+)?\s+·|←\s+for agents\b|⚠\s+\d+ warnings?\b)`)
var asyncQuestionProgress = regexp.MustCompile(`^[1-9][0-9]* of [1-9][0-9]*$`)
var asyncQuestionSubmit = regexp.MustCompile(`(?i)^(?:enter|↵|⏎)\s+submit(?:\s+|$)`)
var asyncQuestionNavigation = regexp.MustCompile(`(?i)\b(?:main prompt|prev question|next question|queued messages)\b`)

// PromptPendingQuestion identifies a question whose form is collapsed in Codex.
const PromptPendingQuestion = "pending_question"
const PromptCodexChoice = "codex_choice"
const PromptCodexReply = "codex_reply"
const PromptCodexApproval = "codex_approval"
const PromptAgyChoice = "agy_choice"
const PromptCursorChoice = "cursor_choice"
const PromptMultipleChoice = "multiple_choice"
const PromptChoiceReview = "choice_review"
const PromptNumberedChoice = "numbered_choice"
const PromptTerminalReview = "terminal_review"

func pendingQuestionText(lines []string) string {
	for i := len(lines) - 1; i >= 1 && i >= len(lines)-8; i-- {
		line := lines[i]
		if queuedQuestionShortcut.MatchString(line) {
			if matches := queuedQuestion.FindStringSubmatch(lines[i-1]); matches != nil {
				return matches[1] + " pending. Press Shift+Left in Codex to open the question form."
			}
			return ""
		}
		if !isTUIChromeLine(line) && !codexQuestionFooter.MatchString(line) &&
			!(i > 0 && strings.Contains(line, " · ") && codexQuestionFooter.MatchString(lines[i-1])) {
			// A single status row can follow the shortcut in a compact queue.
			if i >= 3 && strings.TrimLeft(lines[i-3], "•● ") == "Queued follow-up inputs" &&
				queuedQuestionShortcut.MatchString(lines[i-1]) && !strings.ContainsAny(line, "•●›?:[]") &&
				!promptRegex.MatchString(line) && !inputPromptRegex.MatchString(line) {
				continue
			}
			break
		}
	}
	return ""
}

// IsQuestionProgressLine recognizes the heading of an interactive question overlay.
func IsQuestionProgressLine(line string) bool {
	return questionProgress.MatchString(line)
}

func questionOverlay(lines []string, blockStarts []bool) (string, []PromptOption, bool) {
	for i := len(lines) - 1; i >= 0 && i >= len(lines)-8; i-- {
		if lines[i] == asyncQuestionReadHint ||
			(asyncQuestionSubmit.MatchString(lines[i]) && asyncQuestionNavigation.MatchString(strings.Join(lines[i:], " "))) {
			for j := i - 1; j >= 0; j-- {
				if asyncQuestionProgress.MatchString(lines[j]) {
					return parseQuestionChoices(lines[j:i], blockStarts[j:i], lines[i:], true)
				}
				if strings.TrimLeft(lines[j], "•● ") == "Queued follow-up inputs" && j+1 < i {
					return parseQuestionChoices(lines[j+1:i], blockStarts[j+1:i], lines[i:], true)
				}
			}
			break
		}
		if !questionSubmitHint.MatchString(lines[i]) {
			// A form only owns input while its controls end the live frame.
			// A later response, composer or queue supersedes it.
			if !codexQuestionHint.MatchString(lines[i]) && !asyncQuestionNavigation.MatchString(lines[i]) && !tuiBorderRegex.MatchString(lines[i]) && !tuiFooterHintRegex.MatchString(lines[i]) {
				break
			}
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if IsQuestionProgressLine(lines[j]) {
				return parseQuestionChoices(lines[j:i], blockStarts[j:i], lines[i:], false)
			}
		}
		break
	}
	return "", nil, false
}

// IsExplicitInputPrompt identifies an input instruction in a detected question.
func IsExplicitInputPrompt(question string) bool {
	for _, line := range strings.Split(strings.TrimSpace(question), "\n") {
		line = strings.TrimSpace(line)
		if inputPromptRegex.MatchString(line) || IsQuestionProgressLine(line) {
			return true
		}
	}
	return false
}

func isTUIChromeLine(line string) bool {
	if line == "" {
		return true
	}
	return tuiBorderRegex.MatchString(line) ||
		tuiInputPlaceholderRegex.MatchString(line) ||
		tuiFooterHintRegex.MatchString(line)
}

func lastNonEmptyLines(text string, maxLines int) string {
	rawLines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	collected := make([]string, 0, maxLines)
	for i := len(rawLines) - 1; i >= 0 && len(collected) < maxLines; i-- {
		trimmed := strings.TrimSpace(rawLines[i])
		if trimmed != "" {
			collected = append(collected, trimmed)
		}
	}
	for i, j := 0, len(collected)-1; i < j; i, j = i+1, j-1 {
		collected[i], collected[j] = collected[j], collected[i]
	}
	return strings.Join(collected, "\n")
}

func tailSliceJoin(lines []string, maxLines int) string {
	if len(lines) == 0 || maxLines <= 0 {
		return ""
	}
	start := len(lines) - maxLines
	if start < 0 {
		start = 0
	}
	return strings.Join(lines[start:], "\n")
}

func isQuestionLine(line string) bool {
	cleaned := strings.TrimSpace(strings.TrimRight(line, "\"'”’)*_` "))
	if len(cleaned) < 4 || !strings.HasSuffix(cleaned, "?") {
		return false
	}
	lower := strings.ToLower(cleaned)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return false
	}
	return true
}

func extractQuestionBlock(contentLines []string) string {
	if len(contentLines) == 0 {
		return ""
	}
	n := len(contentLines)
	start := n - 1
	// Include up to 2 preceding lines if they are part of a multi-line question or numbered options
	for start > 0 && (n-start) < 4 {
		prev := contentLines[start-1]
		if shellPromptRegex.MatchString(prev) {
			break
		}
		if numberedMenuOptionRegex.MatchString(contentLines[start]) ||
			numberedMenuOptionRegex.MatchString(prev) ||
			isQuestionLine(prev) ||
			(!strings.HasSuffix(prev, ".") && len(prev) > 20) {
			start--
		} else {
			break
		}
	}
	return strings.Join(contentLines[start:], "\n")
}

func detectOptionStyle(label string, key string) string {
	lower := strings.ToLower(label)
	if strings.Contains(lower, "always") ||
		strings.Contains(lower, "don't ask") ||
		strings.Contains(lower, "dont ask") ||
		strings.Contains(lower, "never ask") ||
		strings.Contains(lower, "remember") ||
		strings.Contains(lower, "all commands") ||
		strings.Contains(lower, "permanently") {
		return "always"
	}
	if strings.Contains(lower, "no") ||
		strings.Contains(lower, "reject") ||
		strings.Contains(lower, "deny") ||
		strings.Contains(lower, "cancel") ||
		strings.Contains(lower, "abort") ||
		strings.Contains(lower, "differently") ||
		strings.Contains(lower, "stop") ||
		strings.Contains(lower, "quit") ||
		strings.EqualFold(key, "esc") {
		return "reject"
	}
	if strings.Contains(lower, "yes") ||
		strings.Contains(lower, "approve") ||
		strings.Contains(lower, "proceed") ||
		strings.Contains(lower, "allow") ||
		strings.Contains(lower, "accept") ||
		strings.Contains(lower, "confirm") ||
		strings.Contains(lower, "run") ||
		strings.EqualFold(key, "y") {
		return "approve"
	}
	return "secondary"
}

func extractMenuOptions(contentLines []string) ([]PromptOption, int, int) {
	if len(contentLines) < 1 {
		return nil, 0, 0
	}

	endIdx := len(contentLines)
	for endIdx > 0 && footerHintRegex.MatchString(contentLines[endIdx-1]) {
		endIdx--
	}
	if endIdx < 1 {
		return nil, 0, 0
	}

	type rawOpt struct {
		key   string
		label string
	}

	// 1. Try numbered options (scanned backwards from endIdx - 1)
	collected := make([]rawOpt, 0)
	curr := endIdx - 1
	hasCursorMarker := false
	for curr >= 0 {
		line := contentLines[curr]
		if m := numberedOptionLineRegex.FindStringSubmatch(line); m != nil {
			if menuCursorPrefixRegex.MatchString(line) {
				hasCursorMarker = true
			}
			num := m[1]
			if num == "" {
				num = m[2]
			}
			text := m[3]
			cleanLabel := num + ". " + text
			key := num
			if hk := trailingHotkeyRegex.FindStringSubmatch(text); hk != nil {
				hotkey := strings.ToLower(hk[1])
				if hotkey == "esc" || hotkey == "escape" {
					key = "esc"
				}
			}
			collected = append(collected, rawOpt{key: key, label: cleanLabel})
			curr--
		} else {
			break
		}
	}
	if len(collected) >= 2 {
		for i, j := 0, len(collected)-1; i < j; i, j = i+1, j-1 {
			collected[i], collected[j] = collected[j], collected[i]
		}
		opts := make([]PromptOption, len(collected))
		hasActionStyle := false
		for i, r := range collected {
			opts[i] = PromptOption{
				Key:   r.key,
				Label: r.label,
				Style: detectOptionStyle(r.label, r.key),
			}
			if opts[i].Style == "approve" || opts[i].Style == "always" || opts[i].Style == "reject" {
				hasActionStyle = true
			}
		}
		hasFooterHint := endIdx < len(contentLines)
		if !hasFooterHint && curr >= 0 {
			hasFooterHint = footerHintRegex.MatchString(contentLines[curr])
		}
		// A numbered list is an interactive menu ONLY if it has interactive indicators:
		// an active cursor indicator, a footer navigation hint, action/approval styles.
		if hasCursorMarker || hasFooterHint || hasActionStyle {
			return opts, curr + 1, endIdx
		}
	}

	// 2. Try lettered options: a) Yes b) No
	collected = make([]rawOpt, 0)
	curr = endIdx - 1
	hasCursorMarker = false
	for curr >= 0 {
		line := contentLines[curr]
		if m := letteredOptionLineRegex.FindStringSubmatch(line); m != nil {
			if menuCursorPrefixRegex.MatchString(line) {
				hasCursorMarker = true
			}
			letter := m[1]
			if letter == "" {
				letter = m[2]
			}
			if letter == "" {
				letter = m[3]
			}
			text := m[4]
			cleanLabel := letter + ". " + text
			collected = append(collected, rawOpt{key: strings.ToLower(letter), label: cleanLabel})
			curr--
		} else {
			break
		}
	}
	if len(collected) >= 2 {
		for i, j := 0, len(collected)-1; i < j; i, j = i+1, j-1 {
			collected[i], collected[j] = collected[j], collected[i]
		}
		opts := make([]PromptOption, len(collected))
		hasActionStyle := false
		for i, r := range collected {
			opts[i] = PromptOption{
				Key:   r.key,
				Label: r.label,
				Style: detectOptionStyle(r.label, r.key),
			}
			if opts[i].Style == "approve" || opts[i].Style == "always" || opts[i].Style == "reject" {
				hasActionStyle = true
			}
		}
		hasFooterHint := endIdx < len(contentLines)
		if !hasFooterHint && curr >= 0 {
			hasFooterHint = footerHintRegex.MatchString(contentLines[curr])
		}
		if hasCursorMarker || hasFooterHint || hasActionStyle {
			return opts, curr + 1, endIdx
		}
	}

	// 3. Try inline slash choice on last line, e.g. "Allow? [y/N/a]"
	lastLine := contentLines[endIdx-1]
	if m := inlineSlashChoiceRegex.FindStringSubmatch(lastLine); m != nil {
		parts := strings.Split(m[1], "/")
		if len(parts) >= 2 {
			opts := make([]PromptOption, 0, len(parts))
			for _, p := range parts {
				pTrim := strings.TrimSpace(p)
				if pTrim == "" {
					continue
				}
				key := strings.ToLower(pTrim)
				label := pTrim
				switch strings.ToLower(pTrim) {
				case "y", "yes":
					label = "Yes (" + pTrim + ")"
				case "n", "no":
					label = "No (" + pTrim + ")"
				case "a", "always":
					label = "Always (" + pTrim + ")"
				case "c", "cancel":
					label = "Cancel (" + pTrim + ")"
					key = "esc"
				}
				opts = append(opts, PromptOption{
					Key:   key,
					Label: label,
					Style: detectOptionStyle(label, key),
				})
			}
			if len(opts) >= 2 {
				return opts, endIdx - 1, endIdx
			}
		}
	}

	return nil, 0, 0
}

// analyzePrompt inspects terminal output and agent state to determine whether the agent is waiting,
// whether the prompt is a Yes/No confirmation ("confirm") or an open question/input ("question"),
// extracts the highlighted prompt text, and parses structured prompt options when available.
func analyzePrompt(outputText, agentState string, initiallyWaiting bool) (bool, string, string, []PromptOption) {
	trimmedOut := strings.TrimSpace(outputText)
	if trimmedOut == "" ||
		strings.HasPrefix(trimmedOut, "Terminal active (waiting for") ||
		strings.HasPrefix(trimmedOut, "⚡ Herdr") {
		if initiallyWaiting {
			return true, "confirm", "", nil
		}
		return false, "", "", nil
	}

	nonEmpty, blockStarts := promptLines(outputText)
	if len(nonEmpty) == 0 {
		if initiallyWaiting {
			return true, "confirm", "", nil
		}
		return false, "", "", nil
	}

	// If sitting at an OS shell prompt and not reported blocked by Herdr, it is not waiting on an agent prompt.
	if !initiallyWaiting && shellPromptRegex.MatchString(nonEmpty[len(nonEmpty)-1]) {
		return false, "", "", nil
	}

	// Strip trailing TUI chrome (borders, empty input prompt `❯`, shortcut hints) from the bottom.
	contentEnd := len(nonEmpty)
	for contentEnd > 0 && isTUIChromeLine(nonEmpty[contentEnd-1]) {
		contentEnd--
	}
	contentLines := nonEmpty[:contentEnd]
	if len(contentLines) == 0 {
		if initiallyWaiting {
			return true, "confirm", tailSliceJoin(nonEmpty, 3), nil
		}
		return false, "", "", nil
	}

	lastContent := contentLines[len(contentLines)-1]
	if !initiallyWaiting && shellPromptRegex.MatchString(lastContent) {
		return false, "", "", nil
	}

	contentTail := tailSliceJoin(contentLines, 6)
	contentTail5 := tailSliceJoin(contentLines, 5)

	if question, options, editable := questionOverlay(contentLines, blockStarts[:contentEnd]); question != "" {
		if editable {
			return true, PromptCodexReply, question, nil
		}
		if len(options) > 0 {
			return true, PromptCodexChoice, question, options
		}
		return true, "question", question, nil
	}

	// Check for other structured menus (numbered, lettered, or inline slash choices).
	opts, optStart, optEnd := extractMenuOptions(contentLines)
	if len(opts) >= 2 {
		contextEnd := optStart
		if optStart == 0 || optEnd-optStart == 1 {
			contextEnd++
		}
		context := contentLines[:contextEnd]
		pType := "confirm"
		hasApprove := false
		for _, o := range opts {
			if o.Style == "approve" {
				hasApprove = true
				break
			}
		}
		if !hasApprove {
			pType = "question"
		} else {
			for i := len(context) - 1; i >= 0; i-- {
				if confirmationHeading.MatchString(context[i]) {
					context = context[i:]
					break
				}
			}
		}
		return true, pType, strings.Join(context, "\n"), opts
	}
	if question := pendingQuestionText(contentLines); question != "" {
		return true, PromptPendingQuestion, question, nil
	}

	// A menu at the bottom can follow a spinner retained in the detection snapshot.
	// Keep the spinner guard for other output, where it may still be active.
	if !initiallyWaiting && activeWorkingSpinnerRegex.MatchString(outputText) {
		return false, "", "", nil
	}

	// 1. Check for confirmation / TUI menu prompt
	if promptRegex.MatchString(contentTail) {
		// Distinguish a Yes/No confirmation from a multiple-choice question menu
		hasNumberedOpts := false
		for _, l := range contentLines[max(0, len(contentLines)-5):] {
			if numberedMenuOptionRegex.MatchString(l) {
				hasNumberedOpts = true
				break
			}
		}
		context := contentLines[max(0, len(contentLines)-6):]
		for i := len(context) - 1; i >= 0; i-- {
			if isTUIChromeLine(context[i]) && promptRegex.MatchString(strings.Join(context[i+1:], "\n")) {
				context = context[i+1:]
				break
			}
		}
		promptText := strings.Join(context, "\n")
		if hasNumberedOpts && !yesNoChoiceRegex.MatchString(contentTail) {
			return true, "question", promptText, nil
		}
		return true, "confirm", promptText, nil
	}

	// 2. Check for explicit text-input prompt (e.g. "Enter file path:", "Escribe el nombre:")
	if inputPromptRegex.MatchString(lastContent) {
		return true, "question", extractQuestionBlock(contentLines), nil
	}

	// 3. Check for conversational or interactive question when the agent is not actively streaming ("working")
	if initiallyWaiting {
		if isQuestionLine(lastContent) {
			return true, "question", extractQuestionBlock(contentLines), nil
		}
	} else if agentState != "working" {
		// Only consider an unblocked agent as waiting on a question if it has trailing TUI chrome
		// (e.g. an interactive agent TUI prompt box with input cursor)
		if contentEnd < len(nonEmpty) && isQuestionLine(lastContent) {
			return true, "question", extractQuestionBlock(contentLines), nil
		}
	}

	// 4. If Herdr explicitly reported the agent as blocked, inspect recent lines for question vs confirm
	if initiallyWaiting {
		for i := len(contentLines) - 1; i >= 0 && i >= len(contentLines)-4; i-- {
			if isQuestionLine(contentLines[i]) || inputPromptRegex.MatchString(contentLines[i]) {
				return true, "question", contentTail5, nil
			}
		}
		return true, "confirm", contentTail5, nil
	}

	return false, "", "", nil
}

// GetStatus checks the current status of Herdr or returns a defensive fallback when inactive.
func GetStatus() (AgentStatus, error) {
	status, _, err := GetStatusWithPanes("")
	return status, err
}

// GetStatusWithPanes returns the selected pane's status, a list of all waiting panes (for multi-session alerts),
// and populates status.Panes with every detected Herdr or tmux pane.
func GetStatusWithPanes(preferredPane string) (AgentStatus, []AgentStatus, error) {
	return readInventory(context.Background(), preferredPane, false)
}

func readInventory(parent context.Context, preferredPane string, targetOnly bool) (AgentStatus, []AgentStatus, error) {
	generation := inventorySequence.Add(1)
	bin := FindHerdrBinary()

	// One budget for the inventory, independent of the number of worker batches.
	ctx, cancel := context.WithTimeout(parent, 6*time.Second)
	defer cancel()
	// 1. Check Herdr server status
	cmdStatus := terminalExecContext(ctx, bin, "status", "--json")
	statusRaw, err := cmdStatus.Output()
	if err != nil {
		// Fallback check for legacy herdr-core format
		var legacyStatus AgentStatus
		if jsonErr := json.Unmarshal(statusRaw, &legacyStatus); jsonErr == nil && legacyStatus.Output != "" {
			legacyStatus.HerdrOnline = true
			return legacyStatus, nil, nil
		}
		// Fallback to tmux if Herdr is unavailable
		if tmuxStatus, tmuxWaiting, ok := readTmux(ctx, preferredPane, targetOnly, generation); ok {
			return tmuxStatus, tmuxWaiting, nil
		}
		return AgentStatus{
			Output:      "⚡ Herdr / tmux offline or inactive",
			Waiting:     false,
			HerdrOnline: false,
		}, nil, err
	}

	var statusData herdrStatusOutput
	if err := json.Unmarshal(statusRaw, &statusData); err != nil {
		// Try legacy format
		var legacyStatus AgentStatus
		if jsonErr := json.Unmarshal(statusRaw, &legacyStatus); jsonErr == nil && legacyStatus.Output != "" {
			legacyStatus.HerdrOnline = true
			return legacyStatus, nil, nil
		}
	}

	// 2. Query native `herdr agent list` for direct agent telemetry (agy, claude, etc.)
	panes := make([]PaneSummary, 0)
	metaMap := make(map[string]paneMeta)
	terminalIDs := make(map[string]string)
	nativeSessions := make(map[string]NativeSession)
	paneDirectories := make(map[string]string)

	if agentsRaw, agentErr := terminalExecContext(ctx, bin, "agent", "list").Output(); agentErr == nil {
		var agentsData agentListOutput
		if json.Unmarshal(agentsRaw, &agentsData) == nil && len(agentsData.Result.Agents) > 0 {
			for _, a := range agentsData.Result.Agents {
				if targetOnly && a.PaneID != preferredPane {
					continue
				}
				// Activity decorations change at the end of a turn, independently
				// of the conversation. Prefer the backend's stable title.
				title := cmp.Or(a.StrippedTitle, a.TerminalTitle, a.Agent)
				panes = append(panes, PaneSummary{
					PaneID:        a.PaneID,
					Title:         title,
					Agent:         a.Agent,
					AgentState:    a.AgentStatus,
					Waiting:       a.AgentStatus == "blocked",
					Focused:       a.Focused,
					Backend:       "herdr",
					TerminalID:    a.TerminalID,
					CompletionSeq: a.CompletionSeq,
					StateSeq:      a.StateSeq,
				})
				metaMap[a.PaneID] = paneMeta{isAgent: true, backend: "herdr", agent: a.Agent}
				terminalIDs[a.PaneID] = a.TerminalID
				nativeSessions[a.PaneID] = sessionForAgent(a.NativeSession, a.Agent)
				paneDirectories[a.PaneID] = a.Directory
				if a.Directory == "" {
					paneDirectories[a.PaneID] = a.ForegroundDir
				}
			}
		}
	}

	// 2b. Merge or fallback to `herdr pane list` so non-registered panes are also monitored
	cmdPanes := terminalExecContext(ctx, bin, "pane", "list")
	panesRaw, panesErr := cmdPanes.Output()
	if panesErr == nil {
		var panesData paneListOutput
		if json.Unmarshal(panesRaw, &panesData) == nil {
			for _, p := range panesData.Result.Panes {
				if targetOnly && p.PaneID != preferredPane {
					continue
				}
				if paneDirectories[p.PaneID] == "" {
					paneDirectories[p.PaneID] = p.Directory
				}
				if meta, exists := metaMap[p.PaneID]; exists {
					// The inventories are separate reads. Never combine identities
					// across a terminal replacement or a conversation switch.
					agentRef := nativeSessions[p.PaneID]
					paneRef := sessionForAgent(p.NativeSession, meta.agent)
					if (p.TerminalID != "" && terminalIDs[p.PaneID] != "" && p.TerminalID != terminalIDs[p.PaneID]) ||
						(p.Agent != "" && !strings.EqualFold(meta.agent, p.Agent)) ||
						(agentRef.Value != "" && paneRef.Value != "" && agentRef != paneRef) {
						return AgentStatus{}, nil, errors.New("pane identity changed during observation")
					}
					if agentRef.Value == "" {
						nativeSessions[p.PaneID] = paneRef
					}
					continue
				}
				panes = append(panes, PaneSummary{
					PaneID:     p.PaneID,
					Title:      cmp.Or(p.StrippedTitle, p.TerminalTitle),
					Agent:      p.Agent,
					AgentState: p.AgentStatus,
					Waiting:    p.AgentStatus == "blocked",
					Focused:    p.Focused,
					Backend:    "herdr",
					TerminalID: p.TerminalID,
				})
				metaMap[p.PaneID] = paneMeta{isAgent: p.Agent != "", backend: "herdr", agent: p.Agent}
				nativeSessions[p.PaneID] = sessionForAgent(p.NativeSession, p.Agent)
				paneDirectories[p.PaneID] = p.Directory
			}
		}
	}

	if len(panes) == 0 {
		if panesErr != nil {
			return AgentStatus{
				Output:      "⚡ Herdr server running (no active panes found)",
				Waiting:     false,
				HerdrOnline: true,
			}, nil, nil
		}
		return AgentStatus{
			Output:      "⚡ Herdr server running (no active panes)",
			Waiting:     false,
			HerdrOnline: true,
		}, nil, nil
	}

	// 3. Read and analyze all panes so prompts/questions on unfocused panes are always detected and notified
	outputs := readPaneBatch(bin, panes, func(bin, id string) string { return readPaneContext(ctx, bin, id) })
	waitingStatuses := make([]AgentStatus, 0)
	for i := range panes {
		pOut := outputs[i]
		if strings.TrimSpace(pOut) == "" {
			panes[i].CaptureMissing = true
			pOut = "Terminal active (waiting for agent activity in pane " + panes[i].PaneID + ")"
		}
		isWait, pType, pText, pOpts := observeTerminalPrompt(pOut, panes[i].Agent, panes[i].AgentState, "herdr", panes[i].StateSeq, panes[i].Waiting)
		if panes[i].CaptureMissing {
			isWait, pType, pText, pOpts = false, "", "", nil
		}
		if panes[i].TerminalID != "" {
			panes[i].CloseVersion = terminalDigest(panes[i].TerminalID)
		}
		panes[i].Waiting = isWait
		meta := metaMap[panes[i].PaneID]
		meta.blocked = isWait
		meta.terminalID = panes[i].TerminalID
		metaMap[panes[i].PaneID] = meta
		panes[i].PromptType = pType
		panes[i].PromptText = pText
		panes[i].PromptOptions = pOpts
		id := panes[i].PaneID
		if nativeSessions[id].Value == "" && strings.EqualFold(panes[i].Agent, "vibe") {
			nativeSessions[id] = vibeSession(panes[i].TerminalID)
		}
		panes[i].observation = &paneObservation{pOut, paneDirectories[id], nativeSessions[id]}
		if isWait {
			waitingStatuses = append(waitingStatuses, panes[i].status())
		}
	}

	// 4. Pick selected pane: preferredPane -> first waiting/blocked -> focused -> first
	selectedIdx := 0
	foundPreferred := false
	if preferredPane != "" {
		for i, p := range panes {
			if p.PaneID == preferredPane {
				selectedIdx = i
				foundPreferred = true
				break
			}
		}
	}
	if !foundPreferred {
		for i, p := range panes {
			if p.Focused {
				selectedIdx = i
				break
			}
		}
		for i, p := range panes {
			if p.Waiting {
				selectedIdx = i
				break
			}
		}
	}

	selected := panes[selectedIdx]
	selectedMeta := metaMap[selected.PaneID]
	activePaneMu.Lock()
	if !targetOnly {
		lastActivePane = selected.PaneID
		lastActiveIsAgent = selectedMeta.isAgent
		activeBackend = "herdr"
	}
	for k, v := range metaMap {
		v.nativeSession = nativeSessions[k]
		rememberPane(k, v, generation)
	}
	activePaneMu.Unlock()

	status := selected.status()
	status.Panes = panes
	return status, waitingStatuses, nil
}

// SendAction dispatches an action (approve, reject, enter, or text input) to the currently active pane.
func SendAction(action string) error {
	activePaneMu.RLock()
	paneID := lastActivePane
	activePaneMu.RUnlock()
	return SendActionToPane(paneID, action)
}

// SendActionToPane dispatches an action to a specific Herdr or tmux paneID.
func SendActionToPane(paneID, action string) error {
	activePaneMu.RLock()
	if paneID == "" {
		paneID = lastActivePane
	}
	meta, ok := knownPanes[paneID]
	isAgent := lastActiveIsAgent
	backend := activeBackend
	if ok {
		isAgent = meta.isAgent
		backend = meta.backend
	}
	activePaneMu.RUnlock()

	if strings.ContainsRune(action, '\n') {
		return SendMessageToPane(paneID, action)
	}

	cleanAction := strings.TrimSpace(action)
	if backend == "tmux" {
		return sendTmuxAction(paneID, cleanAction)
	}

	bin := FindHerdrBinary()
	if paneID == "" {
		paneID = "w1:p1"
	}
	if strings.EqualFold(meta.agent, "vibe") {
		switch strings.ToLower(cleanAction) {
		case "approve":
			return sendQuestionKeys(bin, paneID, []string{"y"})
		case "reject":
			return sendQuestionKeys(bin, paneID, []string{"n"})
		}
	}

	switch strings.ToLower(cleanAction) {
	case "approve", "y", "yes":
		return terminalExec(bin, "pane", "send-keys", paneID, "y", "enter").Run()
	case "reject", "n", "no":
		return terminalExec(bin, "pane", "send-keys", paneID, "n", "enter").Run()
	case "enter":
		return terminalExec(bin, "pane", "send-keys", paneID, "enter").Run()
	case "esc", "escape":
		return terminalExec(bin, "pane", "send-keys", paneID, "esc").Run()
	case "left", "right", "up", "down":
		return terminalExec(bin, "pane", "send-keys", paneID, strings.ToLower(cleanAction)).Run()
	default:
		// Prefer native `herdr agent prompt` for AI agent panes so TUI apps submit instead of inserting a newline.
		if isAgent {
			return sendHerdrAgentMessage(context.Background(), bin, paneID, cleanAction, meta.agent)
		}
		// Fallback: send literal text WITHOUT trailing '\n', then press Enter key explicitly.
		if err := terminalExec(bin, "pane", "send-text", paneID, cleanAction).Run(); err != nil {
			return err
		}
		return terminalExec(bin, "pane", "send-keys", paneID, "enter").Run()
	}
}

// SendMessageToPane submits a literal message without interpreting it as an approval or key.
func SendMessageToPane(paneID, message string) error {
	return sendMessage(context.Background(), paneID, message, nil)
}

// SendObservedMessage rejects recycled destinations if polling refreshes
// the pane registry between validation and dispatch.
func SendObservedMessage(ctx context.Context, status AgentStatus, message string) error {
	return sendMessage(ctx, status.PaneID, message, &status)
}

func sendMessage(ctx context.Context, paneID, message string, observed *AgentStatus) error {
	activePaneMu.RLock()
	meta, ok := knownPanes[paneID]
	activePaneMu.RUnlock()
	if !ok {
		if strings.ContainsRune(message, '\n') {
			return ErrMultilineUnsupported
		}
		return errors.New("unknown pane")
	}
	if observed != nil && (observed.TerminalID != meta.terminalID || observed.NativeSession != meta.nativeSession) {
		return ErrAgentBlocked
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if meta.blocked {
		return ErrAgentBlocked
	}
	if meta.backend == "herdr" && meta.isAgent {
		bin := FindHerdrBinary()
		if strings.EqualFold(meta.agent, "codex") {
			return sendCodexMessage(ctx, bin, paneID, message, meta)
		}
		return sendHerdrAgentMessage(ctx, bin, paneID, message, meta.agent)
	}
	if meta.backend == "tmux" {
		return sendTmuxMessage(paneID, message, meta)
	}
	if strings.ContainsRune(message, '\n') {
		return ErrMultilineUnsupported
	}
	bin := FindHerdrBinary()
	if err := terminalExecContext(ctx, bin, "pane", "send-text", paneID, message).Run(); err != nil {
		return err
	}
	return terminalExecContext(ctx, bin, "pane", "send-keys", paneID, "enter").Run()
}

func sendHerdrAgentMessage(ctx context.Context, bin, paneID, message, agent string) error {
	// Herdr writes a bracketed paste and Enter as one submission.
	if _, err := terminalExecContext(ctx, bin, "agent", "prompt", paneID, message).Output(); err != nil {
		var exit *exec.ExitError
		var reply struct {
			Error struct{ Code string } `json:"error"`
		}
		if !errors.As(err, &exit) || json.Unmarshal(exit.Stderr, &reply) != nil || reply.Error.Code != "agent_blocked" {
			return err
		}
		// A plain write-in prompt accepts direct text. Structured choices use their own reviewed actions.
		waiting, kind, prompt, options := analyzePanePrompt(readPaneContext(ctx, bin, paneID), agent, "blocked", true)
		if !waiting || kind != "question" || len(options) != 0 || !IsExplicitInputPrompt(prompt) {
			return ErrAgentBlocked
		}
		return terminalExecContext(ctx, bin, "pane", "run", paneID, message).Run()
	}
	return nil
}

// WatchAgentBlocked listens on `herdr agent wait <pane> --until blocked` for instant event-driven notifications.
func WatchAgentBlocked(stop <-chan struct{}, onBlocked func()) {
	for {
		select {
		case <-stop:
			return
		default:
		}

		activePaneMu.RLock()
		paneID := lastActivePane
		isAgent := lastActiveIsAgent
		backend := activeBackend
		activePaneMu.RUnlock()

		if backend != "herdr" || !isAgent || paneID == "" {
			select {
			case <-stop:
				return
			case <-time.After(1500 * time.Millisecond):
			}
			continue
		}

		bin := FindHerdrBinary()
		err := terminalExec(bin, "agent", "wait", paneID, "--until", "blocked", "--timeout", "15000").Run()
		if err == nil && onBlocked != nil {
			onBlocked()
		}

		select {
		case <-stop:
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func getTmuxStatus(preferredPane string) (AgentStatus, []AgentStatus, bool) {
	return readTmux(context.Background(), preferredPane, false, inventorySequence.Add(1))
}

func readTmux(ctx context.Context, preferredPane string, targetOnly bool, generation uint64) (AgentStatus, []AgentStatus, bool) {
	tmuxBin, err := lookPath("tmux")
	if err != nil {
		return AgentStatus{}, nil, false
	}

	format := "#{pane_id}|#{pane_active}|#{session_attached}|#{pane_pid}|#{pid}|#{pane_current_command}|#{" +
		tmuxActivityOption + "}|#{session_name}:#{window_index}.#{pane_index} #{pane_title}"
	out, err := terminalExecContext(ctx, tmuxBin, "list-panes", "-a", "-F", format).Output()
	if err != nil {
		return AgentStatus{}, nil, false
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	panes := make([]PaneSummary, 0, len(lines))
	outputs := make(map[string]string, len(lines))
	metadata := make(map[string]paneMeta, len(lines))
	waitingStatuses := make([]AgentStatus, 0)

	for _, line := range lines {
		parts := strings.SplitN(line, "|", 8)
		if len(parts) != 8 || !tmuxPaneID.MatchString(parts[0]) {
			continue
		}
		id := parts[0]
		if targetOnly && id != preferredPane {
			continue
		}
		focused := parts[1] == "1" && parts[2] == "1"
		command := parts[5]
		agent := tmuxAgent(command)
		title := strings.TrimSpace(parts[7])
		var terminalID string
		if tmuxPID.MatchString(parts[3]) && tmuxPID.MatchString(parts[4]) {
			terminalID = "tmux:" + parts[4] + ":" + parts[3]
		}

		readRaw, capErr := terminalExecContext(ctx, tmuxBin, "capture-pane", "-p", "-t", id, "-S", "-80").Output()
		if capErr != nil {
			continue
		}
		outputText := string(readRaw)
		if strings.TrimSpace(outputText) == "" {
			outputText = "Terminal active (waiting for activity in tmux pane " + id + ")"
		}
		state := "tmux"
		isWaiting, promptType, promptText, promptOpts := observeTerminalPrompt(outputText, agent, state, "tmux", 0, false)

		panes = append(panes, PaneSummary{
			PaneID:        id,
			Title:         title,
			Agent:         agent,
			AgentState:    state,
			Waiting:       isWaiting,
			PromptType:    promptType,
			PromptText:    promptText,
			PromptOptions: promptOpts,
			Focused:       focused,
			Backend:       "tmux",
			TerminalID:    terminalID,
		})
		outputs[id] = outputText
		panes[len(panes)-1].TmuxSession = tmuxNativeSession(agent, parts[6], parts[3])
		metadata[id] = paneMeta{
			terminalID: terminalID, nativeSession: panes[len(panes)-1].TmuxSession,
			isAgent: agent != "", backend: "tmux", agent: agent, command: command,
			panePID: parts[3], serverPID: parts[4],
			blocked: isWaiting,
		}

		if isWaiting {
			waitingStatuses = append(waitingStatuses, AgentStatus{
				Output:        outputText,
				Waiting:       true,
				PromptType:    promptType,
				PromptText:    promptText,
				PromptOptions: promptOpts,
				PaneID:        id,
				AgentState:    state,
				Title:         title,
				HerdrOnline:   true,
				TerminalID:    terminalID,
			})
		}
	}

	if len(panes) == 0 {
		return AgentStatus{}, nil, false
	}

	selectedIdx := 0
	foundPreferred := false
	if preferredPane != "" {
		for i, p := range panes {
			if p.PaneID == preferredPane {
				selectedIdx = i
				foundPreferred = true
				break
			}
		}
	}
	if !foundPreferred {
		for i, p := range panes {
			if p.Focused {
				selectedIdx = i
				break
			}
		}
		for i, p := range panes {
			if p.Waiting {
				selectedIdx = i
				break
			}
		}
	}

	selected := panes[selectedIdx]

	activePaneMu.Lock()
	if !targetOnly {
		lastActivePane = selected.PaneID
		lastActiveIsAgent = metadata[selected.PaneID].isAgent
		activeBackend = "tmux"
	}
	for id, meta := range metadata {
		rememberPane(id, meta, generation)
	}
	activePaneMu.Unlock()

	native := selected.TmuxSession
	var dir string
	if native.Value != "" {
		if raw, err := terminalExecContext(ctx, tmuxBin, "display-message", "-p", "-t", selected.PaneID, "#{pane_current_path}").Output(); err == nil {
			dir = strings.TrimSuffix(string(raw), "\n")
		}
	}
	return AgentStatus{
		Output:        outputs[selected.PaneID],
		Waiting:       selected.Waiting,
		PromptType:    selected.PromptType,
		PromptText:    selected.PromptText,
		PromptOptions: selected.PromptOptions,
		PaneID:        selected.PaneID,
		AgentState:    selected.AgentState,
		Title:         selected.Title,
		HerdrOnline:   true,
		Panes:         panes,
		CodexActivity: selected.Agent == "codex",
		NativeSession: native,
		WorkingDir:    dir,
		TerminalID:    selected.TerminalID,
	}, waitingStatuses, true
}

func sendTmuxAction(paneID, cleanAction string) error {
	tmuxBin, err := lookPath("tmux")
	if err != nil {
		tmuxBin = "tmux"
	}
	if paneID == "" {
		paneID = "0"
	}

	switch strings.ToLower(cleanAction) {
	case "approve", "y", "yes":
		return terminalExec(tmuxBin, "send-keys", "-t", paneID, "y", "Enter").Run()
	case "reject", "n", "no":
		return terminalExec(tmuxBin, "send-keys", "-t", paneID, "n", "Enter").Run()
	case "enter":
		return terminalExec(tmuxBin, "send-keys", "-t", paneID, "Enter").Run()
	case "esc", "escape":
		return terminalExec(tmuxBin, "send-keys", "-t", paneID, "Escape").Run()
	case "left", "right", "up", "down":
		direction := strings.ToLower(cleanAction)
		return terminalExec(tmuxBin, "send-keys", "-t", paneID, strings.ToUpper(direction[:1])+direction[1:]).Run()
	default:
		if err := terminalExec(tmuxBin, "send-keys", "-t", paneID, "-l", cleanAction).Run(); err != nil {
			return err
		}
		return terminalExec(tmuxBin, "send-keys", "-t", paneID, "Enter").Run()
	}
}
