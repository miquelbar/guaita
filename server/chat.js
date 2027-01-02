function mountChat(choose,reportOperation){
    /* response.js */
    const host=document.getElementById('linkedChat');
    if(!host.shadowRoot){
        const template=host.querySelector('template');
        host.attachShadow({mode:'open'}).append(template.content);
    }
    const root=host.shadowRoot;
    const el=id=>root.getElementById(id)||document.getElementById(id);
    const available=el('available'),model=el('model'),draft=el('draft'),timeline=el('timeline');
    let choices=[],current=null,abort=null,page=null,version='',prior=[],online=false,waiting=false,managing=false;
    // Drafts follow the same provider and conversation across relinks.
    // Only the current grant can authorize a network request.
    const scope=c=>c?.source&&c.info.id?JSON.stringify([c.source,c.info.id]):c?.key;
    const sending=new Set(), uncertain=new Map();
    const storageKey=c=>c?.source&&c.info.id?'chat:'+scope(c):'';
    const isBusy=()=>managing||sending.has(scope(current));
    let questionOnly=false,extraQuestions=[],liveRequests=[];
    let forms=[];
    const responses=el('responses');
    const renderForms=responseForms(responses,el('receipt'),true);
    function syncForms(){
        renderForms(forms,online&&!isBusy(),scope(current));
        updateJump();
    }
    function updateJump(){
        const first=responses.firstElementChild;
        el('question').hidden=!first||first.getBoundingClientRect().top<timeline.getBoundingClientRect().bottom-40;
    }
    timeline.addEventListener('scroll',updateJump);
    el('question').onclick=()=>responses.scrollIntoView({block:'start'});
    const drafts=new Map(),reports=new Map(),selections=new Map();
    function preference(item){
        const key='guaita.model.'+item.key;
        let value=selections.get(key);
        if(value===undefined){
            try{value=sessionStorage.getItem(key)}catch{}
            selections.set(key,value||'');
        }
        return item.info.models?.includes(value)?value:'';
    }
    function chooseModel(value){
        if(!current || (value && !current.info.models?.includes(value)))return;
        const key='guaita.model.'+current.key;
        selections.set(key,value);
        try{
            if(value)sessionStorage.setItem(key,value);
            else sessionStorage.removeItem(key);
        }catch{}
        model.value=value;
        buttons();
    }
    function syncModel(select){
        if(select.dataset.key!==current.key){
            select.replaceChildren(...Array.from(model.options,o=>new Option(o.text,o.value)));
            select.dataset.key=current.key;
        }
        if(select.value!==model.value)select.value=model.value;
    }
    model.onchange=()=>chooseModel(model.value);
    const label=c=>c.source+' · '+(c.info.name || 'Conversation')+' · '+c.info.id.slice(-8);
    const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
    function buttons(){
        const busy=isBusy();
        syncForms();
        const features=current?.info.features||[];
        const connected=online&&!!page&&features.includes('send')&&(!page.turn||features.includes('steer'));
        draft.disabled=!current||busy;
        el('send').disabled=!connected||busy||waiting||!draft.value.trim();
        const label=uncertain.get(scope(current))===draft.value?'Retry':'Send';
        el('send').title=label;
        el('send').setAttribute('aria-label',label);
        el('send').querySelector?.('svg')?.toggleAttribute('hidden',label==='Retry');
        el('send').querySelector?.('span')?.toggleAttribute('hidden',label!=='Retry');
        model.disabled=model.options.length<2||busy;
        el('modelName').textContent=model.value||current?.info.model||'Default';
        model.title=(page?.turn?'Next turn':'Chat model')+' · '+el('modelName').textContent;
        if(available){
            el('remove').disabled=busy||!current;
            el('link').disabled=busy||!choices.length;
            el('refresh').disabled=busy;
        }
    }
    async function load(){
        const res=await fetch('/api/chats?discover=1',{cache:'no-store',signal:AbortSignal.timeout(45000)});
        if(!res.ok)throw Error();
        const data=await res.json();
        const chats=data.linked||[];
        choices=(data.available||[]).filter(c=>!chats.some(a=>a.source===c.source&&a.info.id===c.info.id));
        available.replaceChildren(...choices.map((c,i)=>new Option(label(c),i)));
        if(!choices.length)available.append(new Option('No other sessions',''));
        buttons();
        reportOperation(data.offline?.length?'Unavailable · '+data.offline.join(', '):'');
    }
    function select(chat,unavailable=false){
        if(!chat&&unavailable)el('empty').textContent='Conversation disconnected. Choose a session.';
        if(current?.key===chat?.key){
            const changed=current?.info.features?.join()!==chat?.info.features?.join();
            current=chat;
            if(changed)buttons();
            return;
        }
        abort?.abort();
        abort=new AbortController();
        current=chat;
        el('inbox').href=current?'/requests?chat='+current.key:'/requests';
        questionOnly=false;extraQuestions=[];liveRequests=[];forms=[];
        renderForms([],false);
        el('filter').hidden=true;el('filter').setAttribute('aria-pressed','false');
        version='';page=null;prior=[];online=false;waiting=false;
        el('rows').replaceChildren();el('older').hidden=true;el('question').hidden=true;
        el('empty').hidden=!!current;

        el('state').textContent='';
        if(current&&!drafts.has(scope(current))){
            const saved=tabDraft(storageKey(current));
            if(saved){
                drafts.set(scope(current),saved.text);
                if(saved.review){
                    uncertain.set(scope(current),saved.text);
                    reports.set(scope(current),'Delivery unconfirmed. Check history before retrying.');
                }
            }
        }
        el('receipt').textContent=reports.get(scope(current))||'';
        draft.placeholder='Message';
        draft.value=drafts.get(scope(current))||'';
        model.replaceChildren(new Option(current?.info.model?'Default · '+current.info.model:'Agent default',''),...(current?.info.models||[]).map(m=>new Option(m,m)));
        model.hidden=model.options.length<2;
        model.value=current?preference(current):'';
        buttons();
        if(current)watch(current,abort.signal);
    }
    el('filter').onclick=()=>{
        if(!page)return;
        questionOnly=!questionOnly;
        display();
        if(waiting)responses.scrollIntoView({block:'start'});
        else timeline.scrollTop=timeline.scrollHeight;
    };
    // Older pages may overlap a live revision. Keep the current row and
    // remove obsolete copies before deduplicating the rendered timeline.
    function beforePage(older, newer){
        const ids=new Set(newer.map(row=>row.id));
        return older.filter(row=>!ids.has(row.id));
    }
    function advanceHistory(prior,page,next){
        if(!page||!next.cursor)return [];
        const all=prior.concat(page.rows);
        const cut=all.findIndex(row=>row.id===next.rows[0]?.id);
        if(cut<0)return [];
        const kept=beforePage(all.slice(0,cut),next.rows);
        if(kept.length)next.cursor=page.cursor;
        return kept;
    }
    function display(){
        const bottom=timeline.scrollHeight-timeline.clientHeight-timeline.scrollTop<65;
        const ids=new Set();
        const fragment=document.createDocumentFragment();
        let count=forms.reduce((n,f)=>n+f.questions.length,0);
        const questions=new Map(extraQuestions.map(q=>[q.id,q]));
        for(const rowItem of [...prior,...page.rows,...extraQuestions]){
            const item=questions.get(rowItem.id)||rowItem;
            if(ids.has(item.id))continue;
            ids.add(item.id);
            const state=item.question_state;
            if(state&&forms.some(f=>f.id===item.request_id))continue;
            if(state)count+=item.question_count||1;
            if(questionOnly&&!state)continue;
            const row=document.createElement('article'),title=document.createElement('strong');
            const role=item.role==='agent'||item.role==='user'?item.role:'terminal';
            title.textContent=role==='agent'?'Agent':role==='user'?'You':'Terminal';
            row.className='conversation-message conversation-text '+role;
            title.className='conversation-meta';
            row.append(title,document.createTextNode(item.text));
            if(state){
                const canReply=state==='pending'&&liveRequests.includes(item.request_id);
                const status=state==='pending'&&!canReply?'unconfirmed':state;
                const labels={pending:'Pending reply',answered:'Answered',closed:'Closed · No reply confirmed',unconfirmed:'Reply unconfirmed'};
                row.dataset.question=status;
                title.textContent='Question · '+(labels[status]||labels.unconfirmed);
                if(item.question_count>1)title.textContent+=' · '+(item.answered_count||0)+'/'+item.question_count+' answered';
                if(canReply){
                    const link=document.createElement('a');
                    link.href='/requests?chat='+current.key+'#'+encodeURIComponent(item.request_id);
                    link.textContent='Answer this question';
                    row.append(link);
                }else if(status==='closed'&&!waiting&&current.info.features?.includes('send')){
                    const resume=document.createElement('button');
                    resume.textContent='Quote in new message';
                    resume.onclick=()=>{
                        if(isBusy()||waiting||!row.isConnected)return;
                        const quote=item.text.split('\n').map(line=>'> '+line).join('\n')+'\n';
                        if(!draft.value.startsWith(quote))draft.value=quote+draft.value;
                        draft.oninput();
                        if(questionOnly)el('filter').click();
                        el('receipt').textContent='Add your reply below. Send starts a new message.';
                        draft.focus();
                        draft.setSelectionRange(draft.value.length,draft.value.length);
                    };
                    row.append(resume);
                }
            }
            fragment.append(row);
        }
        el('filter').hidden=!count&&!questionOnly;
        el('filter').title=questionOnly?'All messages':'Questions ('+count+')';
        el('filter').setAttribute('aria-label',el('filter').title);
        el('filter').setAttribute('aria-pressed',String(questionOnly));
        el('rows').replaceChildren(fragment);
        el('older').hidden=!page.cursor;
        if(bottom&&!waiting)timeline.scrollTop=timeline.scrollHeight;
    }
    async function watch(chat,signal){
        while(!signal.aborted){
            try{
                const params=new URLSearchParams({after:version,base:page?.revision||''});
                const res=await fetch('/api/chats/'+chat.key+'?'+params,{signal:AbortSignal.any([signal,AbortSignal.timeout(19000)]),cache:'no-store'});
                if(signal.aborted)return;
                if([401,403,404,410].includes(res.status)){
                    online=false;page=null;prior=[];waiting=false;forms=[];el('filter').hidden=true;el('rows').replaceChildren();el('question').hidden=true;el('older').hidden=true;
                    el('empty').hidden=false;el('empty').textContent='Session closed. Choose a session.';buttons();return;
                }
                if(!res.ok)throw Error();
                if(res.status!==204){
                    const update=await res.json();
                    if(signal.aborted)return;
                    const prev=page?.rows||[];
                    const next=update.page;
                    next.rows=prev.slice(0,update.keep ?? 0).concat(next.rows||[]);
                    prior=advanceHistory(prior,page,next);
                    page=next;version=update.version;
                    const added=(update.forms||[]).some(f=>!forms.some(old=>old.id===f.id));
                    forms=update.forms||[];
                    liveRequests=update.requests||[];extraQuestions=update.questions||[];
                    waiting=forms.length>0;
                    const follow=timeline.scrollHeight-timeline.clientHeight-timeline.scrollTop<65;
                    syncForms();
                    display();
                    if(added&&follow)responses.scrollIntoView({block:'start'});
                    updateJump();
                }
                online=true;
                el('state').textContent=waiting?'Needs input':page?.turn?'Working':'Ready';
                draft.placeholder=waiting?'Draft while a question is pending':'Message';
                buttons();
            }catch{
                if(signal.aborted)return;
                online=false;version='';buttons();el('state').textContent='Reconnecting…';draft.placeholder='Reconnecting…';await delay(1400);
            }
        }
    }
    async function manage(link){
        const c=choices[available.value];
        if(isBusy()||!(link?c:current))return;
        const owned=(link?c:current).info.features?.includes('owned-worker');
        if(!link&&!confirm('Remove paired access to '+label(current)+'? '+(owned?'This stops the linked worker and may interrupt its turn.':'The agent will keep running.')))return;
        if(link&&!confirm((owned?'Start the configured ACP worker, load history and allow replies for ':'Share history and allow replies for ')+label(c)+'?'))return;
        managing=true;buttons();
        try{
            const body=new URLSearchParams(link?{source:c.source,id:c.info.id}:{key:current.key});
            const r=await fetch('/api/chats',{method:'POST',body,signal:AbortSignal.timeout(20000)});
            if(!r.ok)throw Error();
            if(link)choose((await r.json()).key);
            await load();
        }catch{reportOperation(owned?'Check the ACP profile, sign-in and session loading support.':'Could not change the link. Start a first turn in the client, then refresh.',true)}
        finally{managing=false;buttons()}
    }
    el('older').onclick=async()=>{
        const signal=abort.signal,button=el('older'),cursor=page.cursor,anchor=(prior[0]||page.rows[0])?.id;
        button.disabled=true;
        try{
            const r=await fetch('/api/chats/'+current.key+'?cursor='+encodeURIComponent(cursor),{signal});
            if(!r.ok)throw Error();
            const old=await r.json();
            if(signal.aborted)return;
            if(!page||page.cursor!==cursor||(prior[0]||page.rows[0])?.id!==anchor)return;
            const height=timeline.scrollHeight,top=timeline.scrollTop;
            prior=beforePage(old.rows||[],prior.concat(page.rows)).concat(prior);
            page.cursor=old.cursor;display();
            timeline.scrollTop=top+timeline.scrollHeight-height;
        }catch{if(!signal.aborted)el('receipt').textContent='Earlier history unavailable.'}
        finally{button.disabled=false}
    };
    draft.oninput=()=>{
        drafts.set(scope(current),draft.value);
        tabDraft(storageKey(current),{text:draft.value,review:uncertain.get(scope(current))===draft.value});
        buttons();
    };
    draft.onkeydown=e=>{if(e.key==='Enter'&&(e.ctrlKey||e.metaKey)){e.preventDefault();draft.form.requestSubmit()}};
    draft.form.onsubmit=async e=>{
        e.preventDefault();if(el('send').disabled)return;
        const chat=current,key=scope(chat);
        let result='Delivery unconfirmed. Check history before retrying.';
        if(uncertain.get(key)===draft.value&&e.submitter!==el('send'))return;
        uncertain.set(key,draft.value);
        tabDraft(storageKey(chat),{text:draft.value,review:true});
        sending.add(key);
        try{
            buttons();
            const nonce=Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('');
            const payload={text:draft.value,revision:page.revision,model:page.turn?'':model.value,nonce};
            const res=await fetch('/api/chats/'+chat.key,{method:'POST',body:JSON.stringify(payload),headers:{'Content-Type':'application/json'},signal:AbortSignal.timeout(20000)});
            if(res.ok){
                const ack=await res.json();
                result=ack.receipt?'Provider accepted · '+ack.receipt.slice(-8):'Submitted · awaiting confirmation in history';
                uncertain.delete(key);tabDraft(storageKey(chat),null);drafts.delete(key);if(scope(current)===key){draft.value=''}
            }else if(res.status===409)result='Conversation changed. Check the latest messages before sending.';
        }catch{}finally{
            sending.delete(key);
            reports.set(key,result);
            if(scope(current)===key)el('receipt').textContent=result;
            buttons();
        }
    };
    if(available){
        el('link').onclick=()=>manage(true);
        el('remove').onclick=()=>manage(false);
        const refresh=()=>load().catch(()=>reportOperation('Unable to refresh',true));
        el('refresh').onclick=refresh;
        el('setup').ontoggle=()=>{if(el('setup').open)refresh()};
    }
    buttons();
    function review(key) {
        if (!online || current?.key !== key || !page) return null;
        return {rows:page.rows, draft:!waiting && !isBusy() && current.info.features?.includes('send') ? draft : null};
    }
    return {select,chooseModel,syncModel,review,preference:item=>preference(item)||item.info.model};
}
