package herdr

import (
	"fmt"
	"strings"
	"testing"
)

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

func TestHistoryContinuity(t *testing.T) {
	const u = "Please review the sample report before lunch."
	const a = "The sample report has now been reviewed."
	const b = "All sample totals have been checked."
	m := []ActivityMessage{{Role: "user", Text: u}, {Role: "agent", Text: a}, {Role: "agent", Text: b}}
	for _, tc := range []struct {
		name, frame string
		want        bool
	}{
		{"exact", "› " + u + "\n• " + a + "\n• " + b, true},
		{"other user", "› Changed prompt\n• " + a, false},
		{"one shared answer", "• " + b, false},
		{"one repeated prompt", "› " + u, false},
		{"reply with changed suffix", "› " + u + "\n• " + a + " Actually, the results changed.", false},
		{"reversed replies", "› " + u + "\n• " + b + "\n• " + a, false},
		{"contradictory latest reply", "› " + u + "\n• " + a + "\n• This is from an unrelated discussion.", false},
		{"abbreviated with complete replies", "› " + u[:30] + "…\n• " + a + "\n• " + b, true},
		{"two ordered answers", "• " + a + "\n• " + b, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if n, ok := historyBoundary(m, tc.frame); ok != tc.want {
				t.Errorf("accepted=%v earlier=%d", ok, n)
			}
		})
	}
	t.Run("full window", func(t *testing.T) {
		rows := []ActivityMessage{{ID: "long", Role: "user", Text: strings.Repeat("x", 120<<10)}}
		for i := 0; i < 5; i++ {
			rows = append(rows, ActivityMessage{ID: fmt.Sprint(i), Role: "agent", Text: strings.Repeat("y", 30<<10)})
		}
		got := limitActivity(rows)
		if len(got) != len(rows) || got[0].Role != "user" {
			t.Fatal("latest turn lost its prompt")
		}
	})
}

func TestHistoryRestoresUnmarkedReply(t *testing.T) {
	prompt := strings.Repeat("Review every section of this sample. ", 100)
	first := "The first section is now complete and includes all of the sample totals for this week."
	last := "The last section includes a summary of the remaining entries and next steps for review."
	reply := "Original heading\n\n" + first + "\n\n" + last
	messages := []ActivityMessage{{Role: "user", Text: prompt}, {Role: "agent", Text: reply}}
	prefix := "› " + prompt[:120] + "…\n"
	screen := prefix + "  " + first + "\n\n  " + last
	if n, ok := historyBoundary(messages, screen); !ok || n != len(messages) {
		t.Fatal("lost original heading above live screen")
	}
	for _, frame := range []string{prefix + "  " + first, prefix + "  " + last + "\n  " + first, prefix + "  " + first + "\n  " + first, "› Different prompt\n  " + first + "\n  " + last} {
		if _, ok := historyBoundary(messages, frame); ok {
			t.Fatal("incomplete or conflicting evidence")
		}
	}
}

func TestHistoryIgnoresToolVolumeAndRefreshesAfterRewrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	const name = "sessions/2026/01/02/rollout-demo-approved.jsonl"
	const prompt = "Describe the complete sample and check every total."
	const reply = "The final report includes all reviewed rows."
	data := `{"type":"event_msg","payload":{"type":"user_message","message":"` + prompt + `"}}` + "\n" +
		`{"type":"response_item","payload":{"type":"function_call_output","output":"` + strings.Repeat("x", activityRead) + `"}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"agent_message","message":"` + reply + `"}}` + "\n"
	writeActivityFixture(t, home, name, data)
	var reader HistoryReader
	status := AgentStatus{PaneID: "one", TerminalID: "terminal", CodexActivity: true, Output: "› " + prompt + "\n• " + reply}
	links := map[string]string{ActivitySessionID(status): "approved"}
	for i := 0; i < 2; i++ {
		got := reader.RecoverHistory(status, links)
		if got == nil || len(*got.Messages) != 2 || (*got.Messages)[0].Text != prompt || (*got.Messages)[1].Text != reply {
			t.Fatal("tool volume displaced conversation")
		}
	}
	writeActivityFixture(t, home, name, "")
	if reader.RecoverHistory(status, links) != nil {
		t.Fatal("stale transcript after rewrite")
	}
}

