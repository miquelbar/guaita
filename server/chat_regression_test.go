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

func TestCapturedSpeechNeedsCorroboration(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	script := workspaceScript + `
const assert=require('node:assert/strict');
const user={role:'user',text:'Inspect the fixture.'}, agent={role:'agent',text:'Ready.'};
const activity={matched_text:{'user:Inspect the fixture.':user.text,'agent:Ready.':agent.text}, captured_times:{}};
assert.deepEqual(corroborateCapture([user,agent],{}).map(x=>x.role),['terminal','terminal']);
assert.deepEqual(corroborateCapture([user,agent],activity).map(x=>x.role),['user','agent']);
for(const item of [user,agent]){
 const extra={...item,text:item.text+'\n\nWhich fixture?'};
 assert.deepEqual(corroborateCapture([extra],activity).map(x=>[x.role,x.text]),[[item.role,item.text],['terminal','Which fixture?']]);
 assert.equal(corroborateCapture([{...item,text:item.text+' Changed.'}],activity)[0].role,'terminal');
}
assert.notEqual(composerKey('p','first',''),composerKey('p','second',''));
assert.notEqual(composerKey('p','first',''),composerKey('p','first','question'));
assert.notEqual(composerKey('p','first','one'),composerKey('p','first','two'));
assert.deepEqual(codexMessages('• Context compacted · 1m\n\n• Messages to be submitted after next tool call\n  ↳ A queued answer'),[]);
const old='› Inspect the fixture.\n\n• Ready.';
assert.deepEqual(codexActivityCapture(old+'\n\n› Next',old).map(x=>x.text),[user.text,agent.text,'Next']);
assert.deepEqual(codexActivityCapture(old,old+'\n\n› Next').map(x=>x.text),[user.text,agent.text,'Next']);
`
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
