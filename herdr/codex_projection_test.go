package herdr

import (
	"slices"
	"strings"
	"testing"
)

func TestCaptureBoundaries(t *testing.T) {
	const footer = "\n\n› unsent draft\n  GPT-6.2-Sol · Main\n  ← for agents · ? for shortcuts"
	const tip = "\n  └ Tip: Press ⌃o to copy the latest agent response as Markdown."
	const report = "The next step.\n\n Area            Pending\n━━━━━━━━━━━━━━━━━━━━\n Scheduling      Add offers.\n                 Close offers.\n────────────────────\n Payments        Verify totals.\n\nExample project · Release roadmap"
	for _, tc := range []struct {
		raw     string
		logical bool
		want    []captureRow
	}{
		{"• Totals match.  │\n  │\n  More details.  │", false, []captureRow{{"agent", "Totals match.\n\nMore details."}}},
		{"• List files\n  └ example.txt", false, nil},
		{"• Completed." + tip, false, []captureRow{{"agent", "Completed."}}},
		{"• Context compacted · 1m\n\n• Messages to be submitted after next tool call\n  ↳ A queued answer", false, nil},
		{"› Please compare the available versions of\n  staging and production.\n\n• I will check.", false, []captureRow{{"user", "Please compare the available versions of\nstaging and production."}, {"agent", "I will check."}}},
		{"› First paragraph.\n\n  Second paragraph.\n\n• Understood.", true, []captureRow{{"user", "First paragraph.\n\nSecond paragraph."}, {"agent", "Understood."}}},
		{"› 1. First example.\n  2. Second example.\n\n• 1. First reply.", true, []captureRow{{"user", "1. First example.\n2. Second example."}, {"agent", "1. First reply."}}},
		{"• " + strings.ReplaceAll(report, "\n", "\n  ") + "\n  Worked for 1m 22s", false, []captureRow{{"agent", report}}},
	} {
		if got := captureRows(tc.raw+footer, tc.logical); !slices.Equal(got, tc.want) {
			t.Errorf("%q: %#v", tc.raw, got)
		}
	}
	for _, suffix := range []string{"\n  + 16 lines (⌃t to expand)", "\n  example-ui and example-modules.", "\n\n  337: &models.ExampleRule{},\n  + 225 lines (⌃t to expand)", "\n  + Show details"} {
		if got := captureRows("› continue"+suffix+footer, false); !slices.Equal(got, []captureRow{{"user", "continue"}}) {
			t.Errorf("tool: %v", got)
		}
	}
	const exchange = "› Review the sample\n\n• I will check it."
	for _, menu := range []string{
		"Would you like to run the following command?\n$ check\n› 1. Yes, proceed (y)\n  2. No (esc)\nPress enter to confirm or esc to cancel",
		"• Queued follow-up inputs\nWhich environment?\n  1. Staging\n› 2. Production\nenter submit   ⌃] skip   ⇧→ main prompt",
		"Update Model Permissions\n› 1. Ask for approval (current)\n  2. Review actions\n  enter select · esc back",
	} {
		for _, logical := range []bool{false, true} {
			for _, later := range []string{"", "\n\n› Continue\n\n• Done."} {
				if !slices.Equal(captureRows(exchange+"\n\n"+menu+later, logical), captureRows(exchange+later, logical)) {
					t.Errorf("menu leaked: %s", menu)
				}
			}
		}
	}
}

func TestSharedAnswerCannotHideChangedUser(t *testing.T) {
	messages := []ActivityMessage{{Role: "user", Text: "Old request"}, {Role: "agent", Text: "Ready."}}
	for _, screen := range []string{"› New request\n• Ready.", "• Ready.\n› New request"} {
		if agrees, observed := CodexActivityAgrees(messages, screen); agrees || !observed {
			t.Fatalf("stale conversation accepted: %s", screen)
		}
	}
	if agrees, _ := CodexActivityAgrees(messages, "› Old request\n• Ready.\n› draft\n  GPT-6 · demo"); !agrees {
		t.Fatal("composer invalidated the transcript")
	}
}
