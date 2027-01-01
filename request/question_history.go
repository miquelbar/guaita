package request

import (
	"encoding/json"
	"strings"
)

type questionReply struct {
	QuestionItemID string
	Question       string
	Answer         string
}

func userText(item threadItem) string {
	var text strings.Builder
	for _, part := range item.Content {
		if part.Type == "text" {
			text.WriteString(part.Text)
		}
	}
	return text.String()
}

func questionReplies(text string) []questionReply {
	const start = "<send_user_message_question_reply>"
	const end = "</send_user_message_question_reply>"
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, start) || !strings.HasSuffix(text, end) {
		return nil
	}
	var replies []questionReply
	if json.Unmarshal([]byte(text[len(start):len(text)-len(end)]), &replies) != nil {
		return nil
	}
	return replies
}

// Match the structured item key within its turn. The echoed question text
// may be shortened or reformatted by the client and is not an identifier.
func answeredQuestions(items []threadItem) map[string]map[int]bool {
	questions := map[string]threadItem{}
	answered := map[string]map[int]bool{}
	for _, item := range items {
		if item.Type == "agentMessage" && item.Delivery == "async" && item.ID != "" && len(item.Questions) > 0 {
			if _, duplicate := questions[item.ID]; duplicate {
				// Neither occurrence can be distinguished by the reply key.
				questions[item.ID] = threadItem{}
				delete(answered, item.ID)
			} else {
				questions[item.ID] = item
			}
		}
		if item.Type != "userMessage" {
			continue
		}
		for _, reply := range questionReplies(userText(item)) {
			var key []json.RawMessage
			var kind, id string
			var index *int
			if json.Unmarshal([]byte(reply.QuestionItemID), &key) != nil || len(key) != 3 ||
				json.Unmarshal(key[0], &kind) != nil || kind != "request_user_input_async" ||
				json.Unmarshal(key[1], &id) != nil || json.Unmarshal(key[2], &index) != nil || index == nil {
				continue
			}
			q := questions[id]
			if *index < 0 || *index >= len(q.Questions) || strings.TrimSpace(reply.Answer) == "" {
				continue
			}
			if !consistentQuestion(q, *index, reply.Question) {
				continue
			}
			if answered[id] == nil {
				answered[id] = map[int]bool{}
			}
			answered[id][*index] = true
		}
	}
	return answered
}

// A title identifying a different field contradicts the supplied index.
func consistentQuestion(item threadItem, index int, title string) bool {
	if item.Questions[index].Title == title {
		return true
	}
	if strings.TrimSpace(title) == "" {
		return false
	}
	for _, q := range item.Questions {
		if q.Title == title {
			return false
		}
	}
	return true
}

func (t *LocalThread) projectQuestion(row *ChatRow, turn string, item threadItem, answered int, live bool) {
	for _, q := range item.Questions {
		if !strings.Contains(row.Text, q.Title) {
			row.Text = strings.TrimSpace(row.Text + "\n" + q.Title)
		}
	}
	row.QuestionState = "closed"
	row.QuestionCount = len(item.Questions)
	row.AnsweredCount = answered
	if answered == len(item.Questions) {
		row.QuestionState = "answered"
		return
	}
	if !live || t.store == nil {
		return
	}
	// Never reissue a partially answered form with the original full set of fields.
	if answered != 0 {
		row.QuestionState = "unconfirmed"
		return
	}
	t.openAsync(turn, item)
	row.RequestID = ID(Codex, t.Info.ID, turn, item.ID, "async")
	row.QuestionState = "pending"
}

// Some providers only deliver live requests. Keep a bounded, in-memory
// record of those questions for the lifetime of an explicitly linked chat.
type chatIdentity struct{ source, session string }
type questionLog struct{ rows []ChatRow }

func (s *Store) TrackQuestions(source, session string) func() {
	key := chatIdentity{source, session}
	log := &questionLog{}
	s.mu.Lock()
	if s.logs == nil {
		s.logs = make(map[chatIdentity]*questionLog)
	}
	s.logs[key] = log
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.logs[key] == log {
			delete(s.logs, key)
		}
	}
}

func questionRow(r Request, state string) ChatRow {
	var titles []string
	for _, q := range r.Questions {
		titles = append(titles, q.Text)
	}
	return ChatRow{ID: ID("question", r.Source, r.Session, r.ID), Role: "agent", Text: strings.Join(titles, "\n"), QuestionCount: len(titles), QuestionState: state, RequestID: r.ID}
}

func (s *Store) archiveLocked(r Request) {
	log := s.logs[chatIdentity{r.Source, r.Session}]
	if log == nil || r.inTranscript {
		return
	}
	row := questionRow(r, "closed")
	for _, prev := range log.rows {
		if prev.ID == row.ID {
			return
		}
	}
	log.rows = append(log.rows, row)
	if len(log.rows) > 64 {
		log.rows = log.rows[1:]
	}
}

func (s *Store) ChatQuestions(source, session string) (rows []ChatRow, forms []Request, changed <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if log := s.logs[chatIdentity{source, session}]; log != nil {
		rows = append(rows, log.rows...)
	}
	for _, r := range s.snapshotLocked().Requests {
		if r.Source != source || r.Session != session {
			continue
		}
		if r.State == "pending" || r.State == "submitting" {
			forms = append(forms, r)
		}
		if r.inTranscript {
			continue
		}
		state := "unconfirmed"
		if r.State == "pending" {
			state = "pending"
		}
		row := questionRow(r, state)
		found := false
		for i, old := range rows {
			if old.ID == row.ID {
				rows[i] = row
				found = true
				break
			}
		}
		if !found {
			rows = append(rows, row)
		}
	}
	return rows, forms, s.changed
}
