// Session tools never dispatch messages. Only the normal composer can send
// a reviewed draft, using its current provider and revision.
function mountReview(settings, context) {
    const tools = settings.querySelector('.review-tools');
    const handoff = tools.querySelector('[data-tool=handoff]');
    let saved, active;

    function clear() {
        saved = null;
        handoff.removeAttribute('data-ready');
        handoff.replaceChildren(icon,'Handoff');
    }
    const icon = handoff.querySelector('svg');
    function close() {
        if (!active) return;
        const {dialog, controller} = active;
        active = null;
        controller.abort();
        dialog.close();
        dialog.remove();
    }
    function sync() {
        if (active && (active.target !== context().target || !settings.open)) close();
    }
    settings.addEventListener('close', () => { if (!settings.open) close(); });
    window.addEventListener('pagehide', () => { close(); clear(); });
    tools.addEventListener('click', event => {
        const tool = event.target.closest('[data-tool]')?.dataset.tool;
        if (!tool || !settings.open) return;
        close();
        const source = context();
        const dialog = document.createElement('dialog');
        dialog.className = 'permission-dialog';
        const controller = new AbortController();
        const signal = controller.signal;
        active = {dialog, controller, target:source.target};
        const header = settings.querySelector('.permission-head').cloneNode(true);
        const title = header.querySelector('h2');
        title.id = 'review-title';
        dialog.setAttribute('aria-labelledby',title.id);
        title.textContent = {compare:'Compare screenshots', replay:'Reproduce a bug', handoff:'Hand off a task'}[tool];
        const back = header.querySelector('button');
        back.setAttribute('aria-label','Close tool');
        back.onclick = close;
        dialog.addEventListener('cancel', e => { e.preventDefault(); close(); });
        const body = document.createElement('div');
        body.className = 'review-body';
        const status = document.createElement('output');
        dialog.append(header,body);
        document.body.append(dialog);

        function node(tag,text='',parent=body) {
            const item = document.createElement(tag);
            item.textContent = text;
            parent.append(item);
            return item;
        }
        function actions() {
            const row = node('div');
            row.className = 'permission-actions';
            return row;
        }
        function button(row,label,fn,primary=false) {
            const b = node('button',label,row);
            b.type = 'button';
            if (primary) b.className = 'primary';
            b.onclick = fn;
            return b;
        }
        function picker(row,label,accept,load) {
            const input = node('input');
            input.type = 'file';
            input.accept = accept;
            input.hidden = true;
            const b = button(row,label,()=>input.click());
            input.onchange = () => {
                const f = input.files[0];
                input.value = '';
                if (f && !signal.aborted) load(f);
            };
            return b;
        }
        function note(text,error=false) {
            status.textContent = text;
            status.toggleAttribute('data-error',error);
        }
        function insert(text,file) {
            const now = context();
            if (signal.aborted || source.target !== now.target || !settings.open) return false;
            if (!now.draft || now.draft.disabled || now.draft.readOnly) {
                note('Wait for a writable conversation and resolve any pending question.',true);
                return false;
            }
            const value = [now.draft.value,text.trim()].filter(Boolean).join('\n\n');
            if (!text.trim() || (now.draft.maxLength>0 && value.length>now.draft.maxLength) || new TextEncoder().encode(value).length>120*1024) {
                note('Enter a shorter, nonempty draft.',true);
                return false;
            }
            if (file && !now.attach?.([file])) {
                note('Use an attachment-enabled terminal with no files selected.',true);
                return false;
            }
            now.draft.value = value;
            now.draft.dispatchEvent(new Event('input',{bubbles:true}));
            close();
            settings.close();
            now.focus();
            now.draft.focus();
            return true;
        }

        if (tool === 'handoff') {
            const transfer = saved && saved.source !== source.target;
            node('p',transfer ? 'Review what will be added to the draft in '+source.name+'.' :
                'Edit the context before switching sessions. Remove private details. Only this tab keeps the text.');
            const editor = node('textarea','',node('label',transfer ? 'Incoming context' : 'Task context'));
            editor.rows = 9;
            editor.maxLength = 12000;
            if (saved) editor.value = saved.text;
            else {
                const rows = (source.rows || []).filter(r=>['user','agent'].includes(r.role) && r.text?.trim());
                let start=rows.length-1;
                while (start>=0 && rows[start].role!=='user') start--;
                const recent = start<0 ? [] : rows.slice(start);
                // Never copy attachment retrieval commands or tool payloads.
                const excerpt = recent.filter(r=>!r.text.includes('Local attachments available once') &&
                    !r.text.includes('--unix-socket') && !r.text.includes('<send_user_message_question_reply>')).map(r=>
                    (r.role==='user'?'Request':'Reply')+'\n'+r.text.trim()).join('\n\n');
                if (excerpt.length<=editor.maxLength) editor.value = excerpt;
                else note('This turn is too long. Enter a short summary instead.',true);
            }
            editor.placeholder = 'Goal, progress and next step';
            const row = actions();
            if (saved) button(row,'Discard',()=>{clear();close()});
            button(row,transfer?'Add to draft':'Keep in tab',()=>{
                if (signal.aborted || source.target!==context().target) return;
                if (!editor.value.trim()) return note('Add some context first.',true);
                if (transfer) {
                    if (insert('Previous conversation for reference only\n\n'+editor.value)) clear();
                    return;
                }
                saved = {source:source.target,text:editor.value.trim()};
                handoff.setAttribute('data-ready','');
                handoff.replaceChildren(icon,'Resume');
                note('Saved in this tab. Choose another session, then open Session settings → Resume.');
            },true);
        }
        const ui = {node,actions,button,picker,note,insert,signal};
        if (tool === 'compare') compareScreens(ui,source.files);
        if (tool === 'replay') replayReport(ui,source);
        body.append(status);
        dialog.showModal();
    });
    return {sync};
}

