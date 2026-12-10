package herdr

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type codexCaptureHistory struct {
	text string
	at   time.Time
}

// RetainCodexCapture extends a short terminal capture with previously observed
// text only when unique consecutive messages prove the two windows overlap.
func (reader *ActivityReader) RetainCodexCapture(snapshot *ActivitySnapshot, capture string) string {
	if snapshot == nil || snapshot.Terminal == "" {
		return capture
	}
	anchors := codexTimeAnchors(capture)
	if len(anchors) == 0 {
		return capture
	}

	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.captures == nil {
		reader.captures = make(map[string]codexCaptureHistory)
	}
	session := snapshot.Session
	previous := reader.captures[session].text
	capture = extendCodexCapture(previous, capture, anchors)
	capture = boundCodexCapture(capture)
	if len(reader.captures) >= 8 && previous == "" {
		var oldest string
		for key, item := range reader.captures {
			if oldest == "" || item.at.Before(reader.captures[oldest].at) {
				oldest = key
			}
		}
		delete(reader.captures, oldest)
	}
	reader.captures[session] = codexCaptureHistory{text: capture, at: time.Now()}
	return capture
}

func extendCodexCapture(previous, current string, anchors []capturedTimeKey) string {
	if previous == "" || previous == current || len(anchors) < 2 {
		return current
	}
	first, second := anchors[0], anchors[1]
	if first == second || len(first.line) < 24 || len(second.line) < 24 || slices.Contains(anchors[1:], first) {
		return current
	}
	oldAnchors := codexTimeAnchors(previous)
	start := slices.Index(oldAnchors, first)
	if start < 1 || start+1 >= len(oldAnchors) || oldAnchors[start+1] != second ||
		slices.Contains(oldAnchors[start+1:], first) || slices.Contains(oldAnchors[:start], second) ||
		slices.Contains(oldAnchors[start+2:], second) {
		return current
	}
	oldOffset := codexCaptureLineOffset(previous, first)
	newOffset := codexCaptureLineOffset(current, first)
	if oldOffset < 0 || newOffset < 0 {
		return current
	}
	return previous[:oldOffset] + current[newOffset:]
}

func codexCaptureLineOffset(capture string, anchor capturedTimeKey) int {
	offset := 0
	for line := range strings.SplitSeq(capture, "\n") {
		if anchor.role == "user" {
			if text, ok := strings.CutPrefix(line, "› "); ok && codexActivityText(text) == anchor.line {
				return offset
			}
		} else if bullet := codexScreenBullet.FindStringSubmatch(line); bullet != nil && codexActivityText(bullet[1]) == anchor.line {
			return offset
		}
		offset += len(line) + 1
	}
	return -1
}

func boundCodexCapture(capture string) string {
	if len(capture) <= activityBytes {
		return capture
	}
	capture = capture[len(capture)-activityBytes:]
	if _, tail, ok := strings.Cut(capture, "\n"); ok {
		return strings.Clone(tail)
	}
	for len(capture) != 0 && !utf8.RuneStart(capture[0]) {
		capture = capture[1:]
	}
	return strings.Clone(capture)
}
