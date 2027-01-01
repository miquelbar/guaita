package managed

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/creack/pty"
	"golang.org/x/term"
	"guaita/request"
)

// Claim once, including across simultaneous requests from separate servers.
func (o owner) dispatch(w io.Writer, structured, paste bool) error {
	var nonce string
	err := o.db.QueryRow("SELECT nonce FROM deliveries WHERE session=? AND state='queued' LIMIT 1", o.id).Scan(&nonce)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	tx, err := o.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var body, rev string
	var deadline, latest int64
	err = tx.QueryRow(`SELECT body,revision,deadline,COALESCE((SELECT MAX(seq) FROM events WHERE session=?),0)
 FROM deliveries WHERE session=? AND generation=? AND nonce=? AND state='queued'
 AND EXISTS(SELECT 1 FROM sessions WHERE id=? AND generation=? AND expires>?)`, o.id, o.id, o.generation, nonce, o.id, o.generation, now()).Scan(&body, &rev, &deadline, &latest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	stale := deadline <= now() || rev != request.ID(o.id, o.generation, strconv.FormatInt(latest, 10))
	multiline := strings.Contains(body, "\n") || len(body) >= 1024
	if multiline && !paste {
		stale = true
	}
	if stale {
		_, err = tx.Exec("UPDATE deliveries SET state='stale',body='',revision=NULL WHERE session=? AND nonce=?", o.id, nonce)
	} else {
		_, err = tx.Exec("UPDATE deliveries SET state='claimed',body='' WHERE session=? AND nonce=?", o.id, nonce)
	}
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil || stale {
		return err
	}
	input := body
	if multiline {
		input = "\x1b[200~" + input + "\x1b[201~"
	}
	n, writeErr := io.WriteString(w, input+"\r")
	state := "written"
	if writeErr != nil || n != len(input)+1 {
		state = "failed"
	} else if !structured {
		if err = o.append("input:"+nonce, "user", body); err != nil {
			return err
		}
	}
	_, err = o.db.Exec("UPDATE deliveries SET state=? WHERE session=? AND nonce=?", state, o.id, nonce)
	return err
}

// Session hooks read identity only from the child environment. No pane names,
// current directories or screen fragments participate in routing.
func Event(r io.Reader) error {
	profile, id, gen := os.Getenv("GUAITA_SESSION_PROFILE"), os.Getenv("GUAITA_SESSION_ID"), os.Getenv("GUAITA_GENERATION")
	if profile == "" || id == "" || gen == "" {
		return request.ErrInvalid
	}
	var e struct{ ID, Role, Text string }
	raw, err := io.ReadAll(io.LimitReader(r, 2<<20))
	if err != nil || len(raw) >= 2<<20 || json.Unmarshal(raw, &e) != nil || e.ID == "" {
		return request.ErrInvalid
	}
	m, err := Open(profile)
	if err != nil {
		return err
	}
	defer m.Close()
	var ok bool
	if m.db.QueryRow("SELECT structured FROM sessions WHERE id=? AND generation=? AND expires>?", id, gen, now()).Scan(&ok) != nil || !ok {
		return request.ErrUnavailable
	}
	return (owner{m, id, gen}).append("hook:"+e.ID, e.Role, e.Text)
}

// Preserve UTF-8 boundaries and strip terminal control sequences even when
// they span reads. The local terminal still receives the original bytes.
type projection struct {
	state        byte
	tail, params string
	paste        bool
}

func (p *projection) text(data []byte) string {
	s := p.tail + string(data)
	p.tail = ""
	var out strings.Builder
	for len(s) > 0 {
		if !utf8.FullRuneInString(s) {
			p.tail = s
			break
		}
		r, n := utf8.DecodeRuneInString(s)
		s = s[n:]
		switch p.state {
		case 0:
			if r == 27 {
				p.state = 1
			} else if r == '\n' || r == '\t' || r >= 32 && r != 127 {
				out.WriteRune(r)
			}
		case 1:
			switch r {
			case '[':
				p.params = ""
				p.state = 2
			case ']', 'P', '^', '_':
				p.state = 3
			default:
				p.state = 0
			}
		case 2:
			if r >= 64 && r <= 126 {
				if strings.HasPrefix(p.params, "?") && (r == 'h' || r == 'l') && slices.Contains(strings.Split(p.params[1:], ";"), "2004") {
					p.paste = r == 'h'
				}
				p.state = 0
			} else if len(p.params) < 256 {
				p.params += string(r)
			}
		case 3:
			if r == 7 {
				p.state = 0
			} else if r == 27 {
				p.state = 4
			}
		case 4:
			if r == '\\' {
				p.state = 0
			} else {
				p.state = 3
			}
		}
	}
	return out.String()
}

func Run(profile string, args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	cfg := flags.String("config", profile, "Guaita profile")
	share := flags.Bool("share", false, "Share this session and allow paired input while running")
	var binding binding
	flags.StringVar(&binding.pane, "pane", "", "Workspace pane")
	flags.StringVar(&binding.terminal, "terminal", "", "Workspace terminal")
	flags.StringVar(&binding.agent, "agent", "", "Workspace agent")
	history := flags.String("history", "", "Import a JSONL transcript before launch")
	structured := flags.Bool("events", false, "Use only structured hook events for chat")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() == 0 || *cfg == "" {
		return errors.New("usage: guaita run [-share] [-events] -- PROGRAM [ARG...]")
	}
	abs, err := filepath.Abs(*cfg)
	if err != nil {
		return err
	}
	m, err := Open(abs)
	if err != nil {
		return err
	}
	defer m.Close()
	name := filepath.Base(flags.Arg(0))
	o, err := m.start(name, 0, false, *structured)
	if err != nil {
		return err
	}
	defer o.finish()
	if *history != "" {
		file, err := os.Open(*history)
		if err != nil {
			return err
		}
		err = o.importHistory(file)
		file.Close()
		if err != nil {
			return err
		}
	}
	if binding.pane != "" {
		release, err := o.bind(binding)
		if err != nil {
			return err
		}
		defer release()
	}
	cmd := exec.Command(flags.Arg(0), flags.Args()[1:]...)
	cmd.Env = append(os.Environ(), "GUAITA_SESSION_PROFILE="+abs, "GUAITA_SESSION_ID="+o.id, "GUAITA_GENERATION="+o.generation)
	size, err := pty.GetsizeFull(os.Stdin)
	if err != nil {
		size = &pty.Winsize{Cols: 100, Rows: 32}
	}
	master, err := pty.StartWithSize(cmd, size)
	if err != nil {
		return err
	}
	defer master.Close()
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	if _, err = m.db.Exec("UPDATE sessions SET pid=?,shared=?,expires=? WHERE id=?", cmd.Process.Pid, *share, now()+lease.Milliseconds(), o.id); err != nil {
		return err
	}
	if term.IsTerminal(int(os.Stdin.Fd())) {
		state, err := term.MakeRaw(int(os.Stdin.Fd()))
		if err != nil {
			return err
		}
		defer term.Restore(int(os.Stdin.Fd()), state)
	}
	changes := make(chan os.Signal, 1)
	signal.Notify(changes, syscall.SIGWINCH, syscall.SIGTERM, syscall.SIGHUP, os.Interrupt)
	defer signal.Stop(changes)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var writes sync.Mutex
	go func() {
		b := make([]byte, 4096)
		for {
			n, e := os.Stdin.Read(b)
			if n > 0 {
				writes.Lock()
				_, err := master.Write(b[:n])
				writes.Unlock()
				if err != nil {
					return
				}
			}
			if e != nil {
				return
			}
		}
	}()
	output := make(chan []byte, 16)
	go func() {
		defer close(output)
		for {
			b := make([]byte, 32768)
			n, e := master.Read(b)
			if n > 0 {
				select {
				case output <- b[:n]:
				case <-ctx.Done():
					return
				}
			}
			if e != nil {
				return
			}
		}
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	pulse := time.NewTicker(time.Second)
	defer pulse.Stop()
	var screen projection
	for {
		select {
		case sig := <-changes:
			if sig == syscall.SIGWINCH {
				_ = pty.InheritSize(os.Stdin, master)
				continue
			}
			return fmt.Errorf("session stopped: %v", sig)
		case b, ok := <-output:
			if !ok {
				return cmd.Wait()
			}
			if _, err = os.Stdout.Write(b); err != nil {
				return err
			}
			if text := screen.text(b); !*structured && text != "" {
				if err = o.append(token(), "terminal", text); err != nil {
					return err
				}
			}
		case <-tick.C:
			writes.Lock()
			err = o.dispatch(master, *structured, screen.paste)
			writes.Unlock()
			if err != nil {
				return err
			}
		case <-pulse.C:
			if _, err = m.db.Exec("UPDATE sessions SET expires=? WHERE id=? AND generation=?", now()+lease.Milliseconds(), o.id, o.generation); err != nil {
				return err
			}
		}
	}
}
