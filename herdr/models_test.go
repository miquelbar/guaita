package herdr

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestModelCatalogAndLaunchValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "models_cache.json"), []byte(`{"models":[{"slug":"fixture-fast","visibility":"list"},{"slug":"private","visibility":"hide"},{"slug":"--unsafe","visibility":"list"},{"slug":"invalid value","visibility":"list"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ModelsForAgent("codex"), []string{"fixture-fast"}) {
		t.Fatal("unsafe catalog")
	}
	if err := os.Mkdir(filepath.Join(dir, "opencode"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "opencode", "model.json"), []byte(`{"recent":[{"providerID":"demo","modelID":"fast"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ModelsForAgent("opencode"), []string{"demo/fast"}) {
		t.Fatal("wrong catalog")
	}
	for _, m := range []string{"private", "--unsafe", "invalid value", "demo/fast"} {
		if _, err := CreateSessionWithModel("codex", "", "", false, m); err != ErrAgentKind {
			t.Fatalf("invalid model %s", m)
		}
	}
}

func TestModelMenuRequiresEditorOrKnownPicker(t *testing.T) {
	s := AgentStatus{PaneID: "p", TerminalID: "t", Panes: []PaneSummary{{PaneID: "p", Agent: "codex"}}}
	for _, tc := range []struct{ text, action string }{
		{"› Ask Codex to do anything\n─────\n  GPT-6.2 Sol medium · /demo\n\n\n\n\n\n\n\n\n\n\n\n\n", "open"},
		{"› unsent text\n  GPT-6.2 Sol medium · /demo", ""},
		{"Select Model and Effort\n› 1. Example A  Fast\n  2. Example B  Slower\n  enter select · esc back\n", "model"},
		{"Select Reasoning Level for Example\n  1. Low  Fast\n› 2. Medium  Slower\n  enter default · s session · esc back", "effort"},
		{"Select Reasoning Level for Example\n› 1. Low\nenter default · esc back", ""},
	} {
		s.Output = tc.text
		got := SessionPermissions(s)
		if tc.action == "" && got != nil || tc.action != "" && (got == nil || got.Action != tc.action) {
			t.Fatalf("expected %q, got %+v", tc.action, got)
		}
	}
}
