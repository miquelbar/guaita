package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strings"
	"testing"

	"guaita/herdr"
)

func TestChatMessageSize(t *testing.T) {
	srv := New(Config{})
	srv.statusProvider = func() (herdr.AgentStatus, error) { return herdr.AgentStatus{}, nil }
	text := strings.Repeat("🙂", 120*1024/4)
	for _, tc := range []struct {
		text string
		want int
	}{
		{text, http.StatusConflict}, // Accepted by the composer, then blocked by the missing pane.
		{text + "x", http.StatusRequestEntityTooLarge},
		{strings.Repeat("🙂", 150000), http.StatusRequestEntityTooLarge},
		{" ", http.StatusBadRequest},
	} {
		form := url.Values{"action": {tc.text}, "message": {"1"}, "pane_id": {"fixture"}}
		req := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(form.Encode()))
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		srv.HandleAction(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%d bytes: got %d, want %d", len(tc.text), rec.Code, tc.want)
		}
	}
	if clean, ok := sanitizeActionInput(text, false, true); !ok || clean != text {
		t.Error("composer did not preserve the full message")
	}
}

func TestChatReusedIDChangesAuthor(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node executable not found")
	}
	start := strings.Index(workspaceScript, "function receiveConversationMessages(")
	end := strings.Index(workspaceScript, "function receiveMessages(")
	script := workspaceScript[start:end] + `
const activePane='fixture', observedByPane=new Map(), recentSends=()=>[], pendingConversationMessage=()=>null;
const renderActivityImages=()=>{}, activityByPane=new Map(), renderObservedReply=()=>{};
function append(pane,role,label,text){return {role,label,text,remove(){this.removed=true},querySelector(){return {}}}}
receiveConversationMessages([{id:'1',role:'user',text:'Check'}]);
const first=observedByPane.get(activePane)[0].message;
receiveConversationMessages([{id:'1',role:'agent',text:'Done'}]);
const second=observedByPane.get(activePane)[0].message;
if(!first.removed||second.label!=='Agent'||second.role!=='agent'||second.text!=='Done')throw Error('wrong author after refresh');
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestComposerKeys(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	script := workspaceScript + `
const assert=require('node:assert/strict');
assert.notEqual(composerKey('p','first',''),composerKey('p','second',''));
assert.notEqual(composerKey('p','first',''),composerKey('p','first','question'));
assert.notEqual(composerKey('p','first','one'),composerKey('p','first','two'));
`
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestSubmissionDoesNotInventAnotherMessage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	start := strings.Index(workspaceScript, "sent(text, pane, { questionID")
	end := strings.Index(workspaceScript[start:], "\n        };")
	script := `const findQuestion=()=>null,updateEmpty=()=>{};
 function append(){throw Error('Local echo duplicated a provider message')}
 const chat={` + workspaceScript[start:start+end] + `};
 chat.sent('Fictional text','pane',{composer:true,at:new Date()});
 chat.sent('Choice','pane',{composer:false,at:new Date()});
 `
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}

func TestLinkedModelPreference(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node executable not found")
	}
	start := strings.Index(chatJS, "function preference(")
	end := strings.Index(chatJS, "function syncModel(")
	script := chatJS[start:end] + `
const assert=require("node:assert/strict");
const selections=new Map(),storage=new Map(),model={},buttons=()=>{};
const sessionStorage={getItem:k=>storage.get(k),setItem:(k,v)=>storage.set(k,v),removeItem:k=>storage.delete(k)};
const current={key:"first",info:{models:["one","two"]}};
chooseModel("two");
selections.clear();
assert.equal(preference(current),"two");
assert.equal(preference({...current,key:"second"}),"");
chooseModel("unavailable");
assert.equal(preference(current),"two");
assert.equal(preference({...current,info:{models:["one"]}}),"");
chooseModel("");
selections.clear();
assert.equal(preference(current),"");
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestTerminalSeparatesRecoveredTextAndClearsItOnFallback(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	start := strings.Index(workspaceScript, "function terminalLines(")
	end := strings.Index(workspaceScript, "const maxVoiceMinutes")
	script := workspaceScript[start:end] + `
const assert=require('node:assert/strict');
const view={};
const terminal=createTerminalHistory(view,{scrollToBottom(){},update(fn){fn()}});
const activity={recovered:true,earlier:1,messages:[{role:'user',text:'Original'},{role:'agent',text:'Current'}]};
terminal.receive('one','• Current','session',activity);
terminal.show(true);
assert.match(view.textContent,/You\nOriginal[\s\S]*Live terminal[^\n]*\n• Current$/);
assert.equal(view.textContent.split('Current').length,2);
terminal.receive('one','• Current','session');
assert.equal(view.textContent,'• Current');
terminal.receive('one','Other conversation','next');
assert.equal(view.textContent,'Other conversation');
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
