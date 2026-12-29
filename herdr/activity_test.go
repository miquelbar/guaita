package herdr

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeActivityFixture(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestNativeActivityKeepsOnlyConversationText(t *testing.T) {
	stamp := "2026-01-02T13:15:00Z"
	cases := []struct {
		agent, env, file, rows string
	}{
		{"claude", "CLAUDE_CONFIG_DIR", "projects/example-workspace/fixture-session.jsonl",
			`{"type":"user","uuid":"one","timestamp":"2026-01-02T13:15:00Z","message":{"role":"user","content":[{"type":"text","text":"Check the demo build."}]}}
{"type":"assistant","uuid":"tool","message":{"role":"assistant","content":[{"type":"tool_use","name":"example"}]}}
{"type":"user","uuid":"tool-result","message":{"role":"user","content":[{"type":"tool_result","content":"Tool output stays hidden."}]}}
{"type":"assistant","uuid":"two","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Private reasoning."},{"type":"text","text":"The demo build passed."}]}}`},
		{"codex", "CODEX_HOME", "sessions/2026/01/02/rollout-2026-01-02T12-00-00-fixture-session.jsonl",
			`{"type":"event_msg","timestamp":"2026-01-02T13:15:00Z","payload":{"type":"user_message","message":"Check the demo build."}}
{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"A duplicate representation."}]}}
{"type":"event_msg","payload":{"type":"agent_message","message":"The demo build passed."}}`},
		{"agy", "GEMINI_DIR", "antigravity-cli/brain/fixture-session/example-run/transcripts/transcript_full.jsonl",
			`{"type":"USER_INPUT","source":"USER_EXPLICIT","step_index":1,"created_at":"2026-01-02T13:15:00Z","content":"Check the demo build."}
{"type":"GENERIC","source":"MODEL","step_index":2,"content":"Tool output stays hidden."}
{"type":"PLANNER_RESPONSE","source":"MODEL","step_index":3,"content":"The demo build passed."}`},
		{"vibe", "VIBE_HOME", "logs/session/fixture-session/messages.jsonl",
			`{"role":"user","message_id":"one","timestamp":"2026-01-02T13:15:00Z","content":"Check the demo build."}
{"role":"tool","content":"Tool output stays hidden."}
{"role":"assistant","message_id":"two","content":"The demo build passed."}`},
	}
	for _, tc := range cases {
		t.Run(tc.agent, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv(tc.env, dir)
			writeActivityFixture(t, dir, tc.file, tc.rows)
			ref := NativeSession{Agent: tc.agent, Kind: "id", Value: "fixture-session"}
			var reader ActivityReader
			snapshot := reader.Snapshot(AgentStatus{PaneID: "example-pane", TerminalID: "example-terminal", NativeSession: ref})
			if snapshot == nil || snapshot.Messages == nil || len(*snapshot.Messages) != 2 {
				t.Fatalf("unexpected snapshot: %+v", snapshot)
			}
			items := *snapshot.Messages
			if items[0].Role != "user" || items[0].Text != "Check the demo build." || items[0].Timestamp != stamp ||
				items[1].Role != "agent" || items[1].Text != "The demo build passed." || items[1].Timestamp != "" {
				t.Fatalf("unexpected items: %+v", items)
			}
			data, err := json.Marshal(snapshot)
			if err != nil || strings.Contains(string(data), dir) || strings.Contains(string(data), ref.Value) {
				t.Fatalf("snapshot disclosed source metadata: %s, %v", data, err)
			}
		})
	}
}

func TestActivityRejectsAPathOutsideItsProviderRoot(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	writeActivityFixture(t, other, "outside.jsonl", "{}")
	writeActivityFixture(t, dir, "projects/demo/inside.jsonl", "{}")
	link := filepath.Join(dir, "projects", "demo", "escape.jsonl")
	if err := os.Symlink(filepath.Join(other, "outside.jsonl"), link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(other, "outside.jsonl"), link} {
		if _, ok := readNativeActivity(NativeSession{Agent: "claude", Kind: "path", Value: path}); ok {
			t.Fatalf("unexpected access to a path outside the transcript root")
		}
	}
	if _, ok := readNativeActivity(NativeSession{Agent: "opencode", Kind: "id", Value: "bad'argument"}); ok {
		t.Fatal("unexpected access with an invalid session ID")
	}
}

func TestVibeActivityUpdatesAStableMessage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VIBE_HOME", dir)
	writeActivityFixture(t, dir, "logs/session/unified/fixture-session/journal/0001.jsonl",
		`{"type":"projection_delta","payload":{"delta":[{"op":"append_entry","entry":{"type":"message","id":"demo","sessionId":"fixture-session","role":"assistant","createdAt":1000,"content":[{"type":"text","text":"Checking…"}]}}]}}
{"type":"projection_delta","payload":{"delta":{"op":"replace_entry","entry":{"type":"message","id":"demo","sessionId":"fixture-session","role":"assistant","createdAt":1000,"content":[{"type":"text","text":"Check complete."}]}}}}
{"type":"projection_delta","payload":{"delta":{"op":"append_entry","entry":{"type":"message","id":"unrelated","sessionId":"another-session","role":"user","content":[{"type":"text","text":"Wrong conversation."}]}}}}`)
	items, ok := readNativeActivity(NativeSession{Agent: "vibe", Kind: "id", Value: "fixture-session"})
	if !ok || len(items) != 1 || items[0].ID != "demo" || items[0].Text != "Check complete." ||
		items[0].Timestamp != "1970-01-01T00:00:01Z" {
		t.Fatalf("unexpected Vibe messages: %+v", items)
	}
}

