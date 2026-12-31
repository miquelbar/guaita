package request

import "context"

// ChatProvider is an explicit integration boundary. Session IDs are opaque and
// scoped to one configured provider instance, never inferred from visible text.
type ChatProvider interface {
	List(context.Context) ([]ThreadInfo, error)
	Link(context.Context, string, *Store) (Conversation, error)
}

// Transcript can be read independently of a terminal or a delivery channel.
type Transcript interface {
	Metadata() ThreadInfo
	Page(context.Context, string) (ChatPage, error)
}

type Conversation interface {
	Transcript
	Send(ctx context.Context, revision, nonce, text, model string) (receipt string, err error)
	Events() <-chan struct{}
	Done() <-chan struct{}
	Close()
}

type ThreadInfo struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Model    string   `json:"model"`
	Models   []string `json:"models,omitempty"`
	Features []string `json:"features,omitempty"`
}
type ChatRow struct {
	Timestamp     string `json:"timestamp,omitempty"`
	QuestionState string `json:"question_state,omitempty"`
	QuestionCount int    `json:"question_count,omitempty"`
	AnsweredCount int    `json:"answered_count,omitempty"`
	RequestID     string `json:"request_id,omitempty"`
	ID            string `json:"id"`
	Role          string `json:"role"`
	Text          string `json:"text"`
}
type ChatPage struct {
	Rows     []ChatRow `json:"rows"`
	Turn     string    `json:"turn"`
	Cursor   string    `json:"cursor"`
	Revision string    `json:"revision"`
}