func TestHistoryIgnoresWorkerLifecycleAroundAnswer(t *testing.T) {
	prompt := strings.Repeat("Review every section of this sample. ", 100)
	reply := "The final report includes all reviewed rows."
	messages := []ActivityMessage{{Role: "user", Text: prompt}, {Role: "agent", Text: reply}}
	screen := "› " + prompt[:120] + "…\n• Started `/root/worker`\n• " + reply + "\n• Interacted with `/root/worker`\n• Completed `/root/worker`\n• Working (12s)"
	if n, ok := historyBoundary(messages, screen); !ok || n != 1 {
		t.Fatal("worker lifecycle displaced the verified answer")
	}
}

func TestHistoryCompleteResponses(t *testing.T) {
	const u = "Inspect the final sample report before lunch."
	const a = "All sample totals have been checked."
	const b = "All sample totals are still provisional."
	first := strings.Repeat("Sample results are preliminary. ", 3)
	second := strings.Repeat("Confirm the reporting period. ", 3)
	check := func(name, prompt, answer, screen string, want bool) {
		t.Run(name, func(t *testing.T) {
			m := []ActivityMessage{{Role: "user", Text: prompt}, {Role: "agent", Text: answer}}
			if _, ok := historyBoundary(m, screen); ok != want {
				t.Errorf("recovered=%t expected=%t", ok, want)
			}
		})
	}
	check("positive", u, a, "› "+u+"\n• "+a, true)
	check("inline contradiction", u, a, "› "+u+"\n• "+a+" Correction: "+b, false)
	check("wrapped contradiction", u, a, "› "+u+"\n• "+a+"\n  Correction: "+b, false)
	check("different conclusion", u, first+"\n"+second+"\nApproved.", "› "+u+"\n• "+first+"\n  "+second+"\n  Rejected.", false)
	check("two short words", "ok", "Done.", "› ok\n• Done.", false)
	check("short user", "ok", a, "› ok\n• "+a, true)
	check("short reply", u, "Done.", "› "+u+"\n• Done.", true)
	check("marker lost with full prompt", u, first+"\n"+second, "› "+u+"\n  "+first+"\n  "+second, true)
	t.Run("short new turn despite older complete exchange", func(t *testing.T) {
		m := []ActivityMessage{{Role: "user", Text: u}, {Role: "agent", Text: a}, {Role: "user", Text: "ok"}, {Role: "agent", Text: "Done."}}
		if _, ok := historyBoundary(m, "› "+u+"\n• "+a+"\n› ok\n• Done."); !ok {
			t.Error("verified prior exchange discarded")
		}
	})
	t.Run("JSON field order", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("CODEX_HOME", home)
		for i, size := range []int{1024, 65 << 10, 120 << 10} {
			text := strings.Repeat("a", size)
			for j, format := range []string{
				`{"type":"event_msg","payload":{"type":"agent_message","message":"%s"}}`,
				`{"type":"event_msg","payload":{"message":"%s","type":"agent_message"}}`,
			} {
				id := fmt.Sprintf("case%d%d", i, j)
				record := fmt.Sprintf(format, text) + "\n"
				writeActivityFixture(t, home, "sessions/2026/01/02/rollout-demo-"+id+".jsonl", record)
				native := parseActivityLines("codex", []byte(record), 0)
				var reader HistoryReader
				got := reader.read(id)
				if len(native) != 1 || len(got) != 1 || got[0].Text != text {
					t.Errorf("size=%d order=%d native=%d recovered=%d", size, j, len(native), len(got))
				}
			}
		}
	})
}

