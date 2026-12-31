package herdr

import (
	"strings"
	"unicode/utf8"
)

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
