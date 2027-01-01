package managed

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"guaita/request"
)

func database(t *testing.T, profile string) *Manager {
	t.Helper()
	m, err := Open(profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m
}
func create(t *testing.T, m *Manager, structured bool) owner {
	t.Helper()
	o, err := m.start("fixture", 1, true, structured)
	if err != nil {
		t.Fatal(err)
	}
	return o
}
func link(t *testing.T, m *Manager, id string) request.Conversation {
	t.Helper()
	c, err := m.Link(context.Background(), id, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func TestIndependentSessionsAndRecovery(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "example #1")
	m := database(t, profile)
	a, b := create(t, m, true), create(t, m, true)
	for _, o := range []owner{a, b} {
		if err := o.append("same", "user", o.id); err != nil {
			t.Fatal(err)
		}
		if err := o.append("same", "user", o.id); err != nil {
			t.Fatal(err)
		}
		if o.append("same", "agent", "contradiction") == nil {
			t.Fatal("overwritten event")
		}
	}
	if (owner{m, a.id, b.generation}).append("other", "user", "wrong") == nil {
		t.Fatal("wrong owner")
	}
	text := strings.Repeat("Long text. ", 45000)
	for i := range 120 {
		if err := a.append(fmt.Sprint(i), "agent", fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.append("last", "agent", text); err != nil {
		t.Fatal(err)
	}
	if err := a.finish(); err != nil {
		t.Fatal(err)
	}
	m.Close()
	reopened := database(t, profile)
	ctx := context.Background()
	ids, err := reopened.Shared(ctx)
	if err != nil || len(ids) != 1 || ids[0] != b.id {
		t.Fatal("wrong automatic link", err)
	}
	c := link(t, reopened, a.id)
	p, err := c.Page(ctx, "")
	if err != nil || len(p.Rows) != 100 || p.Rows[99].Text != text || p.Cursor == "" {
		t.Fatal("incomplete page", err)
	}
	old, err := c.Page(ctx, p.Cursor)
	if err != nil || len(old.Rows) != 22 || old.Rows[0].Text != a.id || old.Rows[0].Role != "user" {
		t.Fatal("bad cursor", err)
	}
	if _, err = c.Send(ctx, p.Revision, "blocked", "text", ""); err == nil {
		t.Fatal("dead owner accepted a write")
	}
	if err = reopened.Unshare(ctx, b.id); err != nil {
		t.Fatal(err)
	}
	ids, err = reopened.Shared(ctx)
	if err != nil || len(ids) != 0 {
		t.Fatal("revocation lost")
	}
}

func waitQueued(t *testing.T, o owner) {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		var count int
		if err := o.db.QueryRow("SELECT count(*) FROM deliveries WHERE session=? AND state='queued'", o.id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count == 1 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("missing reservation")
}

func TestConcurrentReservationsAndReplay(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "example")
	o := create(t, database(t, profile), false)
	a, b := link(t, database(t, profile), o.id), link(t, database(t, profile), o.id)
	ctx := context.Background()
	p, err := a.Page(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for i, c := range []request.Conversation{a, b} {
		go func() { _, err := c.Send(ctx, p.Revision, fmt.Sprint(i), "hello", ""); results <- err }()
	}
	waitQueued(t, o)
	var w bytes.Buffer
	for range 2 {
		if err := o.dispatch(&w, false, false); err != nil {
			t.Fatal(err)
		}
	}
	successes := 0
	for range 2 {
		if err := <-results; err == nil {
			successes++
		} else if !errors.Is(err, request.ErrUnavailable) {
			t.Fatal(err)
		}
	}
	if successes != 1 || w.String() != "hello\r" {
		t.Fatal("duplicate delivery", successes)
	}
	p, err = b.Page(ctx, "")
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Role != "user" || p.Rows[0].Text != "hello" {
		t.Fatal("missing user event")
	}
	var nonce string
	if err = o.db.QueryRow("SELECT nonce FROM deliveries").Scan(&nonce); err != nil {
		t.Fatal(err)
	}
	if _, err = b.Send(ctx, p.Revision, nonce, "replay", ""); err == nil {
		t.Fatal("replayed nonce")
	}
	go func() { _, err := b.Send(ctx, p.Revision, "changed", "draft", ""); results <- err }()
	waitQueued(t, o)
	if err = o.append("new", "terminal", "new state"); err != nil {
		t.Fatal(err)
	}
	if err = o.dispatch(&w, false, false); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(<-results, request.ErrUnavailable) || w.String() != "hello\r" {
		t.Fatal("stale delivery")
	}
}

func TestPrivateStorageAndTerminalProjection(t *testing.T) {
	d := t.TempDir()
	if err := os.Symlink(d, filepath.Join(d, "unsafe.sessions")); err != nil {
		t.Fatal(err)
	}
	if m, err := Open(filepath.Join(d, "unsafe")); err == nil {
		m.Close()
		t.Fatal("symlink allowed")
	}
	var p projection
	var out strings.Builder
	for _, b := range []byte("a\x1b[31m✓\x1b[0m\x1b]0;title\a\r\n") {
		out.WriteString(p.text([]byte{b}))
	}
	if out.String() != "a✓\n" {
		t.Fatal("bad terminal stream")
	}
}

func TestImportAtomicAndRevocation(t *testing.T) {
	m := database(t, filepath.Join(t.TempDir(), "example"))
	o := create(t, m, false)
	row := `{"id":"a","role":"agent","text":"Earlier reply"}` + "\n"
	if o.importHistory(strings.NewReader(row+row)) == nil {
		t.Fatal("duplicate id accepted")
	}
	ctx := context.Background()
	c := link(t, m, o.id)
	p, err := c.Page(ctx, "")
	if err != nil || len(p.Rows) != 0 {
		t.Fatal("partial import")
	}
	if err = o.importHistory(strings.NewReader(row)); err != nil {
		t.Fatal(err)
	}
	p, err = c.Page(ctx, "")
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Text != "Earlier reply" {
		t.Fatal("import failed")
	}
	result := make(chan error, 1)
	go func() { _, err := c.Send(ctx, p.Revision, "before", "draft", ""); result <- err }()
	waitQueued(t, o)
	if err = m.Unshare(ctx, o.id); err != nil {
		t.Fatal(err)
	}
	var w bytes.Buffer
	if err = o.dispatch(&w, false, false); err != nil || w.Len() != 0 || !errors.Is(<-result, request.ErrUnavailable) {
		t.Fatal("write after revoke")
	}
	if _, err = c.Send(ctx, p.Revision, "after", "draft", ""); err == nil {
		t.Fatal("old grant survived revoke")
	}
}

type partialWriter struct{ writes int }

func (w *partialWriter) Write(b []byte) (int, error) {
	w.writes++
	return 1, errors.New("disconnected")
}
func TestPartialWriteIsNeverRetried(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "example")
	o := create(t, database(t, profile), false)
	ctx := context.Background()
	c := link(t, o.Manager, o.id)
	p, err := c.Page(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, err := c.Send(ctx, p.Revision, "first", "draft", ""); result <- err }()
	waitQueued(t, o)
	var w partialWriter
	if err = o.dispatch(&w, false, false); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(<-result, request.ErrUnknownDelivery) {
		t.Fatal("partial write acknowledged")
	}
	reopened := link(t, database(t, profile), o.id)
	if _, err = reopened.Send(ctx, p.Revision, "second", "draft", ""); err == nil {
		t.Fatal("same revision retried")
	}
	if err = o.dispatch(&w, false, false); err != nil || w.writes != 1 {
		t.Fatal("retried a partial write")
	}
}

func TestHookGenerationAndDuplicate(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "example")
	o := create(t, database(t, profile), true)
	t.Setenv("GUAITA_SESSION_PROFILE", profile)
	t.Setenv("GUAITA_SESSION_ID", o.id)
	t.Setenv("GUAITA_GENERATION", "other")
	event := func() error { return Event(strings.NewReader(`{"id":"one","role":"agent","text":"completed"}`)) }
	if event() == nil {
		t.Fatal("wrong generation")
	}
	t.Setenv("GUAITA_GENERATION", o.generation)
	if event() != nil || event() != nil {
		t.Fatal("duplicate event was not idempotent")
	}
	p, err := link(t, o.Manager, o.id).Page(context.Background(), "")
	if err != nil || len(p.Rows) != 1 {
		t.Fatal("duplicate hook row")
	}
	if o.finish() != nil || event() == nil {
		t.Fatal("ended session accepted event")
	}
}

func TestMultilineRequiresBracketedPaste(t *testing.T) {
	var p projection
	p.text([]byte("\x1b[?20"))
	p.text([]byte("04h"))
	if !p.paste {
		t.Fatal("split paste negotiation ignored")
	}
	o := create(t, database(t, filepath.Join(t.TempDir(), "example")), false)
	ctx := context.Background()
	c := link(t, o.Manager, o.id)
	page, _ := c.Page(ctx, "")
	for _, supported := range []bool{false, true} {
		result := make(chan error, 1)
		go func() {
			_, err := c.Send(ctx, page.Revision, fmt.Sprint(supported), "line one\nline two", "")
			result <- err
		}()
		waitQueued(t, o)
		var w bytes.Buffer
		if err := o.dispatch(&w, false, supported); err != nil {
			t.Fatal(err)
		}
		err := <-result
		if supported && (err != nil || w.String() != "\x1b[200~line one\nline two\x1b[201~\r") {
			t.Fatal("paste lost content")
		}
		if !supported && (w.Len() != 0 || err == nil) {
			t.Fatal("unframed multiline input")
		}
	}
	p.text([]byte("\x1b[?2004l"))
	if p.paste {
		t.Fatal("stale capability")
	}
}

func TestConcurrentFirstOpen(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "example")
	start := make(chan struct{})
	result := make(chan error, 12)
	for range cap(result) {
		go func() {
			<-start
			m, err := Open(profile)
			if err == nil {
				_, err = m.start("sample", 1, false, false)
				m.Close()
			}
			result <- err
		}()
	}
	close(start)
	for range cap(result) {
		if err := <-result; err != nil {
			t.Error(err)
		}
	}
}

func TestCombinedPasteModesAcrossReadBoundaries(t *testing.T) {
	for _, mode := range []string{"?2004", "?1;2004", "?2004;25"} {
		data := "Δ\x1b[" + mode + "h🪴\x1b]0;title\x07é"
		for i := 0; i <= len(data); i++ {
			var screen projection
			got := screen.text([]byte(data[:i])) + screen.text([]byte(data[i:]))
			if got != "Δ🪴é" || !screen.paste {
				t.Fatalf("mode %s split %d", mode, i)
			}
			screen.text([]byte("\x1b[" + mode + "l"))
			if screen.paste {
				t.Fatal("paste mode stayed active")
			}
		}
	}
	var screen projection
	screen.text([]byte("\x1b[?12004;25h"))
	if screen.paste {
		t.Fatal("partial mode match")
	}
}
