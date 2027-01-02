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
terminal.receive('one','','next');
assert.equal(view.textContent,'');
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestLinkedHistoryRevisionAndOverlap(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	helpers := chatJS[strings.Index(chatJS, "function beforePage("):strings.Index(chatJS, "function display(")]
	handler := chatJS[strings.Index(chatJS, "el('older').onclick="):strings.Index(chatJS, "draft.oninput=")]
	script := helpers + `
const assert=require('node:assert/strict');
const rows=(...ids)=>ids.map(id=>({id,role:'user'}));
const current={key:'session'},timeline={scrollHeight:10,scrollTop:0},abort=new AbortController();
const button={},el=()=>button,display=()=>{};
let resolve,fetch=()=>new Promise(done=>resolve=done);
let page={rows:rows(3,4),cursor:'3'},prior=[];
function update(next){
    prior=advanceHistory(prior,page,next);
    page=next;
}
async function respond(request,old){
    resolve({ok:true,json:async()=>old});
    await request;
}
` + handler + `
(async()=>{
    const first=button.onclick();
    update({rows:rows(4,5),cursor:'4'});
    await respond(first,{rows:[...rows(1,2),{id:3,role:'agent'}],cursor:'1'});
    assert.deepEqual([...prior,...page.rows],rows(1,2,3,4,5));
    update({rows:rows(2,3,4,5),cursor:'2'});
    assert.deepEqual(prior,rows(1));
    const slow=button.onclick();
    update({rows:rows(8,9),cursor:'8'});
    await respond(slow,{rows:rows(0),cursor:''});
    assert.deepEqual(prior,[]);
    assert.equal(page.cursor,'8');
    assert.equal(button.disabled,false);
    update({rows:rows(9),cursor:''});
    assert.deepEqual([...prior,...page.rows],rows(9));
})().catch(err=>{console.error(err);process.exitCode=1});
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestResponseDraftScopeAndReplay(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	script := responseJS + `
const assert=require('node:assert/strict');
const document={createElement(tag){return {tag,style:{},value:'',checked:false,children:[],
 append(...nodes){this.children.push(...nodes)},remove(){this.removed=true},
 setAttribute(){},addEventListener(){},replaceChildren(){}}}};
const list=document.createElement('section');
list.getRootNode=()=>({getElementById:()=>({content:{cloneNode(){return document.createElement('svg')}}})});
const render=responseForms(list,{},true);
const find=(tag,node=list.children.at(-1))=>node.tag===tag?node:node.children.map(n=>find(tag,n)).find(Boolean);
const req={id:'one',source:'fixture',session:'session',state:'pending',
 questions:[{id:'q',text:'Choose a month',custom:true,multiple:true,options:[{label:'May',value:'may'}]}]};
render([req],true,'a');
find('textarea').value='June';
find('input').checked=true;
render([],false);
render([req],true,'b');
assert.equal(find('textarea').value,'');
assert.equal(find('input').checked,false);
render([],false);
render([req],true,'a');
assert.equal(find('textarea').value,'June');
assert.equal(find('input').checked,true);
render([{...req,state:'disconnected'}],false,'a');
render([],false,'a');
render([req],true,'a');
assert.equal(find('textarea').value,'June');
render([{...req,questions:[{...req.questions[0],text:'Choose a year'}]}],true,'a');
assert.equal(find('textarea').value,'');
assert.equal(find('input').checked,false);
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestLinkedTranscriptKeepsTerminalRole(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	script := chatJS[strings.Index(chatJS, "function display("):strings.Index(chatJS, "async function watch(")] + `
const assert=require('node:assert/strict');
const timeline={},forms=[],prior=[],extraQuestions=[],waiting=false,questionOnly=false;
const page={rows:['terminal','agent','user'].map(role=>({id:role,role,text:'sample'}))};
const fragment={children:[],append(row){this.children.push(row)}};
const document={createDocumentFragment:()=>fragment,createElement:()=>({append(title){this.title=title.textContent}}),createTextNode:()=>({})};
const el=()=>({setAttribute(){},replaceChildren(){}});
display();
assert.deepEqual(fragment.children.map(row=>[row.title,row.className.split(' ').pop()]),[['Terminal','terminal'],['Agent','agent'],['You','user']]);
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestLinkedSendAndReconnectAreScopedToActiveChat(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	script := draftScript + chatJS + `
const assert=require("node:assert/strict");
const pending=[],elements=new Map();
const fetch=(url,options)=>new Promise(resolve=>pending.push({url,resolve}));
const flush=()=>new Promise(resolve=>setImmediate(resolve));
const setTimeout=fn=>setImmediate(fn);
const responseForms=()=>()=>{};
let crypto=require('node:crypto').webcrypto;
function Option(text,value){this.text=text;this.value=value}
function el(id){
    if(id==='available')return null;
    if(!elements.has(id))elements.set(id,{options:[],form:{},value:'',addEventListener(){},setAttribute(){},replaceChildren(...args){this.options=args}});
    return elements.get(id);
}
const document={getElementById:()=>({shadowRoot:{getElementById:el}}),createDocumentFragment:()=>({})};
const app=mountChat(()=>{},()=>{});
const select=key=>app.select({key,info:{features:['send']}});
async function live(key){
    const read=pending.shift();
    assert(read.url.startsWith('/api/chats/'+key+'?'));
    read.resolve({ok:true,status:200,json:async()=>({page:{revision:'one',rows:[]},version:'v'})});
    await flush();
}
(async()=>{
    select('a');await live('a');
    el('draft').value='sample';el('draft').oninput();
    const sending=el('draft').form.onsubmit({preventDefault(){}});
    const post=pending.pop();
    assert.equal(post.url,'/api/chats/a');
    const old=pending.shift();
    select('b');await live('b');
    assert.equal(el('draft').disabled,false);
    el('draft').value='next';el('draft').oninput();
    old.resolve({status:410});
    post.resolve({ok:true,json:async()=>({receipt:'sent'})});
    await sending;await flush();
    assert.equal(el('draft').value,'next');
    assert.equal(el('receipt').textContent,'');
    pending.shift().resolve({ok:false,status:503});
    await flush();await flush();
    assert.equal(el('send').disabled,true);
    pending.shift().resolve({ok:true,status:204});
    await flush();
    assert.equal(el('state').textContent,'Ready');
    assert.equal(el('send').disabled,false);
    app.select({key:'b',info:{features:['history']}});
    assert.equal(el('send').disabled,true);
    select('b');
    assert.equal(el('send').disabled,false);
    const relink=(key,source,id)=>app.select({key,source,info:{id,features:['send']}});
    relink('one','demo','thread');
    el('draft').value='keep';el('draft').oninput();
    relink('two','other','thread');
    assert.equal(el('draft').value,'');
    relink('three','demo','different');
    assert.equal(el('draft').value,'');
    relink('four','demo','thread');
    assert.equal(el('draft').value,'keep');
    pending.splice(0,pending.length-1);
    await live('four');
    el('draft').value='next';el('draft').oninput();
    crypto={getRandomValues(){throw Error('unavailable')}};
    await el('draft').form.onsubmit({preventDefault(){}});
    assert.equal(el('draft').disabled,false);
    assert.equal(el('draft').value,'next');
    assert.equal(el('send').disabled,false);
})().catch(err=>{console.error(err);process.exitCode=1});
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestHistoryComposerKeepsDraftOnConflict(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	start := strings.Index(workspaceScript, "const inFlight = new Map();")
	end := strings.Index(workspaceScript[start:], "clearButton.addEventListener(")
	script := draftScript + workspaceScript[start:start+end] + `
const assert=require('node:assert/strict');
const crypto=require('node:crypto').webcrypto;
const active='pane',draftKey='["pane","live",""]',sessionID='live';
let terminalRevision='revision',transcriptID='history',deferred=null,delivery=null;
const draftsToReview=new Map(),drafts=new Map([[draftKey,{text:'Example',questionID:''}]]),attachments={ready:()=>false};
const dictation={active:()=>false},draftContextChanged=()=>false,needsReview=()=>false;
const activeQuestion='',connected=true,pendingSelection=null,changingSessions=false,confirmsSubmission=false;
let terminal=false;
const report=()=>{},showDraft=()=>{},updateSendButton=()=>{},viewURL=x=>x;
const shell={classList:{contains:()=>terminal}},linked=null,latestMessages=[];
const writes=[];
const fetch=async (url,{body})=>{
 writes.push({url,body});
 return {status:409,ok:false};
};
(async()=>{
 await send('Example',true);
 await send('Example',true);
 assert.equal(writes.length,0);
 transcriptID='other'; resumeDeferred();
 assert.equal(deferred,null);
 assert.equal(writes.length,0);
 await send('Example',true);
 deferred.until=0;
 resumeDeferred();
 assert.equal(writes.length,0);
 await send('Example',true);
 terminalRevision='';
 resumeDeferred();resumeDeferred();
 await Promise.resolve();
 assert.equal(writes.length,1);
 assert.equal(writes[0].body.get('session_id'),'live');
 assert.equal(writes[0].body.has('terminal_revision'),false);
 terminalRevision='revision';
 delivery={key:'exact',revision:'new'};
 await send('Example',true);
 assert.equal(writes.length,2);
 assert.equal(writes[1].url,'/api/chats/exact');
 assert.equal(JSON.parse(writes[1].body).revision,'new');
 assert.equal(JSON.parse(writes[1].body).text,'Example');
 terminal=true;
 await send('Example',true);
 assert.equal(writes.length,3);
 assert.equal(writes[2].body.get('terminal_revision'),'revision');
 terminal=false;
 terminalRevision='';
 await send('Example',true);
 assert.equal(writes.length,4);
 assert.equal(writes[3].url,'/api/chats/exact');
 assert.equal(JSON.parse(writes[3].body).revision,'new');
 assert.equal(deferred,null);
 assert.equal(drafts.get(draftKey).text,'Example');
 assert.equal(inFlight.size,0);
})().catch(err=>{console.error(err);process.exitCode=1});
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestComposerRecoversFromStalledSendWithoutAutomaticReplay(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	part := func(from, to string) string {
		start := strings.Index(workspaceScript, from)
		return workspaceScript[start : start+strings.Index(workspaceScript[start:], to)]
	}
	script := draftScript + `
let submit;
const form={addEventListener:(_,fn)=>submit=fn};
` + part("function needsReview(", "function confirmReviewedDraft(") +
		part("function updateSendButton()", "function setOpen(") +
		part("const inFlight = new Map();", "clearButton.addEventListener(") +
		part("form.addEventListener('submit', event => {\n            event.preventDefault();\n            if (deferred)", "input.addEventListener('keydown',") + `
const assert=require('node:assert/strict');
let active='pane',draftKey='["pane","live",""]',sessionID='live',fileSession='',transcriptID='history';
const drafts=new Map([[draftKey,{text:'Example',questionID:''}]]),draftsToReview=new Map();
const input={value:'Example'},sendButton={},clearButton={},restoreButton={},settingsButton={};
const list={querySelectorAll:()=>[]},launchModel={},launchMode={},agent={},createButton={},herdrAvailable=false;
const dictation={active:()=>false,update:()=>false},attachments={ready:()=>false,update(){}};
const activeQuestion='',connected=true,pendingSelection=null,changingSessions=false,confirmsSubmission=false;
let deferred=null,delivery=null,terminalRevision='';
const report=()=>{},showDraft=()=>{},viewURL=x=>x,draftContextChanged=()=>false,onSend=()=>{},onSuccess=null;
const shell={classList:{contains:()=>false}},linked=null,latestMessages=[],reviewSubmission='unconfirmed';
let calls=0;
const click=()=>submit({preventDefault(){},submitter:sendButton});
const AbortSignal={timeout(ms){assert.equal(ms,20000);return globalThis.AbortSignal.timeout(5)}};
let release;
const fetch=async (url,{signal,body})=>{
 calls++;
 assert.match(body.get('nonce'),/^[0-9a-f]{32}$/);
 assert.equal(body.get('history_session'),'history');
 if(calls===4)return new Promise(resolve=>release=()=>resolve({status:200,ok:true}));
 if(calls===5)assert.equal(body.get('pane_id'),'second');
 if(calls===1)return new Promise((resolve,reject)=>signal.addEventListener('abort',()=>reject(signal.reason)));
 return calls===2?{status:504,ok:false}:{status:200,ok:true};
};
const guard=setTimeout(()=>process.exit(1),2000);
(async()=>{
 const first=click();
 assert.equal(sendButton.disabled,true);
 await first;
 assert.equal(input.readOnly,false);
 assert.equal(sendButton.disabled,false);
 assert.equal(sendButton.textContent,'Retry');
 assert.equal(drafts.get(draftKey).text,'Example');
 await submit({preventDefault(){}});
 assert.equal(calls,1);
 await click();
 assert.equal(sendButton.textContent,'Retry');
 await click();
 assert.equal(calls,3);
 assert.equal(draftsToReview.size,0);
 assert.equal(drafts.size,0);
 drafts.set(draftKey,{text:'Example',questionID:''});
 terminalRevision='changed';
 await click();
 assert.equal(sendButton.textContent,'Cancel');
 assert.equal(sendButton.disabled,false);
 await click();
 assert.equal(deferred,null);
 assert.equal(sendButton.textContent,'Send');
 terminalRevision='';
 resumeDeferred();
 assert.equal(calls,3);
 assert.equal(drafts.size,1);
 captureMissing=true;
 updateSendButton();
 assert.equal(sendButton.disabled,true);
 await click();
 assert.equal(calls,3);
 assert.equal(drafts.get(draftKey).text,'Example');
 captureMissing=false;
 updateSendButton();
 const pending=click();
 assert.equal(input.readOnly,true);
 active='second'; draftKey='["second","live",""]';
 drafts.set(draftKey,{text:'Second',questionID:''});
 input.value='Second';
 updateSendButton();
 assert.equal(sendButton.disabled,false);
 assert.equal(input.readOnly,false);
 await click();
 assert.equal(drafts.has(draftKey),false);
 active='pane';draftKey='["pane","live",""]';
 updateSendButton();
 assert.equal(sendButton.disabled,true);
 assert.equal(drafts.get(draftKey).text,'Example');
 release();
 await pending;
 assert.equal(input.readOnly,false);
 assert.equal(calls,5);
 assert.equal(inFlight.size,0);
 clearTimeout(guard);
})().catch(err=>{console.error(err);process.exit(1)});
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestSessionNavigationAndTimeout(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	part := func(a, b string) string {
		start := strings.Index(workspaceScript, a)
		return workspaceScript[start : start+strings.Index(workspaceScript[start:], b)]
	}
	script := part("function sessionRows(", "function finishSelection(") + part("async function changeSessions(", "createForm.addEventListener(") + `
const assert=require('node:assert/strict');
const active='p',panes=[{pane_id:active,title:'Same'}],chat={preference:()=>''},describe=()=>['idle','Idle'];
const link={source:'demo',key:'first',info:{name:'Same',id:'thread'}};
let chats=[link],delivery=null;
assert.equal(sessionRows(panes).length,3);
delivery={key:'first'};
assert.equal(sessionRows(panes).length,2);
assert.equal(sessionRows(panes)[1].history,'first');
delivery=null;
chats=[{...link,history_pane:'p'},{...link,key:'second'}];
assert.equal(sessionRows(panes).length,3);
assert.equal(sessionRows(panes)[2].chat,'second');
function node(){return {dataset:{},children:[],appendChild(child){this.children.push(child)},setAttribute(){}}}
const document={createElement:node,createDocumentFragment:node};
const list={replaceChildren(fragment){this.children=fragment.children}};
const selected='p',chosen='';
let listSignature='';
renderList(panes);
assert.equal(list.children.length,3);
assert.equal(list.children[1].children[1].dataset.chatKey,'first');
chats=[];
renderList([]);
assert.equal(list.children.at(-1).className,'session-empty');
const connected=true,pendingSelection=null,viewURL=x=>x,cancelDeferred=()=>{},reportOperation=()=>{};
let changingSessions=false,disabled=false;
const updateSendButton=()=>disabled=changingSessions;
let deadline;
const AbortSignal={timeout:ms=>{deadline=ms;return globalThis.AbortSignal.abort(new DOMException('timeout','TimeoutError'))}};
const fetch=async (url,{signal})=>signal.throwIfAborted();
(async()=>{
 for(const op of ['create','close']){
 const job=changeSessions(op,{});
 assert.equal(disabled,true);
 await job;
 assert.equal(deadline,20000);
 assert.equal(disabled,false);
 }
})().catch(err=>{console.error(err);process.exitCode=1});
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestReviewLabelsSeparateDeliveryFromManualInput(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	start := strings.Index(workspaceScript, "function captureUnavailable(")
	end := strings.Index(workspaceScript, "const conversationClock")
	script := workspaceScript[start:end] + `
const assert=require('node:assert/strict');
const data={pane_id:'first',panes:[{pane_id:'first'},{pane_id:'other',capture_missing:true}]};
assert.equal(captureUnavailable(data),false);
data.panes[0].capture_missing=true;
assert.equal(captureUnavailable(data),true);
assert.equal(reviewLabel(data),'Review in Terminal');
for(const state of ['sending','advanced','unconfirmed']){
 data.interaction={state};
 assert.notEqual(reviewLabel(data),'Review in Terminal');
 assert.notEqual(activeQuestionText(data),'This session needs your input.');
}
data.native_request=true;
assert.equal(reviewLabel(data),'Answer in Requests');
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}