function compareScreens({node,actions,button,picker,note,signal,insert},files) {
    node('p','Pick two screenshots of the same size. Comparison runs in this tab.');
    const row = actions();
    const canvas = node('canvas');
    canvas.hidden = true;
    canvas.setAttribute('aria-label','Before on the left, after on the right');
    const slider = node('input');
    slider.type = 'range';
    slider.value = 50;
    slider.setAttribute('aria-label','Before and after split');
    slider.hidden = true;
    const toggle = button(actions(),'Highlight changes',()=>{highlight=!highlight;draw()});
    toggle.hidden = true;
    const images = [], versions = [0,0];
    let highlight = false, mask;
    const ctx = canvas.getContext('2d',{willReadFrequently:true});
    function draw() {
        const x = Math.round(canvas.width*slider.value/100);
        ctx.clearRect(0,0,canvas.width,canvas.height);
        ctx.drawImage(images[1],0,0);
        if (highlight) ctx.drawImage(mask,0,0);
        else if (x>0) {
            ctx.clearRect(0,0,x,canvas.height);
            ctx.drawImage(images[0],0,0,x,canvas.height,0,0,x,canvas.height);
            ctx.fillStyle = '#38bdf8';
            ctx.fillRect(x,0,Math.ceil(canvas.width/200),canvas.height);
        }
        slider.hidden = highlight;
        toggle.textContent = highlight?'Show split':'Highlight changes';
    }
    slider.oninput = draw;
    function compare() {
        if (!images[0] || !images[1]) return;
        const {width:w,height:h} = images[0];
        if (w!==images[1].width || h!==images[1].height)
            return note('Dimensions differ. Pick two captures of the same viewport.',true);
        canvas.width = w;
        canvas.height = h;
        const pixels = images.map(image=>{
            ctx.clearRect(0,0,w,h);
            ctx.drawImage(image,0,0);
            return ctx.getImageData(0,0,w,h).data;
        });
        mask = document.createElement('canvas');
        mask.width=w;mask.height=h;
        const layer=mask.getContext('2d');
        const diff=layer.createImageData(w,h);
        let count=0;
        for(let i=0;i<pixels[0].length;i+=4) {
            if(pixels[0][i]===pixels[1][i] && pixels[0][i+1]===pixels[1][i+1] &&
               pixels[0][i+2]===pixels[1][i+2] && pixels[0][i+3]===pixels[1][i+3])continue;
            count++;
            diff.data[i]=255;diff.data[i+1]=68;diff.data[i+2]=108;diff.data[i+3]=190;
        }
        layer.putImageData(diff,0,0);
        note(count.toLocaleString()+(count===1?' pixel':' pixels')+' changed · '+w+' × '+h);
        request.hidden = true;
        canvas.hidden = toggle.hidden = false;
        highlight=false;
        draw();
    }
    signal.addEventListener('abort',()=>images.forEach(image=>image?.close()));
    async function load(index,value) {
        const version = ++versions[index];
        images[index]?.close();
        images[index]=null;
        canvas.hidden = slider.hidden = toggle.hidden = true;
        request.hidden=false;
        mask=null;
        if (!value) return note('Choose both screenshots.');
        note('Reading screenshot…');
        try {
            if (value.size>16*1024*1024) throw Error();
            let blob=value;
            if (value.id) {
                const res=await fetch(viewURL('/api/activity/file/'+value.id),{signal,cache:'no-store'});
                if (!res.ok) throw Error();
                blob=await res.blob();
            }
            if (!/^image\/(png|jpeg|webp)$/.test(blob.type)||blob.size>16*1024*1024)throw Error();
            const bitmap=await createImageBitmap(blob);
            if(signal.aborted||version!==versions[index])return bitmap.close();
            if(bitmap.width*bitmap.height>5000000){bitmap.close();throw Error()}
            images[index]=bitmap;
            note('Choose the other screenshot.');
            compare();
        } catch {
            if (!signal.aborted && version===versions[index]) note('Use an available PNG, JPEG or WebP up to 5 MP and 16 MiB.',true);
        }
    }
    const request = button(actions(),'Draft screenshot request',()=>insert(
        'Capture before.png and after.png for this change at the same viewport and scale, using fictional data. Keep unrelated windows and private information out of frame. Link both files in your reply. Explain what you verified and what remains uncertain.'
    ));
    const options = Object.values(files||{}).filter(f=>/^image\/(png|jpeg|webp)$/.test(f.type));
    for (const [i,label] of ['Before','After'].entries()) {
        const choose = picker(row,label,'image/png,image/jpeg,image/webp',f=>{
            if(select)select.value='';
            choose.textContent=label+' ✓';
            load(i,f);
        });
        let select;
        if (!options.length) continue;
        select=node('select','',node('label',label+' from this session'));
        select.add(new Option('Choose a file',''));
        options.forEach(f=>select.add(new Option(f.name,f.id)));
        select.onchange=()=>{choose.textContent=label;load(i,options.find(f=>f.id===select.value))};
        const named=options.filter(f=>f.name.toLowerCase().replace(/\.[^.]+$/, '')===label.toLowerCase());
        if(named.length===1){select.value=named[0].id;select.onchange()}
    }
}

