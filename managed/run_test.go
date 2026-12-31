package managed

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"guaita/request"
)

// Use a separate process because the launcher owns stdin and signal handling.
func TestRealPTYAcrossReaderRestart(t *testing.T) {
	if profile := os.Getenv("GUAITA_FIXTURE_RUN"); profile != "" {
		if err := Run(profile, []string{"-share", "--", "/bin/sh", "-c", `test -t 0 || exit 1; echo ready; read -r line; echo "received $line"; read -r more`}); err != nil {
			t.Fatal(err)
		}
		return
	}
	profile := filepath.Join(t.TempDir(), "example")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	first := database(t, profile)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRealPTYAcrossReaderRestart$")
	cmd.Env = append(os.Environ(), "GUAITA_FIXTURE_RUN="+profile)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	wait := func(check func() bool) {
		t.Helper()
		for !check() {
			select {
			case <-ctx.Done():
				t.Fatal("terminal timed out")
			case <-time.After(25 * time.Millisecond):
			}
		}
	}
	var id string
	wait(func() bool {
		ids, err := first.Shared(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(ids) == 0 {
			return false
		}
		id = ids[0]
		return true
	})
	first.Close()
	second := database(t, profile)
	c := link(t, second, id)
	var page request.ChatPage
	wait(func() bool {
		page, _ = c.Page(ctx, "")
		return len(page.Rows) > 0 && strings.Contains(page.Rows[0].Text, "ready")
	})
	if _, err := c.Send(ctx, page.Revision, "unique", "sample", ""); err != nil {
		t.Fatal(err)
	}
	wait(func() bool {
		page, _ = c.Page(ctx, "")
		var text strings.Builder
		for _, row := range page.Rows {
			if row.Role == "terminal" {
				text.WriteString(row.Text)
			}
		}
		return strings.Contains(text.String(), "received sample")
	})
	count := 0
	for _, row := range page.Rows {
		if row.Role == "user" && row.Text == "sample" {
			count++
		}
		if row.Role == "agent" {
			t.Fatal("invented terminal author")
		}
	}
	if count != 1 {
		t.Fatal("missing or duplicate input")
	}
}
