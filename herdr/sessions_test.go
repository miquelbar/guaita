package herdr

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAvailableAgentToolsIncludesPATHAndUserExecutables(t *testing.T) {
	bin := t.TempDir()
	home := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	localBin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(localBin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(bin, "hermes"),
		filepath.Join(localBin, "vibe"),
		filepath.Join(bin, "other-executable"),
	} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	found := map[string]string{}
	for _, tool := range AvailableAgentTools() {
		found[tool.ID] = tool.Name
	}
	if found["vibe"] != "Vibe" || found["hermes"] != "Hermes" || found["other-executable"] != "" {
		t.Fatalf("unexpected installed agent tools: %v", found)
	}
	if _, err := CreateSession("other-executable", ""); !errors.Is(err, ErrAgentKind) {
		t.Fatalf("non-agent executable should be rejected, got %v", err)
	}
}

func TestSessionLifecyclePreservesHerdrIDs(t *testing.T) {
	oldExec, oldLookPath := execCommand, lookPath
	t.Cleanup(func() { execCommand, lookPath = oldExec, oldLookPath })
	t.Setenv("TEST_HERDR_MODE", "session_lifecycle")
	lookPath = func(name string) (string, error) { return "/fixture/bin/" + name, nil }
	var calls [][]string
	execCommand = func(bin string, args ...string) *exec.Cmd {
		calls = append(calls, args)
		return fakeExecCommand(bin, args...)
	}

	id, err := CreateSession("codex", "wA:p1")
	if err != nil || id != "wA:pB" {
		t.Fatalf("unexpected new session %q, %v", id, err)
	}
	if err := CloseSession(id); err != nil {
		t.Fatal(err)
	}
	// Another client may still identify its source pane after it has closed.
	if _, err := CreateSession("codex", "wA:pC"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"pane", "list"},
		{"tab", "create", "--workspace", "wA", "--label", "codex", "--no-focus", "--cwd", "/fixture/project"},
		{"agent", "start", "guaita-wa-pb", "--kind", "codex", "--pane", "wA:pB"},
		{"pane", "list"},
		{"pane", "close", "wA:pB"},
		{"pane", "list"},
		{"tab", "create", "--workspace", "wA", "--label", "codex", "--no-focus", "--cwd", "/fixture/project"},
		{"agent", "start", "guaita-wa-pb", "--kind", "codex", "--pane", "wA:pB"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("got CLI calls %q, want %q", calls, want)
	}
}