// Decode on the phone. The original video and audio never enter the upload.
function replayReport({node,actions,button,picker,note,insert,signal},source) {
    node('p','Pause a recording at the bug. Extract three frames around that point. The recording stays on this device.');
    const video=node('video');
    video.controls=true;
    video.playsInline=true;
    video.muted=true;
    video.hidden=true;
    let url, sheet, times;
    function reset(){
        video.pause();
        video.removeAttribute('src');
        video.load();
        if(url)URL.revokeObjectURL(url);
        url=null;
        if(download.href)URL.revokeObjectURL(download.href);
        download.removeAttribute('href');
        download.hidden=frames.hidden=video.hidden=true;
        frames.replaceChildren();
        extract.disabled=add.disabled=true;
        sheet=null;
    }
    const row=actions();
    const choose=picker(row,'Choose video','video/*',file=>{
        reset();
        if (!file.type.startsWith('video/') || file.size>250*1024*1024)
            return note('Choose a video up to 250 MiB.',true);
        note('Opening video…');
        url=URL.createObjectURL(file);
        video.src=url;
        video.hidden=false;
    });
    const extract=button(row,'Extract frames',capture,true);
    extract.disabled=true;
    const preview=document.createElement('canvas');
    const frames=node('div');
    frames.className='review-frames';
    frames.hidden=true;
    const download=node('a','Save frames');
    download.download='frames.jpg';
    download.hidden=true;
    const steps=node('textarea','',node('label','Steps and expected behavior'));
    steps.rows=3;
    steps.placeholder='Tap Save. The dialog should close.';
    const add=button(actions(),source.attach?'Add frames to draft':'Draft steps only',()=>{
        if (!sheet || !steps.value.trim())return note('Describe how to reproduce the bug.',true);
        const prompt=['Reproduce this issue and write a regression test. Report what you could verify.',
            steps.value.trim(), 'Recording times (seconds) · '+times.join(', ')];
        if(source.attach)prompt.push('The attached frames are in chronological order, from top to bottom.');
        insert(prompt.join('\n'),source.attach?sheet:null);
    },true);
    add.disabled=true;
    video.onloadeddata=()=>{
        if(!url || !isFinite(video.duration) || video.duration<0.25 || !video.videoWidth)
            return note('Choose a longer, seekable recording.',true);
        extract.disabled=false;
        note('Pause at the moment the issue appears.');
    };
    video.onerror=()=>{if(url)note('This browser cannot play the recording. Try another format.',true)};
    signal.addEventListener('abort',reset);
    function seek(time) {
        return new Promise((resolve,reject)=>{
            if (signal.aborted) return reject();
            if (video.currentTime===time && video.readyState>=2) return resolve();
            const cleanup=()=>{
                clearTimeout(timer);
                video.removeEventListener('seeked',done);
                signal.removeEventListener('abort',fail);
            };
            const done=()=>{cleanup();resolve()};
            const fail=()=>{cleanup();reject()};
            const timer=setTimeout(fail,6000);
            video.addEventListener('seeked',done);
            signal.addEventListener('abort',fail);
            video.currentTime=time;
        });
    }
    async function capture(){
        video.pause();
        video.controls=false;
        choose.disabled=extract.disabled=add.disabled=true;
        frames.hidden=download.hidden=true;
        frames.replaceChildren();
        if(download.href) URL.revokeObjectURL(download.href);
        download.removeAttribute('href');
        sheet=null;
        note('Extracting frames…');
        const point=video.currentTime;
        const end=Math.max(0,video.duration-0.05);
        const interval=Math.min(1,end/2);
        const middle=Math.min(end-interval,Math.max(interval,point));
        const scale=Math.min(1,960/Math.max(video.videoWidth,video.videoHeight));
        const width=Math.max(1,Math.round(video.videoWidth*scale));
        const height=Math.max(1,Math.round(video.videoHeight*scale));
        preview.width=width;
        preview.height=height*3;
        const ctx=preview.getContext('2d');
        times=[];
        try {
            for(const t of [middle-interval,middle,middle+interval]){
                await seek(t);
                if(signal.aborted)return;
                ctx.drawImage(video,0,times.length*height,width,height);
                times.push(video.currentTime.toFixed(2));
            }
            const blob=await new Promise(resolve=>preview.toBlob(resolve,'image/jpeg',0.9));
            if(signal.aborted)return;
            if(!blob)throw Error();
            sheet=new File([blob],'frames.jpg',{type:blob.type});
            download.href=URL.createObjectURL(blob);
            for(const [index,time] of times.entries()){
                const item=button(frames,'',()=>{video.currentTime=Number(time)});
                const thumb=node('canvas','',item);
                thumb.width=width;
                thumb.height=height;
                thumb.getContext('2d').drawImage(preview,0,index*height,width,height,0,0,width,height);
                node('span',time+' s',item);
            }
            frames.hidden=download.hidden=add.disabled=false;
            note(source.attach?'Review the three frames before sending.':'Save the image separately. This draft accepts text only.');
        } catch {
            if(!signal.aborted)note('Could not read the frames. Try another recording.',true);
        } finally {
            if(!signal.aborted){
                video.currentTime=point;
                video.controls=true;
                choose.disabled=extract.disabled=false;
            }
        }
    }
}
