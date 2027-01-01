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
 let socket, writes=[];
 window.WebSocket=class {constructor(){socket=this;this.readyState=1} close(){} send(){}};
 const state={pane_id:'demo',attachment_session:'sample',title:'Reading list',
    panes:[{pane_id:'demo',backend:'herdr',title:'Reading list',agent:'sample'}],
    activity:{session:'sample',messages:[{role:'user',id:'1',text:'Choose a theme.'},{role:'agent',id:'2',text:'Both themes are available.'}]},
    output:'Three tests passed',waiting:false};
 window.fetch=async (url,options={})=>{
   if(String(url).includes('/action')){
     writes.push(new URLSearchParams(options.body));return new Response('ok');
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
	cmd := exec.CommandContext(ctx, chrome, "--headless", "--disable-background-networking", "--no-first-run", "--user-data-dir="+t.TempDir(), "--window-size=390,800", "--virtual-time-budget=4500", "--dump-dom", srv.URL)
	out, err := cmd.Output()
	if err != nil || !strings.Contains(string(out), `data-flow="passed"`) {
		t.Fatal("mobile decision, terminal check or follow-up failed")
	}
}
