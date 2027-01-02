package server

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"guaita/herdr"
)

// The first machine holds a write open while the second one accepts input.
func TestCoreConcurrentMachines(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FIXTURE_DIR", dir)
	script := `#!/bin/sh
case "$1" in
ls) echo '{"terminals":[{"address":"t1","state":"live"},{"address":"lab/t1","state":"live"}]}' ;;
get) printf '{"address":"%s","pid":12,"created_ms":1,"state":"live"}\n' "$3" ;;
read) echo '{"text":"sample","complete":true}' ;;
send)
  if test "$4" = t1; then
    touch "$FIXTURE_DIR/started"
    while ! test -f "$FIXTURE_DIR/release"; do sleep 0.02; done
  else
    test "$4" = lab/t1 || exit 1
  fi ;;
*) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "hc"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	c, err := herdr.NewCore("local,lab")
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{Backend: "core", Core: c})
	st, _, _, err := s.pollStatus()
	for until := time.Now().Add(3 * time.Second); len(st.Panes) != 2 && time.Now().Before(until); {
		time.Sleep(10 * time.Millisecond)
		st, _, _, err = s.pollStatus()
	}
	if err != nil || len(st.Panes) != 2 {
		t.Fatal(st, err)
	}
	send := func(i int) error {
		p, _ := st.Panes[i].ObservedStatus()
		return s.sendConversationMessage(t.Context(), p.PaneID, herdr.ActivitySessionID(p), "", "draft")
	}
	done := make(chan error, 1)
	go func() { done <- send(0) }()
	defer func() {
		os.WriteFile(filepath.Join(dir, "release"), nil, 0600)
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first dispatch never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := send(0); !errors.Is(err, herdr.ErrSubmissionInProgress) {
		t.Fatal("duplicate dispatch", err)
	}
	if err := send(1); err != nil {
		t.Fatal("other machine blocked", err)
	}
}
