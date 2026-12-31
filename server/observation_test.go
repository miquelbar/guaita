package server

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"guaita/herdr"
	"guaita/request"
)

func TestDashboardSharesInventoryButNeverAuthorizesFromCache(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FIXTURE_DIR", dir)
	t.Setenv("CODEX_HOME", dir)
	const script = `#!/bin/sh
case "$1 $2" in
 "status --json") echo read >> "$FIXTURE_DIR/reads"; echo '{}' ;;
 "agent list") echo '{"result":{"agents":[{"pane_id":"left","agent":"codex","terminal_id":"one","focused":true,"agent_session":{"kind":"id","value":"alpha"}},{"pane_id":"right","agent":"codex","terminal_id":"two","agent_session":{"kind":"id","value":"beta"}}]}}' ;;
 "pane list")
 if test -f "$FIXTURE_DIR/change"; then
 echo '{"result":{"panes":[{"pane_id":"right","agent":"codex","terminal_id":"two","agent_session":{"kind":"id","value":"gamma"}}]}}'
 else echo '{"result":{"panes":[]}}'; fi ;;
 "pane read") echo "body-$3" ;;
 *) echo write >> "$FIXTURE_DIR/writes"; exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "herdr"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	s := New(Config{RequestSources: []string{request.Codex}})
	s.requests.SetOnline(request.Codex, true)
	open := func(id string) {
		s.requests.Open(request.Request{ID: id, Source: request.Codex, Session: "beta", Questions: []request.Question{{Text: "Same prompt"}}}, nil)
	}
	open("request-one")
	a := s.dashboardStatus("left")
	b := s.dashboardStatus("right")
	if a.Waiting || !b.NativeRequest || b.PromptText != "Same prompt" || b.PromptID == "" || len(b.NativeRequestIDs) != 1 || b.NativeRequestIDs[0] != "request-one" || a.Output == b.Output || b.NativeSession.Value != "beta" || !a.Panes[1].Waiting {
		t.Fatal("wrong native projection")
	}
	if auto := s.dashboardStatus(""); auto.PaneID != "left" {
		t.Fatal("user selection changed default")
	}
	data, err := json.Marshal(a)
	if err != nil || strings.Contains(string(data), "body-right") || strings.Contains(string(data), "beta") {
		t.Fatal("leaked another pane")
	}
	reads, err := os.ReadFile(filepath.Join(dir, "reads"))
	if err != nil || string(reads) != "read\n" {
		t.Fatal("repeated acquisition")
	}
	s.requests.Resolve("request-one")
	open("request-two")
	next := s.dashboardStatus("right")
	if next.PromptID == b.PromptID || len(next.NativeRequestIDs) != 1 || next.NativeRequestIDs[0] != "request-two" {
		t.Fatal("old request survived replacement")
	}
	s.requests.Resolve("request-two")
	if s.dashboardStatus("right").NativeRequest {
		t.Fatal("closed request still active")
	}
	if err := os.WriteFile(filepath.Join(dir, "change"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.sendConversationMessage("right", herdr.ActivitySessionID(b), "", "draft"); err == nil {
		t.Fatal("cached view authorized write")
	}
	if _, err := os.Stat(filepath.Join(dir, "writes")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected action")
	}
	if _, ok := (dashboardObservation{status: a, until: time.Now().Add(-time.Second)}).view("left"); ok {
		t.Fatal("expired view")
	}
}

func TestDashboardDefaultsToStablePane(t *testing.T) {
	s := New(Config{})
	req := httptest.NewRequest("GET", "http://localhost/", nil)
	req.RemoteAddr = "127.0.0.1:7777"
	active := "one"
	s.statusProvider = func() (herdr.AgentStatus, error) {
		return herdr.AgentStatus{PaneID: active, Output: active, Panes: []herdr.PaneSummary{{PaneID: active}}, HerdrOnline: true}, nil
	}
	if st, pane := s.dashboardFor(req); st.PaneID != "one" || pane != "one" {
		t.Fatal("initial pane not pinned")
	}
	active = "two"
	if st, pane := s.dashboardFor(req); st.PaneID != "" || st.Output != "" || pane != "one" {
		t.Fatal("missing selection exposed another conversation")
	}
	s.selectPane(req, "")
	if st, pane := s.dashboardFor(req); st.PaneID != "two" || pane != "" {
		t.Fatal("automatic selection not restored")
	}
}
