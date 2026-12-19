package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"guaita/herdr"
)

func TestProjectFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const pdf = "%PDF-1.4\nexample\n%%EOF"
	write("docs/report one.pdf", pdf)
	write("docs/review.xlsx", "PK\x03\x04sheet")
	write("docs/other.pdf", pdf)
	write("docs/page.html", "example")
	write(".hidden/report.pdf", pdf)
	write("docs/fake.pdf", "invalid")
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	write("docs/chart.png", picture.String())
	if err := os.Symlink(filepath.Join(dir, "docs"), filepath.Join(dir, "shortcut")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "docs", "other.pdf"), filepath.Join(dir, "link.pdf")); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	base := filepath.Join(home, "sessions", "2026", "01", "01")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	const report = "docs/report%20one.pdf"
	reply := "| Edition | Mobile | Desktop |\n|---|---|---|\n| Example | [PDF · 1 MB](" + report + ") | ![Chart](file://" + dir + "/docs/chart.png) |\n" +
		"docs/review.xlsx\n`docs/fake.pdf`\n[Private](.hidden/report.pdf) [Outside](../other.pdf) [Link](link.pdf) [Shortcut](shortcut/report%20one.pdf) [Page](docs/page.html)"
	row, _ := json.Marshal(map[string]any{"type": "event_msg", "payload": map[string]string{"type": "agent_message", "message": reply}})
	data := append([]byte(`{"type":"event_msg","payload":{"type":"user_message","message":"docs/other.pdf"}}`+"\n"), row...)
	if err := os.WriteFile(filepath.Join(base, "rollout-fixture-example.jsonl"), data, 0600); err != nil {
		t.Fatal(err)
	}
	s := New(Config{SessionToken: "pair-example", LocalIP: "192.0.2.1"})
	status := herdr.AgentStatus{WorkingDir: dir, PaneID: "example", TerminalID: "terminal", NativeSession: herdr.NativeSession{Agent: "codex", Kind: "id", Value: "example"}}
	s.statusProvider = func() (herdr.AgentStatus, error) { return status, nil }
	payload := s.sessionSnapshot(status, "")
	files := payload.Files
	if len(files) != 4 || files[report].Name != "report one.pdf" {
		t.Fatalf("unexpected files: %v", files)
	}
	handler := s.Routes()
	cookie := ""
	origin := ""
	request := func(raw, query, part string, code int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", "http://192.0.2.1:8085/api/activity/file/"+files[raw].ID+query, nil)
		r.RemoteAddr = "192.0.2.2:53001"
		r.Header.Set("Origin", origin)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "guaita_session", Value: cookie})
		}
		if part != "" {
			r.Header.Set("Range", part)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("expected %d, received %d for %q", code, w.Code, raw)
		}
		return w
	}
	request(report, "", "", 401)
	var err error
	cookie, _, err = s.claimPairingToken("pair-example")
	if err != nil {
		t.Fatal(err)
	}
	origin = "https://example.invalid"
	request(report, "", "", 403)
	origin = ""
	w := request(report, "", "bytes=0-4", 206)
	if w.Body.String() != "%PDF-" || w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "inline") {
		t.Fatal("missing inline PDF range")
	}
	for _, key := range []string{report, "docs/review.xlsx"} {
		w = request(key, "?download", "", 200)
		if !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("unsafe download headers")
		}
	}
	w = request("file://"+dir+"/docs/chart.png", "", "", 200)
	if !bytes.Equal(w.Body.Bytes(), picture.Bytes()) {
		t.Fatal("unexpected preview")
	}
	request("docs/fake.pdf", "", "", 404)
	status.WorkingDir = t.TempDir()
	request(report, "", "", 404)
	status.WorkingDir = dir
	status.NativeSession.Value = "different"
	request(report, "", "", 404)
	status.NativeSession.Value = "example"
	write("docs/report one.pdf", pdf+" changed")
	request(report, "", "", 404)
}

func TestProjectFilePaths(t *testing.T) {
	dir := t.TempDir()
	for _, raw := range []string{"../example.pdf", "docs/%2e%2e/example.pdf", "https://example.invalid/a.pdf", "file://host/a.pdf", "/example.pdf", "docs/.private.pdf", "x.svg", "x.txt", "test%00.pdf", "test.pdf?download", "docs\\example.pdf"} {
		if projectPath(dir, raw) != "" {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, raw := range []string{"./docs/a.pdf", dir + "/docs/a.pdf", "file://" + dir + "/docs/a.pdf", "<docs/a.pdf>"} {
		if projectPath(dir, raw) != "docs/a.pdf" {
			t.Errorf("rejected %q", raw)
		}
	}
}

func TestFileLinksInConversation(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node executable not found")
	}
	script := workspaceScript + `
const assert = require('node:assert/strict');
const table = readMarkdownTable([
    '| Edition | Mobile | Desktop |',
    '|---|:---:|---:|',
    '| Short | [PDF · 1 MB](docs/report%20one.pdf) | ![Chart](chart.png) |',
    'Notes'
], 0);
assert.deepEqual(table.headers, ['Edition', 'Mobile', 'Desktop']);
assert.equal(table.end, 3);
assert.equal(readMarkdownTable(['One | Two', 'Other | text'], 0), null);
function element(tag) {
    return {tag, dataset:{}, childNodes:[],
        append(...nodes) { this.childNodes.push(...nodes); },
        appendChild(node) { this.append(node); },
        prepend(node) { this.childNodes.unshift(node); },
        replaceChildren(fragment) { this.childNodes = fragment.childNodes; }
    };
}
global.document = {createElement:element, createDocumentFragment:()=>element('fragment'), createTextNode:text=>text};
Object.defineProperty(global,'navigator',{value:{share(){},canShare(){return true;}}});
const files = new Map([
    ['docs/report%20one.pdf',{name:'report one.pdf', type:'application/pdf', id:'first'}],
    ['chart.png',{name:'chart.png', type:'image/png', id:'second'}]
]);
function render(text) {
    const cell = element('td');
    renderInlineMarkdown(cell, text, files);
    return cell.childNodes.filter(item => item.tag);
}
const pdf = render(table.rows[0][1])[0];
assert.equal(pdf.childNodes[0].href,'/api/activity/file/first');
assert.equal(pdf.childNodes[0].textContent,'PDF · 1 MB');
assert.equal(pdf.childNodes[1].download,'report one.pdf');
assert.equal(pdf.childNodes[2].textContent,'Share');
const image = render(table.rows[0][2])[0];
assert.equal(image.childNodes[0].childNodes[0].src,'/api/activity/file/second');
assert.equal(render('See chart.png.')[0].className,'project-file');
assert.equal(render('[Unavailable](file:///outside.pdf)').length,0);
assert.equal(render('[Remote](https://example.invalid/report.pdf)')[0].href,'https://example.invalid/report.pdf');
`
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("file links: %v: %s", err, out)
	}
}