func TestHistoryMatchesFormattedTailWithoutLosingConclusion(t *testing.T) {
	prompt := strings.Repeat("Review the example release and report remaining work. ", 100)
	first := "The first group of examples contains the completed checks for the current release."
	last := "The remaining samples require a second review before the release can be approved."
	original := "# Original heading\n" + strings.Repeat("Earlier content. ", 300) + "\n- " + first + "\n```text\n- literal code\n```\n- [Notes](docs/sample.md)\n" + last
	tail := "• " + first + "\n- literal code\n• Notes\n" + last
	screen := "› " + prompt[:155] + "…\n  " + strings.ReplaceAll(tail, "\n", "\n  ")
	messages := []ActivityMessage{{Role: "user", Text: prompt}, {Role: "agent", Text: original}}
	if n, ok := historyBoundary(messages, screen); !ok || n != 2 {
		t.Fatal("formatted suffix did not recover the complete reply")
	}
	for _, bad := range []string{screen + "\n  Correction: approved.", strings.Replace(screen, "• Notes", "• Other", 1), strings.Replace(screen, "- literal", "• literal", 1), strings.Replace(screen, last, "Approved.", 1)} {
		if _, ok := historyBoundary(messages, bad); ok {
			t.Fatal("changed content accepted")
		}
	}
	if !historyReply(original, terminalMarkdown(original)) {
		t.Fatal("complete Markdown rendering rejected")
	}
	if historyReply("[OK](docs/very-long-hidden-file-name.md)", "OK") {
		t.Fatal("hidden path supplied evidence for a short response")
	}

}

func TestTimedProgressDoesNotReplaceLastReply(t *testing.T) {
	const prompt = "Check the example for missing rows."
	const reply = "The example contains every expected row."
	const frame = "› " + prompt + "\n\n• " + reply + "\n    ▸ Activity\n\n"
	const progress = "• Checking another example (6m 31s • esc to interrupt)"
	ms := []ActivityMessage{{Role: "user", Text: prompt}, {Role: "agent", Text: reply}}
	if _, ok := historyBoundary(ms, frame+progress+"\n  └ Tip: Open the example."); !ok {
		t.Fatal("timed progress hid history")
	}
	if _, ok := historyBoundary(ms, frame+progress+" · 1 background terminal running · /ps to view · /stop to close\n  └ Tip: Open the example."); !ok {
		t.Fatal("background status hid history")
	}
	for _, tail := range []string{progress, progress + " · New conclusion\n  └ Tip: Other", "• An unrelated answer\n  └ Tip: Open the example."} {
		if _, ok := historyBoundary(ms, frame+tail); ok {
			t.Fatal("unconfirmed reply accepted")
		}
	}
}

func TestPinnedAsyncQuestionNeedsIndependentReplies(t *testing.T) {
	q := strings.Repeat("Review the example table before selecting a column. ", 4)
	wrapped := fmt.Sprintf(`<send_user_message_question_reply>[{"question":%q,"answer":"first","questionItemId":"[\"request_user_input_async\",\"item\",0]"}]</send_user_message_question_reply>`, q)
	const a = "The first column contains a complete set of values."
	const b = "All entries match the sample ledger."
	ms := []ActivityMessage{{Role: "user", Text: wrapped}, {Role: "agent", Text: a}, {Role: "agent", Text: b}}
	pinned := "› > " + q[:121] + "…"
	tail := "\n• " + a + "\n• " + b
	if n, ok := historyBoundary(ms, pinned+tail); !ok || n != 1 {
		t.Fatal("verified quote lost the linked history")
	}
	for _, frame := range []string{pinned + "\n• " + b, pinned + "\n• " + b + "\n• " + a, "› > " + q[:25] + "…" + tail, "› > Changed " + q[:121] + "…" + tail, pinned + tail + "\n• Another response"} {
		if _, ok := historyBoundary(ms, frame); ok {
			t.Fatal("accepted a conflicting or ambiguous quote")
		}
	}
	ms[0].Text = q
	if _, ok := historyBoundary(ms, pinned+tail); ok {
		t.Fatal("plain text was interpreted as a structured response")
	}
}