func TestCurrentCodexActivityUsesPublicConversationItems(t *testing.T) {
	items := parseActivityLines("codex", []byte(`{"type":"event_msg","payload":{"type":"agent_message","message":"An older reply."}}
{"type":"event_msg","payload":{"type":"user_message","message":"Check the example."}}
{"type":"event_msg","timestamp":"2026-01-02T13:14:00Z","payload":{"type":"item_completed","item":{"id":"u","type":"UserMessage","content":[{"type":"text","text":"Check the example."},{"type":"local_image","path":"/fixture/attachment.png"}]}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"id":"hidden","type":"HookPrompt","content":[{"type":"text","text":"Hook output."}]}}}
{"type":"event_msg","timestamp":"2026-01-02T13:15:00Z","payload":{"type":"item_completed","item":{"id":"a","type":"AgentMessage","content":[{"type":"Text","text":"The example passed.\n\n    details\n"}]}}}
{"type":"event_msg","payload":{"type":"agent_message","message":"The example passed.\n\n    details"}}
{"type":"event_msg","payload":{"type":"agent_message","message":"The example passed.\n\n    details"}}`), 0)
	if len(items) != 4 || items[0].Text != "An older reply." || items[1].ID != "u" ||
		items[2].ID != "a" || items[2].Text != "The example passed.\n\n    details\n" ||
		items[3].Text != "The example passed.\n\n    details" {
		t.Fatalf("unexpected public messages: %+v", items)
	}
}

func TestOpenCodeActivityReadsOnlyTheSelectedSession(t *testing.T) {
	sqlite, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 is unavailable")
	}
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)
	dir := filepath.Join(base, "opencode")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	schema := `CREATE TABLE message (id TEXT, session_id TEXT, time_created INTEGER, data TEXT);
CREATE TABLE part (id TEXT, message_id TEXT, session_id TEXT, data TEXT);
INSERT INTO message VALUES
  ('request','ses_example',1000,'{"role":"user"}'),
  ('answer','ses_example',2000,'{"role":"assistant"}'),
  ('unrelated','ses_other',3000,'{"role":"user"}');
INSERT INTO part VALUES
  ('one','request','ses_example','{"type":"text","text":"Check the example."}'),
  ('two','answer','ses_example','{"type":"text","text":"Check passed."}'),
  ('three','answer','ses_example','{"type":"text","text":"Synthetic context.","synthetic":true}'),
  ('four','answer','ses_example','{"type":"tool","text":"Tool output."}'),
  ('five','unrelated','ses_other','{"type":"text","text":"Another conversation."}');`
	if out, err := exec.Command(sqlite, filepath.Join(dir, "opencode.db"), schema).CombinedOutput(); err != nil {
		t.Fatalf("fixture database: %s: %v", out, err)
	}
	items, ok := readNativeActivity(NativeSession{Agent: "opencode", Kind: "id", Value: "ses_example"})
	if !ok || len(items) != 2 || items[0].Text != "Check the example." || items[1].Text != "Check passed." ||
		items[1].Timestamp != "1970-01-01T00:00:02Z" {
		t.Fatalf("unexpected OpenCode messages: %+v", items)
	}
}

func TestCompletionRecoversMissingFinalReply(t *testing.T) {
	const completion = `{"type":"event_msg","payload":{"type":"task_complete","last_agent_message":"Totals match."}}`
	for _, prefix := range []string{
		`{"type":"event_msg","payload":{"type":"user_message","message":"Check totals"}}`,
		`{"type":"event_msg","payload":{"type":"agent_message","message":"Totals match."}}`,
	} {
		items := parseActivityLines("codex", []byte(prefix+"\n"+completion), 0)
		if last := items[len(items)-1]; last.Role != "agent" || last.Text != "Totals match." || len(items) > 1 && items[0].Role == "agent" {
			t.Fatalf("unexpected completion: %+v", items)
		}
	}
}

func TestCodexTipPreservesReply(t *testing.T) {
	capture := "• List files\n  └ example.txt\n• Completed.\n  └ Tip: Copy the latest reply."
	messages := []ActivityMessage{{Role: "agent", Text: "Completed."}}
	if agrees, observed := CodexActivityAgrees(messages, capture); !agrees || !observed {
		t.Fatal("reply above tip was not recognized")
	}
	if anchors := codexTimeAnchors(capture); len(anchors) != 1 || anchors[0].line != "Completed." {
		t.Fatalf("unexpected anchors: %v", anchors)
	}
}

func TestMissingTranscriptDoesNotKeepPreviousSpeech(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	file := "sessions/2026/01/02/rollout-demo-first.jsonl"
	writeActivityFixture(t, home, file, `{"type":"event_msg","payload":{"type":"user_message","message":"Previous text."}}`)
	status := AgentStatus{PaneID: "p", TerminalID: "t", NativeSession: NativeSession{Agent: "codex", Kind: "id", Value: "first"}}
	var reader ActivityReader
	before := reader.Snapshot(status)
	if before.Messages == nil || len(*before.Messages) != 1 {
		t.Fatal("missing initial transcript")
	}
	if err := os.Remove(filepath.Join(home, file)); err != nil {
		t.Fatal(err)
	}
	entry := reader.cache[before.Session]
	entry.checked = time.Time{}
	reader.cache[before.Session] = entry
	if reader.Snapshot(status).Messages != nil {
		t.Fatal("missing transcript kept stale messages")
	}
}
