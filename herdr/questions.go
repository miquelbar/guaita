package herdr

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

func readPane(bin, id string) string {
	// Both sources are passive and leave the active viewport untouched.
	raw, err := execCommand(bin, "pane", "read", id, "--source", "detection").Output()
	if err != nil || len(raw) == 0 {
		raw, _ = execCommand(bin, "pane", "read", id, "--source", "visible").Output()
	}
	return string(raw)
}

func parseQuestionChoices(lines, footer []string) (string, []PromptOption) {
	full := strings.Join(lines, "\n")
	var options []PromptOption
	start := len(lines)
	for i, line := range lines[1:] {
		if match := numberedOptionLineRegex.FindStringSubmatch(line); match != nil {
			key := match[1] + match[2]
			if key != strconv.Itoa(len(options)+1) || len(key) != 1 {
				return full, nil
			}
			if len(options) == 0 {
				start = i + 1
			}
			options = append(options, PromptOption{Key: key, Label: match[3]})
		} else if len(options) > 0 {
			options[len(options)-1].Label += "\n" + line
		}
	}
	if start < 2 || len(options) == 0 {
		return full, nil
	}
	// Notes change how Codex routes numeric keys. Leave input with the terminal in that case.
	if strings.Contains(strings.Join(footer, " "), "to clear notes") {
		return full, nil
	}
	return strings.Join(lines[:start], "\n"), options
}

// IsCodexQuestion reports whether an interactive question uses Codex's question form.
func IsCodexQuestion(kind string) bool {
	return kind == PromptPendingQuestion || kind == PromptCodexChoice
}

// QuestionActionID binds a web action to the question and options shown in its snapshot.
func QuestionActionID(kind, prompt string, options []PromptOption) string {
	if !IsCodexQuestion(kind) {
		return ""
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "%q:%q", kind, prompt)
	for _, option := range options {
		fmt.Fprintf(hash, ":%q:%q", option.Key, option.Label)
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

var ErrQuestionChanged = errors.New("the question is no longer available")

var questionActions = struct {
	sync.Mutex
	sent map[string]time.Time
}{sent: make(map[string]time.Time)}

// SendQuestionAction opens a collapsed form or applies a numbered choice to the observed form.
func SendQuestionAction(paneID, expectedID, choice string) error {
	activePaneMu.RLock()
	meta := knownPanes[paneID]
	activePaneMu.RUnlock()
	if meta.backend != "herdr" || !strings.EqualFold(meta.agent, "codex") || expectedID == "" {
		return ErrQuestionChanged
	}

	questionActions.Lock()
	defer questionActions.Unlock()
	bin := FindHerdrBinary()
	_, kind, prompt, options := analyzePrompt(readPane(bin, paneID), "", false)
	if QuestionActionID(kind, prompt, options) != expectedID {
		return ErrQuestionChanged
	}
	key := ""
	if kind == PromptPendingQuestion && choice == "open" {
		key = "shift+left"
	} else if kind == PromptCodexChoice {
		for _, option := range options {
			if option.Key == choice {
				key = option.Key
				break
			}
		}
	}
	if key == "" {
		return ErrQuestionChanged
	}

	now := time.Now()
	for id, sent := range questionActions.sent {
		if now.Sub(sent) >= 2*time.Second {
			delete(questionActions.sent, id)
		}
	}
	request := paneID + ":" + expectedID
	if _, exists := questionActions.sent[request]; exists {
		return ErrQuestionChanged
	}
	if err := execCommand(bin, "pane", "send-keys", paneID, key).Run(); err != nil {
		return err
	}
	questionActions.sent[request] = time.Now()
	return nil
}
