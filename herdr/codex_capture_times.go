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
			if codexScreenStatus.MatchString(text) || (i+1 < end && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "└ ")) {
				continue
			}
			anchors = append(anchors, capturedTimeKey{role: "agent", line: codexActivityText(text)})
		}
	}
	return anchors
}

type codexCaptureTimes struct {
	anchors []capturedTimeKey
	checked time.Time
	times   map[string]string
}

// AddCodexCaptureTimes supplies only timestamps for messages already exposed by a
// terminal capture. It does not expose a guessed session's transcript or images.
func (reader *ActivityReader) AddCodexCaptureTimes(snapshot *ActivitySnapshot, cwd, capture string) {
	if snapshot == nil || !filepath.IsAbs(cwd) {
		return
	}
	anchors := codexTimeAnchors(capture)
	if len(anchors) < 2 {
		return
	}

	reader.codexTimesMu.Lock()
	defer reader.codexTimesMu.Unlock()
	key := snapshot.Session + "\x00" + cwd
	cache := reader.codexTimes[key]
	if time.Since(cache.checked) < 5*time.Second && slices.Equal(cache.anchors, anchors) {
		snapshot.CapturedTimes = cache.times
		return
	}
	snapshot.CapturedTimes = findCodexCaptureTimes(cwd, anchors)
	if reader.codexTimes == nil || len(reader.codexTimes) >= 8 {
		reader.codexTimes = make(map[string]codexCaptureTimes)
	}
	reader.codexTimes[key] = codexCaptureTimes{anchors: anchors, times: snapshot.CapturedTimes, checked: time.Now()}
}

func findCodexCaptureTimes(cwd string, anchors []capturedTimeKey) map[string]string {
	base := filepath.Join(activityRoot("CODEX_HOME", ".codex"), "sessions")
	if !filepath.IsAbs(base) {
		return nil
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil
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
		return nil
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

	var result map[string]string
	for _, file := range candidates[:min(48, len(candidates))] {
		messages := readCodexCaptureCandidate(root, file.path, cwd)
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
			return nil
		}
		result = times
	}
	return result
}

func readCodexCaptureCandidate(root *os.Root, path, cwd string) []ActivityMessage {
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
	const readLimit = 1 << 20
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
