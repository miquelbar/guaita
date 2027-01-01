// Package questionreply decodes the structured reply envelope shared by
// local history and the live conversation provider.
package questionreply

import (
	"encoding/json"
	"strings"
)

type Reply struct {
	QuestionItemID string
	Question       string
	Answer         string
}

func Parse(text string) []Reply {
	const start = "<send_user_message_question_reply>"
	const end = "</send_user_message_question_reply>"
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, start) || !strings.HasSuffix(text, end) {
		return nil
	}
	var replies []Reply
	if json.Unmarshal([]byte(text[len(start):len(text)-len(end)]), &replies) != nil {
		return nil
	}
	return replies
}

// Field identifies a nonempty answer to an indexed asynchronous question.
func (r Reply) Field() (string, int, bool) {
	var key []json.RawMessage
	var kind, id string
	var index *int
	if json.Unmarshal([]byte(r.QuestionItemID), &key) != nil || len(key) != 3 ||
		json.Unmarshal(key[0], &kind) != nil || kind != "request_user_input_async" ||
		json.Unmarshal(key[1], &id) != nil || id == "" || json.Unmarshal(key[2], &index) != nil || index == nil || *index < 0 || strings.TrimSpace(r.Answer) == "" {
		return "", 0, false
	}
	return id, *index, true
}
