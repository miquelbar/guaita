package server

const attachmentButtonHTML = `<button type="button" class="session-attach" aria-label="Attach files" title="Attach files · Up to 5 files, 25 MiB total" disabled>
    <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="m20.5 11.5-8.8 8.8a6 6 0 0 1-8.5-8.5l9.1-9.1a4 4 0 0 1 5.7 5.7l-9.1 9.1a2 2 0 0 1-2.8-2.8L14.5 6.3"/>
    </svg>
</button><input type="file" multiple hidden>`

const attachmentScript = `
    function createAttachments(form, input, report, refresh) {
        const picker = form.querySelector('input[type=file]');
        const attach = form.querySelector('.session-attach');
        const sharing = document.createElement('div');
        sharing.className = 'session-sharing';
        const selection = document.createElement('div');
        selection.className = 'session-files';
        const progress = document.createElement('span');
        progress.setAttribute('role','status');
        const cancel = document.createElement('button');
        cancel.type = 'button';
        cancel.className = 'session-stop';
        cancel.textContent = 'Stop sharing';
        cancel.hidden = true;
        sharing.append(progress, cancel);
        form.before(selection, sharing);
        let target = '', picking = '', files = [], socket = null;
        function render() {
            selection.replaceChildren();
            files.forEach((file,index) => {
                const remove = document.createElement('button');
                remove.type = 'button';
                const name = document.createElement('span');
                name.textContent = file.name;
                remove.title = file.name;
                remove.innerHTML = '<svg width="16" height="16" viewBox="0 0 16 16" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" aria-hidden="true"><path d="M4 4l8 8m0-8-8 8"/></svg>';
                remove.prepend(name);
                remove.setAttribute('aria-label','Remove ' + file.name);
                remove.onclick = () => {
                    if (socket) return;
                    files.splice(index,1);
                    if (!files.length) report('');
                    render();
                    refresh();
                };
                selection.append(remove);
            });
        }
        function add(items) {
            if (attach.disabled) return;
            const next = files.concat(Array.from(items));
            if (next.length > 5 || next.reduce((n,f) => n + f.size,0) > 25*1024*1024)
                return report('Choose up to 5 files, 25 MiB total.',true);
            if (next.some(f => !f.size)) return report('Cannot share empty files.',true);
            files = next;
            render();
            report('Keep open while sharing.');
            refresh();
            return true;
        }
        attach.onclick = () => { picking = target; picker.click(); };
        picker.onchange = () => {
            if (target === picking) add(picker.files);
            picker.value = '';
        };
        input.addEventListener('paste',event => {
            if (!event.clipboardData?.files.length) return;
            event.preventDefault();
            add(event.clipboardData.files);
        });
        cancel.onclick = () => socket?.close();
        window.addEventListener('pagehide',() => {
            socket?.close();
            files = [];
            render();
        });
        return {
            ready: () => files.length > 0,
            add,
            clear() { files = []; render(); },
            update(session,enabled) {
                if (target !== session) {
                    target = session;
                    files = [];
                    render();
                }
                attach.disabled = !session || !enabled || !!socket;
                for (const button of selection.children) button.disabled = attach.disabled;
            },
            share(pane,text) {
                return new Promise((resolve,reject) => {
                    const session = target;
                    const pending = files.slice();
                    const url = new URL('/api/chat/files',location.href);
                    url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
                    const ws = new WebSocket(url);
                    socket = ws;
                    let accepted = false, done = false;
                    const offsets = pending.map(() => 0);
                    cancel.hidden = false;
                    progress.textContent = 'Connecting…';
                    refresh();
                    ws.onopen = () => {
                        if (session !== target) return ws.close();
                        ws.send(JSON.stringify({pane,session,text,files:pending.map(file => ({
                            ext:file.name.toLowerCase().match(/\.([a-z0-9]{1,12})$/)?.[1] || 'bin',size:file.size
                        }))}));
                    };
                    ws.onmessage = event => {
                        const msg = JSON.parse(event.data);
                        if (!accepted) {
                            if (![200,202].includes(msg.status)) {
                                ws.close();
                                reject(new Error(({409:'Session changed or waiting for input.',413:'Message or attachments too large.'})[msg.status] || 'Cannot share files.'));
                                return;
                            }
                            accepted = true;
                            files = [];
                            render();
                            progress.textContent = 'Keep open · waiting for agent';
                            resolve(msg);
                            return;
                        }
                        if (msg.done) {
                            done = true;
                            progress.textContent = '';
                            report('Files transferred');
                            return;
                        }
                        const {index,offset,length} = msg;
                        const file = pending[index];
                        if (!file || offset !== offsets[index] || !Number.isInteger(length) || length < 1 ||
                            length > 65536 || offset + length > file.size) return ws.close();
                        progress.textContent = 'Sharing file ' + (index + 1) + ' of ' + pending.length;
                        ws.send(file.slice(offset,offset+length));
                        offsets[index] += length;
                        if (offsets[index] === file.size) pending[index] = null;
                    };
                    ws.onclose = () => {
                        pending.length = 0;
                        socket = null;
                        cancel.hidden = true;
                        if (!done) progress.textContent = accepted ? 'Sharing stopped before all files were read.' : '';
                        if (!accepted) reject(new Error('Sharing unavailable. Check the session before retrying.'));
                        refresh();
                    };
                });
            }
        };
    }
`
