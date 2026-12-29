package herdr

import (
	"strings"
	"unicode/utf8"
)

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
