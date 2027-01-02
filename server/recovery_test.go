package server

import (
	"os/exec"
	"strings"
	"testing"
)

func runRecoveryScript(t *testing.T, script string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader("const assert=require('node:assert/strict');\n" + script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestReloadDraftScopeAndUnconfirmedAttempt(t *testing.T) {
	start := strings.Index(workspaceScript, "function saveDraft(")
	end := strings.Index(workspaceScript[start:], "let captureMissing")
	runRecoveryScript(t, draftScript+workspaceScript[start:start+end]+`
const rows=new Map(),sessionStorage={getItem:k=>rows.get(k),setItem:(k,v)=>rows.set(k,v)};
const drafts=new Map(), draftsToReview=new Map();
const key='["p","s",""]', other='["p","replacement",""]';
const reload=k=>{drafts.clear();draftsToReview.clear();restoreDraft(k)};
for(const k of ['["p","",""]','["p","s","answer"]']){
 drafts.set(k,{text:'private'});saveDraft(k);reload(k);
 assert.equal(drafts.size,0);
}
drafts.set(key,{text:'example',questionID:''});saveDraft(key);
reload(other);assert.equal(drafts.size,0);
reload(key);assert.equal(drafts.get(key).text,'example');assert.equal(draftsToReview.size,0);
const at=new Date();
saveDraft(key,at);reload(key);
assert.equal(draftsToReview.get(key).at.getTime(),at.getTime());
assert.equal(draftsToReview.get(key).draft,drafts.get(key));
draftsToReview.get(key).pending=true;
drafts.delete(key);saveDraft(key);reload(key);
assert.equal(drafts.size,0);
assert.equal(draftsToReview.get(key).draft.text,'example');
draftsToReview.clear();saveDraft(key);reload(key);
assert.equal(drafts.size+draftsToReview.size,0);
tabDraft('chat:a',{text:'example'});
Date.now=()=>at.getTime()+3601000;
assert.equal(tabDraft('chat:a'),undefined);
sessionStorage.getItem=()=>{throw Error('disabled')};
assert.doesNotThrow(()=>saveDraft(key));
`)
}

func TestMobileTransportSurvivesSleepAndLateEvents(t *testing.T) {
	page := RenderMobileHTML(7)
	start := strings.Index(page, "function renderSnapshot(data, usingFallback)")
	end := strings.Index(page[start:], "document.addEventListener('click'")
	runRecoveryScript(t, `
const events={},timers=new Map(),frames=[],polls=[],sockets=[];
let ws,reconnectInterval=1000,now=100000,pulses=0;
const alertedPrompts=new Set();
Date.now=()=>now;
const setTimeout=(fn,ms)=>{const job={fn,ms};timers.set(job,ms);return job};
const clearTimeout=id=>timers.delete(id);
const window={addEventListener:(k,fn)=>events[k]=fn},document={...window,visibilityState:'visible'};
const navigator={onLine:true,vibrate:()=>pulses++};
const location={protocol:'https:',host:'localhost'},viewURL=x=>x;
const workspace={update:d=>frames.push(d.interaction.id),disconnect(){}};
const terminal={receive(){}},activity={updateQuestion(){},disconnect(){}},chatTracker={update(){}};
const updateMobileStateUI=()=>{},setSessionState=()=>{},connStatus={};
class WebSocket{
 static OPEN=1;static CONNECTING=0;
 constructor(){sockets.push(this);this.readyState=1}
 close(){this.readyState=3}
}
const fetch=()=>new Promise(resolve=>polls.push(resolve));
const frame=(id,state='pending')=>({waiting:true,pane_id:'p',interaction:{id,state}});
const push=(s,id,state)=>s.onmessage({data:JSON.stringify(frame(id,state))});
const flush=()=>new Promise(resolve=>setImmediate(resolve));
`+page[start:start+end]+`
(async()=>{
 connect();
 assert([...timers.values()].some(ms=>ms>12000));
 push(ws,'first');push(ws,'first');push(ws,'second');push(ws,'sent','sending');
 assert.equal(pulses,2);
 for(let i=0;i<100;i++){
   now+=60000;
   const retired=ws;
   navigator.onLine=false;events.offline();
   assert.equal(ws,null);
   navigator.onLine=true;events.online();
   const current=ws;
   retired.onclose();push(retired,'obsolete');
   push(current,'second');
   polls.shift()({ok:true,json:async()=>frame('obsolete')});
   await flush();
   assert.equal(ws,current);
   assert.equal(frames.at(-1),'second');
   assert.equal(pulses,2);
 }
 const stalled=ws;
 const watchdog=[...timers.keys()].at(-1);
 assert.equal(watchdog.ms,15000);
 watchdog.fn();
 assert.equal(ws,null);
 assert.equal(stalled.readyState,3);
 assert.equal(reconnectTimer.ms,1000);
 reconnectTimer.fn();
 assert.notEqual(ws,stalled);
 polls.shift()({ok:true,json:async()=>frame('second')});
 await flush();
 events.pageshow({persisted:true});
 const stale=ws;events.visibilitychange();
 polls.shift()({status:401});await flush();
 assert(!sessionExpired);
 stale.onclose();
 polls.shift()({status:401});await flush();
 assert(sessionExpired);
 const count=sockets.length;
 events.online();events.visibilitychange();connect();
 assert.equal(sockets.length,count);
})().catch(err=>{console.error(err);process.exitCode=1});
`)
}
