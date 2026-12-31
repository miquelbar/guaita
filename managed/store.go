// Package managed owns local terminal sessions independently of the web server.
package managed

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"guaita/request"
	_ "modernc.org/sqlite"
)

const Source = "Managed"
const lease = 6 * time.Second
const schema = `
CREATE TABLE IF NOT EXISTS sessions (
 id TEXT PRIMARY KEY, generation TEXT NOT NULL UNIQUE, name TEXT NOT NULL,
 pid INTEGER NOT NULL, expires INTEGER NOT NULL, shared INTEGER NOT NULL, structured INTEGER NOT NULL, epoch INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS bindings (
 session TEXT PRIMARY KEY, pane TEXT NOT NULL, terminal TEXT NOT NULL, agent TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS events (
 seq INTEGER PRIMARY KEY, session TEXT NOT NULL, event TEXT NOT NULL, role TEXT NOT NULL,
 body TEXT NOT NULL, stamp TEXT NOT NULL, UNIQUE(session,event));
CREATE INDEX IF NOT EXISTS stream ON events(session,seq);
CREATE TABLE IF NOT EXISTS deliveries (
 session TEXT NOT NULL, generation TEXT NOT NULL, nonce TEXT NOT NULL, revision TEXT,
 body TEXT NOT NULL, deadline INTEGER NOT NULL, state TEXT NOT NULL,
 PRIMARY KEY(session,nonce), UNIQUE(session,revision));
CREATE INDEX IF NOT EXISTS queued ON deliveries(session,state);`

type Manager struct{ db *sql.DB }

func Open(profile string) (*Manager, error) {
	if profile == "" {
		return nil, request.ErrInvalid
	}
	dir, err := filepath.Abs(profile + ".sessions")
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return nil, errors.New("unsafe session directory")
	}
	// Switching a new database to WAL needs an exclusive lock. SQLite's
	// busy handler cannot resolve two simultaneous journal mode upgrades.
	initLock, err := os.OpenFile(filepath.Join(dir, "init.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	defer initLock.Close()
	if err = syscall.Flock(int(initLock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "events.db")
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
		if err != nil {
			return nil, err
		}
		if err = f.Close(); err != nil {
			return nil, err
		}
	}
	st, err = os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return nil, errors.New("unsafe session database")
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout(3000)&_pragma=journal_mode(WAL)&_txlock=immediate"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Manager{db}, nil
}

// Close detaches this reader. Running sessions belong to their launchers.
func (m *Manager) Close() error { return m.db.Close() }
func token() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
func now() int64    { return time.Now().UnixMilli() }
func stamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }

type owner struct {
	*Manager
	id, generation string
}

func (m *Manager) start(name string, pid int, share, structured bool) (owner, error) {
	o := owner{m, token(), token()}
	_, err := m.db.Exec("INSERT INTO sessions VALUES(?,?,?,?,?,?,?,0)", o.id, o.generation, name, pid, now()+lease.Milliseconds(), share, structured)
	return o, err
}

func (o owner) finish() error {
	_, err := o.db.Exec("UPDATE sessions SET expires=0,shared=0 WHERE id=? AND generation=?", o.id, o.generation)
	return err
}

func (o owner) append(id, role, text string) error {
	if id == "" || len(id) > 256 || text == "" || len(text) > 1<<20 || (role != "terminal" && role != "agent" && role != "user") {
		return request.ErrInvalid
	}
	res, err := o.db.Exec(`INSERT INTO events(session,event,role,body,stamp)
 SELECT id,?,?,?,? FROM sessions WHERE id=? AND generation=? AND expires>0
 ON CONFLICT(session,event) DO NOTHING`, id, role, text, stamp(), o.id, o.generation)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	var match bool
	err = o.db.QueryRow("SELECT EXISTS(SELECT 1 FROM events JOIN sessions ON session=id WHERE session=? AND generation=? AND expires>0 AND event=? AND role=? AND body=?)", o.id, o.generation, id, role, text).Scan(&match)
	if err != nil || !match {
		return request.ErrInvalid
	}
	return nil
}

