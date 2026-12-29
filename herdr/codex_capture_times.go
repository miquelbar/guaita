package herdr

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const captureReadBudget int64 = 48 << 20

type capturedTimeKey struct {
	role string
	line string
}

func codexTimeAnchors(output string) []capturedTimeKey {
	lines := strings.Split(output, "\n")
	end := len(lines)
	for i := len(lines) - 1; i >= 0; i-- {
		if !codexSubmissionFooter(lines[i]) {
			continue
		}
		for j := i - 1; j >= 0 && !codexScreenBullet.MatchString(lines[j]); j-- {
			if strings.HasPrefix(lines[j], "› ") || strings.TrimSpace(lines[j]) == "›" {
				end = j
				break
			}
		}
		break
	}

	var anchors []capturedTimeKey
	for i, line := range lines[:end] {
		switch {
		case strings.HasPrefix(line, "› "):
			text := codexActivityText(strings.TrimPrefix(line, "› "))
			if text != "" && !strings.HasPrefix(text, "[Pasted Content ") {
				anchors = append(anchors, capturedTimeKey{role: "user", line: text})
			}
		case codexScreenBullet.MatchString(line):
			text := codexScreenBullet.FindStringSubmatch(line)[1]
			if codexScreenStatus.MatchString(text) || (i+1 < end && codexToolOutput(lines[i+1])) {
				continue
			}
			anchors = append(anchors, capturedTimeKey{role: "agent", line: codexActivityText(text)})
		}
	}
	return anchors
}

type codexCaptureTimes struct {
	window  string
	matched map[string]string
	checked time.Time
	times   map[string]string
}

// AddCodexCaptureTimes corroborates visible text only. Never return additional
// transcript content, session identifiers or permissions from a candidate.
func (reader *ActivityReader) AddCodexCaptureTimes(snapshot *ActivitySnapshot, cwd, capture string) {
	if snapshot == nil || !filepath.IsAbs(cwd) {
		return
	}
	capture = withoutCodexSidebar(boundCodexCapture(capture))
	anchors := codexTimeAnchors(capture)
	if len(anchors) < 2 {
		return
	}

	reader.codexTimesMu.Lock()
	defer reader.codexTimesMu.Unlock()
	key := snapshot.Session + "\x00" + cwd
	cache := reader.codexTimes[key]
	if time.Since(cache.checked) < 5*time.Second && cache.window == capture {
		snapshot.CapturedTimes, snapshot.MatchedText = cache.times, cache.matched
		return
	}
	snapshot.CapturedTimes, snapshot.MatchedText = findCodexCaptureTimes(cwd, anchors, capture)
	if reader.codexTimes == nil || len(reader.codexTimes) >= 8 {
		reader.codexTimes = make(map[string]codexCaptureTimes)
	}
	reader.codexTimes[key] = codexCaptureTimes{window: capture, times: snapshot.CapturedTimes, matched: snapshot.MatchedText, checked: time.Now()}
}

func findCodexCaptureTimes(cwd string, anchors []capturedTimeKey, capture string) (map[string]string, map[string]string) {
	base := filepath.Join(activityRoot("CODEX_HOME", ".codex"), "sessions")
	if !filepath.IsAbs(base) {
		return nil, nil
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, nil
	}
	defer root.Close()

	counts := make(map[capturedTimeKey]int)
	for _, anchor := range anchors {
		counts[anchor]++
	}
	// Match the two latest distinct, substantive lines in order. Short or
	// repeated replies can receive times after those lines establish the source.
	var evidence []capturedTimeKey
	for _, anchor := range slices.Backward(anchors) {
		if counts[anchor] == 1 && len(anchor.line) >= 24 {
			evidence = append(evidence, anchor)
			if len(evidence) == 2 {
				break
			}
		}
	}
	if len(evidence) != 2 {
		return nil, nil
	}

	type candidate struct {
		path string
		mod  time.Time
	}
	paths, _ := fs.Glob(root.FS(), "*/*/*/rollout-*.jsonl")
	var candidates []candidate
	for _, path := range paths {
		info, err := root.Stat(path)
		if err == nil && info.Mode().IsRegular() {
			candidates = append(candidates, candidate{path, info.ModTime()})
		}
	}
	slices.SortFunc(candidates, func(a, b candidate) int { return b.mod.Compare(a.mod) })

	var result, matched map[string]string
	// Busy projects must not evict other workspaces before their headers
	// are checked. Keep a bounded total read budget for matching sessions.
	budget := captureReadBudget
	for _, file := range candidates[:min(192, len(candidates))] {
		if budget <= 0 {
			break
		}
		messages := readCodexCaptureCandidate(root, file.path, cwd, &budget)
		if len(messages) == 0 {
			continue
		}
		times := make(map[string]string)
		positions := make(map[capturedTimeKey]int)
		for i, item := range messages {
			text := codexActivityText(item.Text)
			if item.Timestamp == "" || text == "" {
				continue
			}
			for key, count := range counts {
				if count != 1 || item.Role != key.role || (text != key.line && !strings.HasPrefix(text, key.line+" ")) {
					continue
				}
				name := key.role + ":" + key.line
				if _, exists := positions[key]; exists {
					positions[key] = -1
					delete(times, name)
				} else {
					positions[key] = i
					times[name] = item.Timestamp
				}
			}
		}
		newer, foundNewer := positions[evidence[0]]
		older, foundOlder := positions[evidence[1]]
		if !foundNewer || !foundOlder || older < 0 || newer <= older {
			continue
		}
		if result != nil {
			return nil, nil
		}
		result = times
		matched = make(map[string]string)
		for key, pos := range positions {
			if pos < 0 {
				continue
			}
			offset := codexCaptureLineOffset(capture, key)
			if offset < 0 {
				continue
			}
			// Compare complete visible lines. The first line alone can match
			// a longer, partially hidden response or a different conversation.
			text := codexActivityText(messages[pos].Text)
			_, tail, _ := strings.Cut(capture[offset:], "\n")
			var visible strings.Builder
			visible.WriteString(key.line)
			for line := range strings.SplitSeq(tail, "\n") {
				if visible.Len() >= len(text) {
					break
				}
				if strings.TrimSpace(line) == "" {
					continue
				}
				if !strings.HasPrefix(line, "  ") {
					break
				}
				visible.WriteByte(' ')
				visible.WriteString(codexActivityText(line))
			}
			if visible.String() == text {
				matched[key.role+":"+key.line] = visible.String()
			}
		}
	}
	return result, matched
}

func readCodexCaptureCandidate(root *os.Root, path, cwd string, budget *int64) []ActivityMessage {
	file, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	header := bufio.NewReaderSize(file, 32<<10)
	line, err := header.ReadSlice('\n')
	if err != nil {
		return nil
	}
	var meta struct {
		Type    string `json:"type"`
		Payload struct {
			Cwd string `json:"cwd"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &meta) != nil || meta.Type != "session_meta" || filepath.Clean(meta.Payload.Cwd) != filepath.Clean(cwd) {
		return nil
	}
	readLimit := min(*budget, int64(1<<20))
	if *budget == captureReadBudget {
		readLimit = activityRead
	}
	*budget -= min(info.Size(), readLimit)
	start := max(0, info.Size()-readLimit)
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(file, readLimit))
	if err != nil {
		return nil
	}
	if start > 0 {
		index := bytes.IndexByte(data, '\n')
		if index < 0 {
			return nil
		}
		start += int64(index + 1)
		data = data[index+1:]
	}
	return parseActivityLines("codex", data, start)
}
