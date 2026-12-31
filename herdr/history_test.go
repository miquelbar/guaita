package herdr

import "testing"

func TestHistoryBoundaryRequiresOrderedTurns(t *testing.T) {
	const earlier = "Please check the existing build configuration."
	const reply = "The existing configuration passes every check."
	const later = "Please generate another report for tomorrow."
	const final = "The new report is ready to review."
	messages := []ActivityMessage{
		{Role: "user", Text: earlier}, {Role: "agent", Text: reply},
		{Role: "user", Text: later}, {Role: "agent", Text: final},
	}
	if index, ok := historyBoundary(messages, "› "+earlier+"\n• "+final); !ok || index != 0 {
		t.Fatal("hidden turn lost a corroborated prompt")
	}
	for _, frame := range []string{"› " + later + "\n• " + reply, "› " + earlier, "› " + reply, "› Different user request\n• " + final} {
		if _, ok := historyBoundary(messages, frame); ok {
			t.Fatal("accepted a conflicting frame")
		}
	}
}
