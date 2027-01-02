package request

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

var (
	ErrUnavailable = errors.New("request is unavailable")
	ErrInvalid     = errors.New("invalid request response")
)

type Option struct {
	Value  string `json:"value"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
}

type Question struct {
	ID       string   `json:"id"`
	Header   string   `json:"header,omitempty"`
	Text     string   `json:"text"`
	Options  []Option `json:"options,omitempty"`
	Multiple bool     `json:"multiple,omitempty"`
	Custom   bool     `json:"custom,omitempty"`
}

type Request struct {
	inTranscript bool
	turn         string
	Permission   bool       `json:"permission,omitempty"`
	ID           string     `json:"id"`
	Source       string     `json:"source"`
	Session      string     `json:"session"`
	Questions    []Question `json:"questions"`
	State        string     `json:"state"`
}

type Answers map[string][]string
type Respond func(context.Context, Answers) error

type entry struct {
	owner   uint64
	request Request
	respond Respond
}

type Snapshot struct {
	Version  uint64          `json:"version"`
	Sources  map[string]bool `json:"sources"`
	Requests []Request       `json:"requests"`
}

// Store projects native request events into a shared inbox and claims replies atomically.
type Store struct {
	delivery  deliveryLog
	resolved  []string
	logs      map[chatIdentity]*questionLog
	mu        sync.Mutex
	entries   map[string]*entry
	uncertain map[string]map[string]bool
	sources   map[string]bool
	version   uint64
	changed   chan struct{}
	onChange  func(Snapshot)
}

func NewStore(sources []string, onChange func(Snapshot)) *Store {
	s := &Store{
		entries: make(map[string]*entry), sources: make(map[string]bool),
		uncertain: make(map[string]map[string]bool),
		version:   uint64(time.Now().UnixMilli()), changed: make(chan struct{}), onChange: onChange,
	}
	for _, source := range sources {
		s.sources[source] = false
	}
	return s
}

// HasSession reports whether the inbox already owns a live request for a known session.
func (s *Store) HasSession(source, session string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.entries {
		if item.request.Source == source && item.request.Session == session && item.request.State != "unconfirmed" {
			return true
		}
	}
	return false
}

func ID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// SetOnline clears the old projection on a healthy connection. The source then replays its live requests.
func (s *Store) SetOnline(source string, online bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sources[source] = online
	if online {
		// A lost connection after a write is not evidence that the reply
		// failed. Retain claims across the source's inventory replay.
		claims := s.uncertain[source]
		if claims == nil {
			claims = make(map[string]bool)
		}
		for id, item := range s.entries {
			if item.request.Source == source {
				if item.request.State != "pending" {
					claims[id] = true
				}
				delete(s.entries, id)
			}
		}
		s.uncertain[source] = claims
	}
	s.signalLocked()
}

func (s *Store) Open(r Request, respond Respond) {
	s.openOwned(0, r, respond)
}

// A replacement connection takes over the responder, not the old
// connection's cleanup or a second opportunity to submit a claimed form.
func (s *Store) openOwned(owner uint64, r Request, respond Respond) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Source == Codex && r.turn != "" && slices.Contains(s.resolved, r.ID) {
		return
	}
	r.State = "pending"
	if old := s.entries[r.ID]; old != nil {
		if old.owner == 0 || owner <= old.owner || old.request.Session != r.Session || old.request.Source != r.Source {
			return
		}
		if old.request.State != "pending" {
			r.State = "unconfirmed"
		}
	}
	if s.uncertain[r.Source][r.ID] {
		r.State = "unconfirmed"
		delete(s.uncertain[r.Source], r.ID)
	}
	s.entries[r.ID] = &entry{owner: owner, request: r, respond: respond}
	s.signalLocked()
}

func (s *Store) Resolve(id string) {
	s.resolveOwned(0, id)
}

// Disconnecting an idle link is not evidence that a pending form was answered.
func (s *Store) dropOwned(owner uint64, id string) {
	s.removeOwned(owner, id, false)
}

func (s *Store) resolveOwned(owner uint64, id string) {
	s.removeOwned(owner, id, true)
}

func (s *Store) removeOwned(owner uint64, id string, resolved bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if current := s.entries[id]; current != nil && current.owner == owner {
		if current.request.Source == Codex && current.request.turn != "" && (resolved || current.request.State != "pending") {
			s.resolved = append(s.resolved, id)
			if len(s.resolved) > 1024 {
				s.resolved = s.resolved[1:]
			}
		}
		s.archiveLocked(current.request)
		delete(s.entries, id)
		s.signalLocked()
	}
}

func (s *Store) Submit(ctx context.Context, id string, answers Answers) error {
	s.mu.Lock()
	item := s.entries[id]
	if item == nil || !s.sources[item.request.Source] || item.request.State != "pending" {
		s.mu.Unlock()
		return ErrUnavailable
	}
	if !validAnswers(item.request.Questions, answers) {
		s.mu.Unlock()
		return ErrInvalid
	}
	item.request.State = "submitting"
	s.signalLocked()
	s.mu.Unlock()

	// Losing a resolution event must not keep the entire conversation blocked.
	// A timeout never authorizes another answer, even after a late replay.
	unconfirmed := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.entries[id] == item && item.request.State == "submitting" {
			item.request.State = "unconfirmed"
			s.signalLocked()
		}
	}
	if err := item.respond(ctx, answers); err != nil {
		unconfirmed()
		return err
	}
	if item.request.Source == Codex {
		time.AfterFunc(15*time.Second, unconfirmed)
	}
	return nil
}

// HTML maxlength counts UTF-16 code units, including surrogate pairs.
func fitsAnswerField(value string) bool {
	remaining := 8000
	for _, r := range value {
		remaining -= utf16.RuneLen(r)
		if remaining < 0 {
			return false
		}
	}
	return true
}

func validAnswers(questions []Question, answers Answers) bool {
	if len(questions) == 0 || len(questions) != len(answers) {
		return false
	}
	for _, q := range questions {
		values := answers[q.ID]
		if len(values) == 0 || (!q.Multiple && len(values) != 1) {
			return false
		}
		seen := make(map[string]bool, len(values))
		for _, value := range values {
			if strings.TrimSpace(value) == "" || seen[value] || !fitsAnswerField(value) {
				return false
			}
			seen[value] = true
			if q.Custom {
				continue
			}
			found := false
			for _, option := range q.Options {
				found = found || option.Value == value
			}
			if !found {
				return false
			}
		}
	}
	return true
}

func (s *Store) Watch() (Snapshot, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked(), s.changed
}

func (s *Store) signalLocked() {
	s.version++
	close(s.changed)
	s.changed = make(chan struct{})
	if s.onChange != nil {
		s.onChange(s.snapshotLocked())
	}
}

func (s *Store) snapshotLocked() Snapshot {
	snapshot := Snapshot{Version: s.version, Sources: make(map[string]bool, len(s.sources)), Requests: make([]Request, 0, len(s.entries))}
	for source, online := range s.sources {
		snapshot.Sources[source] = online
	}
	for _, item := range s.entries {
		r := item.request
		if !snapshot.Sources[r.Source] && r.State != "unconfirmed" {
			r.State = "disconnected"
		}
		snapshot.Requests = append(snapshot.Requests, r)
	}
	sort.Slice(snapshot.Requests, func(i, j int) bool {
		a, b := snapshot.Requests[i], snapshot.Requests[j]
		if (a.State == "pending") != (b.State == "pending") {
			return a.State == "pending"
		}
		if a.Permission != b.Permission {
			return a.Permission
		}
		return a.ID < b.ID
	})
	return snapshot
}