func (m *Manager) Shared(ctx context.Context) ([]string, error) {
	rows, err := m.db.QueryContext(ctx, "SELECT id FROM sessions WHERE shared=1 AND expires>? ORDER BY rowid DESC LIMIT 8", now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (m *Manager) Unshare(ctx context.Context, id string) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE sessions SET shared=0,epoch=epoch+1 WHERE id=?", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE deliveries SET state='stale',revision=NULL,body='' WHERE session=? AND state='queued'", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (m *Manager) List(ctx context.Context) ([]request.ThreadInfo, error) {
	rows, err := m.db.QueryContext(ctx, "SELECT id,name,expires FROM sessions WHERE pid>0 ORDER BY expires>? DESC,rowid DESC LIMIT 200", now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []request.ThreadInfo
	for rows.Next() {
		var info request.ThreadInfo
		var expires int64
		if err = rows.Scan(&info.ID, &info.Name, &expires); err != nil {
			return nil, err
		}
		info.Features = []string{"history"}
		if expires > now() {
			info.Features = append(info.Features, "send")
		} else {
			info.Name += " (ended)"
		}
		items = append(items, info)
	}
	return items, rows.Err()
}

type thread struct {
	*Manager
	info       request.ThreadInfo
	generation string
	binding    binding
	epoch      int64
	events     chan struct{}
	done       chan struct{}
	once       sync.Once
	mu         sync.Mutex
}

func (m *Manager) Link(ctx context.Context, id string, _ *request.Store) (request.Conversation, error) {
	t := &thread{Manager: m, done: make(chan struct{})}
	var expires int64
	err := m.db.QueryRowContext(ctx, "SELECT id,name,generation,expires,epoch FROM sessions WHERE pid>0 AND id=?", id).Scan(&t.info.ID, &t.info.Name, &t.generation, &expires, &t.epoch)
	if err != nil {
		return nil, request.ErrUnavailable
	}
	t.info.Features = []string{"history"}
	if expires > now() {
		t.info.Features = append(t.info.Features, "send")
		err = m.db.QueryRowContext(ctx, "SELECT pane,terminal,agent FROM bindings WHERE session=?", id).Scan(&t.binding.pane, &t.binding.terminal, &t.binding.agent)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		t.events = make(chan struct{}, 1)
		go t.watch()
	} else {
		t.info.Name += " (ended)"
	}
	return t, nil
}

func (t *thread) Metadata() request.ThreadInfo { return t.info }
func (t *thread) Done() <-chan struct{}        { return t.done }
func (t *thread) Close()                       { t.once.Do(func() { close(t.done) }) }
func (t *thread) Events() <-chan struct{}      { return t.events }

// One observer per link. The web server shares the resulting pages across tabs.
func (t *thread) watch() {
	ticker := time.NewTicker(350 * time.Millisecond)
	defer ticker.Stop()
	defer t.Close()
	var previous int64
	for {
		select {
		case <-t.done:
			return
		case <-ticker.C:
		}
		var latest int64
		err := t.db.QueryRow("SELECT COALESCE((SELECT MAX(seq) FROM events WHERE session=id),0) FROM sessions WHERE id=? AND generation=? AND epoch=? AND expires>?", t.info.ID, t.generation, t.epoch, now()).Scan(&latest)
		if err != nil {
			return
		}
		if latest != previous {
			previous = latest
			select {
			case t.events <- struct{}{}:
			default:
			}
		}
	}
}

func (t *thread) Page(ctx context.Context, cursor string) (request.ChatPage, error) {
	var p request.ChatPage
	var before int64 = 1<<63 - 1
	if cursor != "" {
		n, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || n <= 0 {
			return p, request.ErrInvalid
		}
		before = n
	}
	rows, err := t.db.QueryContext(ctx, `SELECT seq,role,body,stamp FROM events WHERE session=? AND seq<? ORDER BY seq DESC LIMIT 101`, t.info.ID, before)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	size := 0
	var latest int64
	for rows.Next() {
		var r request.ChatRow
		var n int64
		if err = rows.Scan(&n, &r.Role, &r.Text, &r.Timestamp); err != nil {
			return p, err
		}
		if len(p.Rows) > 0 && (size+len(r.Text) > 1<<20 || len(p.Rows) >= 100) {
			p.Cursor = p.Rows[len(p.Rows)-1].ID
			break
		}
		if latest == 0 {
			latest = n
		}
		r.ID = strconv.FormatInt(n, 10)
		p.Rows = append(p.Rows, r)
		size += len(r.Text)
	}
	for i, j := 0, len(p.Rows)-1; i < j; i, j = i+1, j-1 {
		p.Rows[i], p.Rows[j] = p.Rows[j], p.Rows[i]
	}
	p.Revision = request.ID(t.info.ID, t.generation, strconv.FormatInt(latest, 10))
	return p, rows.Err()
}

// Commit a unique reservation before the PTY owner can claim the input.
// A timeout after a claim is uncertain and must never trigger a retry.
func (t *thread) Send(ctx context.Context, rev, nonce, text, model string) (string, error) {
	if t.events == nil || model != "" || nonce == "" || len(nonce) > 128 || strings.TrimSpace(text) == "" || len(text) > 120<<10 || strings.IndexFunc(text, func(r rune) bool { return r < 32 && r != '\n' || r == 127 }) >= 0 {
		return "", request.ErrInvalid
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	select {
	case <-t.done:
		return "", request.ErrUnavailable
	default:
	}
	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var latest int64
	err = tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT MAX(seq) FROM events WHERE session=id),0) FROM sessions WHERE id=? AND generation=? AND epoch=? AND expires>?`, t.info.ID, t.generation, t.epoch, now()).Scan(&latest)
	if err != nil || request.ID(t.info.ID, t.generation, strconv.FormatInt(latest, 10)) != rev {
		return "", request.ErrUnavailable
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO deliveries VALUES(?,?,?,?,?,?,'queued')", t.info.ID, t.generation, nonce, rev, text, now()+3000)
	if err != nil {
		return "", request.ErrUnavailable
	}
	if tx.Commit() != nil {
		return "", request.ErrUnknownDelivery
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", request.ErrUnknownDelivery
		case <-timer.C:
			return "", request.ErrUnknownDelivery
		case <-tick.C:
			var state string
			err = t.db.QueryRowContext(ctx, "SELECT state FROM deliveries WHERE session=? AND nonce=?", t.info.ID, nonce).Scan(&state)
			if err != nil {
				return "", request.ErrUnknownDelivery
			}
			switch state {
			case "written":
				return nonce, nil
			case "failed":
				return "", request.ErrUnknownDelivery
			case "stale":
				return "", request.ErrUnavailable
			}
		}
	}
}
