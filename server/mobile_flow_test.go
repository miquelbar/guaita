package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Run the product UI against a fictional transport with no agent access.
// Never print the DOM or the browser's diagnostics in public CI logs.
func TestMobileDecisionAndFollowUp(t *testing.T) {
	chrome := os.Getenv("GUAITA_TEST_BROWSER")
	if chrome == "" {
		t.Skip("set GUAITA_TEST_BROWSER to run the mobile browser test")
	}
	const transport = `<script>
 let socket, writes=[], release;
 window.WebSocket=class {constructor(){socket=this;this.readyState=1} close(){} send(){}};
 const state={pane_id:'demo',attachment_session:'sample',title:'Reading list',
    panes:[{pane_id:'demo',backend:'herdr',title:'Reading list',agent:'sample'}],
    activity:{session:'sample',messages:[{role:'user',id:'1',text:'Choose a theme.'},{role:'agent',id:'2',text:'Both themes are available.'}]},
    output:'Three tests passed',waiting:false};
 window.fetch=async (url,options={})=>{
   if(String(url).includes('/action')){
     writes.push(new URLSearchParams(options.body));
     if(writes.length===3)await new Promise(resolve=>release=resolve);
     return new Response('ok');
   }
   if(String(url).includes('/api/terminal'))return new Response(state.output);
   return Response.json(state);
 };
 </script>`
	const flow = `<script>
 window.addEventListener('load',async()=>{
   const delay=()=>new Promise(resolve=>setTimeout(resolve,150));
   const frame=async extra=>{socket.onmessage({data:JSON.stringify({...state,...extra})});await delay()};
   const button=label=>Array.from(document.querySelectorAll('button')).find(b=>b.offsetWidth&&b.textContent.includes(label));
   await frame({});
   await frame({waiting:true,agent_state:'blocked',prompt_type:'question',question_id:'demo-choice',
     interaction:{id:'demo-choice',input:'choice',state:'pending'},prompt_text:'Which theme?',
     prompt_options:[{key:'1',label:'Follow system'},{key:'2',label:'Always dark'}]});
   button('Follow system').click();
   await delay();
   if(writes.length!==1||writes[0].get('question_id')!=='demo-choice')return;
   await frame({agent_state:'done'});
   if(button('Follow system'))return;
   document.querySelector('#tabTerminal').click();
   await delay();
   if(!document.querySelector('#rawTerminalView').innerText.includes(state.output))return;
   document.querySelector('#tabChat').click();
   await delay();
   const draft=document.querySelector('#userInput');
   draft.value='Add a test for switching themes.';
   draft.dispatchEvent(new Event('input',{bubbles:true}));
   document.querySelector('#mobileInputForm .session-send').click();
   await delay();
   if(writes.length!==2||writes[1].get('question_id')||writes[1].get('action')!=='Add a test for switching themes.'||draft.value)return;
   const settings=document.querySelector('.permission-toggle');
   const tool=name=>document.querySelector('[data-tool="'+name+'"]');
   const body=()=>document.querySelector('.review-body');
   const action=text=>Array.from(body().querySelectorAll('button')).find(b=>b.textContent===text);
   const other={pane_id:'other',title:'Second',attachment_session:'other',activity:{session:'other',messages:[]},
     panes:[{pane_id:'other',agent:'sample',backend:'herdr'}]};
   await frame({panes:[...state.panes,
     {pane_id:'review',waiting:true,prompt_type:'terminal_review'},
     {pane_id:'ask',waiting:true,decision:'question'},
     {pane_id:'allow',waiting:true,decision:'permission'}]});
   const order=Array.from(document.querySelectorAll('.session-choice[data-state=waiting]'),b=>b.dataset.sessionId);
   if(order.join(',')!=='allow,ask,review')return;
   settings.click();
   tool('handoff').click();
   if(!body().querySelector('textarea').value.includes('Choose a theme.'))return;
   body().querySelector('textarea').value='Edited context';
   action('Keep in tab').click();
   await frame(other);
   if(body()||draft.value)return;
   draft.value='Keep this.';
   draft.dispatchEvent(new Event('input',{bubbles:true}));
   settings.click();
   tool('handoff').click();
   action('Add to draft').click();
   if(!draft.value.startsWith('Keep this.')||!draft.value.endsWith('Edited context')||draft.value.includes('Choose a theme.'))return;
   await delay();
   settings.click();
   tool('compare').click();
   // Keep pixel arithmetic deterministic under headless virtual time.
   window.createImageBitmap=async file=>{
     const bitmap=document.createElement('canvas');
     bitmap.width=bitmap.height=2;
     bitmap.getContext('2d').fillRect(0,0,Number(file.name[0]),1);
     bitmap.close=()=>{};
     return bitmap;
   };
   for(const [index,input] of [...body().querySelectorAll('input[type=file]')].entries()){
     const transfer=new DataTransfer();
     transfer.items.add(new File(['fixture'],index+'.png',{type:'image/png'}));
     input.files=transfer.files;
     input.dispatchEvent(new Event('change'));
   }
   for(let i=0;i<8 && body().querySelector('canvas').hidden;i++)await delay();
   if(!body().querySelector('output').textContent.startsWith('1 pixel'))return;
   action('Highlight changes').click();
   if(!body().querySelector('input[type=range]').hidden)return;
   await frame({});
   if(body()||writes.length!==2)return;
   const send=document.querySelector('#mobileInputForm .session-send');
   const type=text=>{draft.value=text;draft.dispatchEvent(new Event('input',{bubbles:true}))};
   type('First draft');
   send.click();
   if(!send.disabled||!draft.readOnly||!release)return;
   await frame(other);
   type('Second draft');
   if(send.disabled||draft.readOnly)return;
   send.click();
   await delay();
   if(writes.length!==4||writes[3].get('pane_id')!=='other'||draft.value)return;
   await frame({});
   if(!send.disabled||draft.value!=='First draft')return;
   release();
   await delay();
   if(draft.value||draft.readOnly||writes.length!==4)return;
   document.body.dataset.flow='passed';
 });
 </script>`
	html := strings.Replace(RenderMobileHTML(7), "<head>", "<head>"+transport, 1)
	html = strings.Replace(html, "</body>", flow+"</body>", 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self' data:; connect-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'")
		io.WriteString(w, html)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome, "--headless", "--disable-background-networking", "--no-first-run", "--user-data-dir="+t.TempDir(), "--window-size=390,800", "--virtual-time-budget=6000", "--dump-dom", srv.URL)
	out, err := cmd.Output()
	if err != nil || !strings.Contains(string(out), `data-flow="passed"`) {
		t.Fatalf("mobile decision, terminal check or follow-up failed (browser error %v)", err)
	}
}
