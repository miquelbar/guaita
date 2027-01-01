package request

import (
	"encoding/json"
	"testing"

	"guaita/internal/questionreply"
)

func TestQuestionHistoryMatchesOnlyExactReplyKeys(t *testing.T) {
	var original threadItem
	if err := json.Unmarshal([]byte(`{"type":"agentMessage","delivery":"async","id":"a","questions":[{"title":"Same?"},{"title":"Another?"}]}`), &original); err != nil {
		t.Fatal(err)
	}
	other := original
	other.ID = "b"
	reply := func(kind, itemID, title string, index any) threadItem {
		key, _ := json.Marshal([]any{kind, itemID, index})
		raw, _ := json.Marshal([]questionreply.Reply{{QuestionItemID: string(key), Question: title, Answer: "yes"}})
		row := threadItem{Type: "userMessage"}
		row.Content = append(row.Content, struct{ Type, Text string }{"text", "<send_user_message_question_reply>\n" + string(raw) + "\n</send_user_message_question_reply>"})
		return row
	}
	const kind = "request_user_input_async"
	first := reply(kind, "a", "Same?", 0)
	items := []threadItem{reply(kind, "b", "Same?", 0), original, other, first, first, reply(kind, "b", "Same?", 1), reply(kind, "b", "Same?", nil), reply("other", "b", "Same?", 0)}
	got := answeredQuestions(items)
	if len(got["a"]) != 1 || len(got["b"]) != 0 {
		t.Fatal(got)
	}
	items = append(items, reply(kind, "a", "Another?", 1))
	if got = answeredQuestions(items); len(got["a"]) != 2 {
		t.Fatal(got)
	}
	// Clients can reformat the displayed prompt while retaining its stable key.
	changed := reply(kind, "a", "Reformatted prompt", 0)
	plain := threadItem{Type: "userMessage"}
	plain.Content = append(plain.Content, struct{ Type, Text string }{"text", "yes"})
	for _, tc := range []struct {
		name  string
		items []threadItem
		want  int
	}{
		{"rendered title differs", []threadItem{original, changed, changed}, 1},
		{"reply before question", []threadItem{changed, original}, 0},
		{"plain text", []threadItem{original, plain}, 0},
		{"other item", []threadItem{other, changed}, 0},
		{"duplicate item identity", []threadItem{original, first, original, first}, 0},
		{"out of range", []threadItem{original, reply(kind, "a", "Same?", 2)}, 0},
	} {
		if got := answeredQuestions(tc.items); len(got["a"]) != tc.want || len(got["b"]) != 0 {
			t.Errorf("%s: unexpected matches %v", tc.name, got)
		}
	}
	store := NewStore([]string{Codex}, nil)
	store.SetOnline(Codex, true)
	thread := &LocalThread{Info: ThreadInfo{ID: "demo"}, store: store, active: map[string]bool{}, issued: map[string]bool{}}
	for _, tc := range []struct {
		n     int
		live  bool
		state string
	}{{0, false, "closed"}, {1, false, "closed"}, {1, true, "pending"}, {2, true, "answered"}, {2, false, "answered"}, {0, true, "pending"}} {
		row := ChatRow{}
		answered := map[int]bool{}
		for i := 0; i < tc.n; i++ {
			answered[i] = true
		}
		thread.projectQuestion(&row, "turn", original, answered, tc.live)

		if row.QuestionState != tc.state || row.Text != "Same?\nAnother?" || (row.RequestID != "") != (tc.state == "pending") || store.HasSession(Codex, "demo") != (tc.state == "pending") {
			t.Fatal(tc, row)
		}
		store.Resolve(row.RequestID)
	}
}
func TestLiveOnlyQuestionsStayWithinLink(t *testing.T) {
	store := NewStore([]string{"agent"}, nil)
	store.SetOnline("agent", true)
	stop := store.TrackQuestions("agent", "first")
	store.Open(Request{ID: "a", Source: "agent", Session: "first", Questions: []Question{{ID: "q", Text: "Ready?", Custom: true}}}, nil)
	rows, pending, _ := store.ChatQuestions("agent", "first")
	if len(rows) != 1 || len(pending) != 1 || pending[0].ID != "a" || rows[0].QuestionState != "pending" {
		t.Fatal(rows, pending)
	}
	store.Resolve("a")
	rows, pending, _ = store.ChatQuestions("agent", "first")
	if len(rows) != 1 || len(pending) != 0 || rows[0].QuestionState != "closed" {
		t.Fatal(rows, pending)
	}
	if other, _, _ := store.ChatQuestions("agent", "second"); len(other) != 0 {
		t.Fatal("cross-session leak")
	}
	stop()
	if rows, _, _ := store.ChatQuestions("agent", "first"); len(rows) != 0 {
		t.Fatal("unlink retained private history")
	}
}