func TestHistoryRestartWithVisibleWebLinks(t *testing.T) {
	const prompt = "Check it"
	const answer = "Both files are ready.\n- [Report](https://example.org/report) checked.\n- [Notes](http://example.org/notes) saved.\nReview is still pending."
	const screen = "› Check it\n• Both files are ready.\n  • Report (https://example.org/report) checked.\n  • Notes (http://example.org/notes) saved.\n  Review is still pending."
	messages := []ActivityMessage{{Role: "user", Text: prompt}, {Role: "agent", Text: answer}}
	if _, ok := historyBoundary(messages, screen); !ok {
		t.Fatal("visible links prevented recovery")
	}
	for _, frame := range []string{
		strings.Replace(screen, "/report", "/other", 1),
		strings.Replace(screen, "Notes", "Results", 1),
		strings.Replace(screen, " (https://example.org/report)", "", 1),
		strings.Replace(screen, "still pending", "complete", 1),
		strings.Replace(screen, prompt, "Other", 1),
	} {
		if _, ok := historyBoundary(messages, frame); ok {
			t.Fatal("changed exchange accepted")
		}
	}
	const literal = "[Report](https://example.org/report)"
	if historyReply("```text\n"+literal+"\n```", "Report (https://example.org/report)") {
		t.Fatal("rewrote a link inside code")
	}
}

func TestSplitViewMatchesPinnedQuestionAndFinalParagraph(t *testing.T) {
	const prompt = "Check the inventory against the sample report."
	const first = "The two inventory snapshots contain the same set of items and all original quantities."
	const second = "The totals match the report and the final balance has been checked against the sample."
	messages := []ActivityMessage{{Role: "user", Text: prompt}, {Role: "agent", Text: "Summary\n| Part | Quantity |\n| A | 2 |\n" + first + " " + second}}
	screen := "› " + prompt + "  │‹ report.txt × + ›\n  ────────────\n  " + first + "\n  " + second + "\n\n  1 background terminal running · /ps to view · /stop to close"
	for _, frame := range []string{screen, strings.Replace(screen, "\n\n  1", "\n  ↳ Follow-up queued\n\n  1", 1)} {
		if _, ok := historyBoundary(messages, frame); !ok {
			t.Fatal("split view hid confirmed conversation")
		}
	}
	for _, bad := range []string{strings.Replace(screen, prompt, "Different prompt", 1), strings.Replace(screen, "balance", "quantity", 1), screen + "\n  A different conclusion.", strings.Replace(screen, first, "", 1)} {
		if _, ok := historyBoundary(messages, bad); ok {
			t.Fatal("conflicting split view accepted")
		}
	}
}

func TestFinishedTurnWithListAndRenderedTable(t *testing.T) {
	const prompt = "Review the sample report and compare the latest shipment totals."
	const first = "The updated inventory report includes the following corrections for the west warehouse."
	const last = "Both warehouses now agree with the signed manifest and the shipment is ready for dispatch."
	const answer = first + "\n\n- Recounted all packages.\n- Replaced missing labels.\n\n| Warehouse | Packages |\n|---|---:|\n| West | 150 |\n| East | 47 |\n\n" + last
	const table = "Warehouse Packages\n  ━━━━━━━━━ ━━━━━━━━\n  West      150\n  East      47"
	const screen = first + "\n\n  • Recounted all packages.\n  • Replaced missing labels.\n\n  " + table + "\n\n  " + last
	ms := []ActivityMessage{{Role: "user", Text: prompt}, {Role: "agent", Text: answer}}
	collapsed := "▸ Activity\n• " + screen
	if !MatchesFinalReply(ms, collapsed) {
		t.Fatal("complete rendered answer hidden after turn completion")
	}
	if _, ok := historyBoundary(ms, collapsed); ok {
		t.Fatal("one reply was accepted without a loaded thread")
	}
	pinned := "› " + prompt + "\n  " + screen
	if _, ok := historyBoundary(ms, pinned); !ok {
		t.Fatal("pinned question and table lost the transcript")
	}
	for _, bad := range []string{strings.Replace(screen, "150", "151", 1), screen + "\n  Correction: do not dispatch.", strings.Replace(screen, "East", "South", 1)} {
		if MatchesFinalReply(ms, "• "+bad) {
			t.Fatal("accepted a conflicting final answer")
		}
		if _, ok := historyBoundary(ms, "› "+prompt+"\n  "+bad); ok {
			t.Fatal("accepted a conflicting visible suffix")
		}
	}
	if MatchesFinalReply(ms, "› Other request\n"+collapsed) || MatchesFinalReply(append(ms, ActivityMessage{Role: "user", Text: "Another request"}), collapsed) {
		t.Fatal("other turn inherited the transcript")
	}
}
