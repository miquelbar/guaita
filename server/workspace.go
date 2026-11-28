package server

const workspaceCSS = `
        .mobile-header { gap: 8px; }
        .mobile-header .avatar-circle { display: none; }
        .mobile-header .header-brand { min-width: 0; }
        .mobile-header .brand-text { min-width: 0; }
        .mobile-header h1 { overflow-wrap: anywhere; }
        .mobile-header .status-subtitle { display: block; overflow-wrap: anywhere; }
        .mobile-workspace, .mobile-session, .activity-view {
            display: flex;
            flex-direction: column;
            flex: 1;
            min-width: 0;
            min-height: 0;
            position: relative;
        }
        .session-toolbar {
            display: flex;
            align-items: center;
            flex-wrap: wrap;
            gap: 6px;
        }
        .session-overlays { position: relative; z-index: 35; }
        .session-sidebar {
            position: absolute;
            z-index: 35;
            inset-block-start: 0;
            inset-inline-start: 0;
            width: min(272px, 90%%);
            max-height: 64dvh;
            padding: 12px;
            background: var(--surface);
            border: 1px solid var(--surface-border);
            border-radius: 0 0 12px 0;
            box-shadow: 0 10px 32px rgba(0, 0, 0, 0.35);
            display: none;
            flex-direction: column;
        }
        .session-sidebar.is-open { display: flex; }
        .pairing-details summary { list-style: none; }
        .pairing-details summary::-webkit-details-marker { display: none; }
        .pairing-details .card {
            position: absolute;
            z-index: 40;
            inset-block-start: 100%%;
            inset-inline-end: 0;
            width: min(296px, 95%%);
            padding: 12px;
            margin: 0;
        }
        .session-sidebar h2 {
            font-size: 0.875rem;
            font-weight: 650;
            margin: 4px 8px 12px;
        }
        .session-list {
            color: var(--text-dim);
            font-size: 0.875rem;
            overflow: auto;
            overscroll-behavior: contain;
        }
        .session-choice {
            display: grid;
            grid-template-columns: 8px minmax(0, 1fr);
            align-items: start;
            gap: 4px 10px;
            width: 100%%;
            margin-bottom: 4px;
            padding: 9px 8px;
            border: 1px solid transparent;
            border-radius: 8px;
            background: transparent;
            color: var(--text);
            text-align: left;
            cursor: pointer;
            font: inherit;
        }
        .session-choice:hover { background: var(--surface-hover); }
        .session-choice[aria-current="true"] {
            background: var(--surface-hover);
            border-color: var(--accent);
        }
        .session-choice[data-active="true"] .session-name { color: var(--accent); }
        .session-dot {
            width: 7px;
            height: 7px;
            margin-top: 5px;
            border-radius: 50%%;
            background: var(--text-dim);
        }
        .session-choice[data-state="waiting"] .session-dot { background: var(--warning); }
        .session-choice[data-state="working"] .session-dot { background: var(--accent); }
        .session-choice[data-state="done"] .session-dot { background: var(--success); }
        .session-name { overflow-wrap: anywhere; font-weight: 600; }
        .session-meta {
            grid-column: 2;
            color: var(--text-dim);
            font-size: 0.75rem;
            overflow-wrap: anywhere;
        }
        .session-empty { padding: 4px 8px; }
        .sessions-toggle, .pairing-details summary {
            display: inline-flex;
            align-items: center;
            border: 1px solid var(--surface-border);
            border-radius: 8px;
            padding: 0 10px;
            min-height: 40px;
            background: var(--surface);
            color: var(--text);
            font: inherit;
            font-size: 0.8125rem;
            cursor: pointer;
            white-space: nowrap;
        }
        .sessions-toggle[aria-expanded="true"], .pairing-details[open] summary { border-color: var(--accent); }
        .mobile-header .view-toggle, .chat-header .view-pill { flex-shrink: 0; }
        .mobile-header .toggle-btn, .chat-header .btn-view-toggle { min-height: 36px; }
        body:has(#sectionSentinel.active) { height: 100dvh; min-height: 0; }
        #sectionSentinel { min-height: 0; }
        .chat-panel { flex: 1; min-width: 0; min-height: 320px; height: auto; }
        .chat-header { gap: 8px; position: relative; z-index: 36; }
        .chat-header .agent-info { min-width: 0; }
        .chat-header .avatar { display: none; }
        .active-session-name { overflow-wrap: anywhere; font-weight: 650; }
        .activity-scroll {
            min-height: 0;
            overscroll-behavior: contain;
            padding: 12px 12px 24px;
        }
        .activity-scroll .agent { max-width: none; width: 100%%; }
        .activity-scroll .agent > .msg-content,
        .activity-scroll .agent > .bubble {
            background: transparent;
            border: 0;
            box-shadow: none;
            padding: 0;
            min-width: 0;
        }
        .activity-scroll .agent-state-banner, .activity-scroll .admin-state-banner {
            font-size: 0.75rem;
        }
        .activity-scroll [hidden] { display: none; }
        .session-output, .raw-output {
            font-size: 0.8125rem;
            line-height: 1.55;
            max-height: none;
            overflow-wrap: anywhere;
            overflow-anchor: none;
        }
        .session-output { overflow: visible; }
        .raw-output {
            flex: 1;
            min-height: 0;
            margin: 0;
            border: 0;
            border-radius: 0;
            overflow: auto;
            overscroll-behavior: contain;
        }
        .sent-message { white-space: pre-wrap; overflow-wrap: anywhere; }
        .input-pill-box, .chat-input-pill {
            align-items: flex-end;
            padding: 6px 8px 6px 12px;
            border-radius: 12px;
        }
        .session-draft {
            min-width: 0;
            min-height: 38px;
            max-height: min(8rem, 23dvh);
            overflow-y: auto;
            resize: none;
            font: inherit;
            line-height: 1.35;
            caret-color: var(--accent);
        }
        .session-send {
            width: auto;
            min-width: 58px;
            height: 40px;
            padding: 0 10px;
            border-radius: 8px;
            font-size: 0.8125rem;
            flex-shrink: 0;
        }
        .session-send:disabled { opacity: 0.5; cursor: default; }
        .has-prompt:not(.terminal-mode) :is(.quick-chips, .quick-actions) { display: none; }
        .composer-meta {
            display: flex;
            justify-content: space-between;
            gap: 8px;
            max-width: 820px;
            margin: 5px auto 0;
            color: var(--text-dim);
            font-size: 0.7rem;
        }
        .composer-meta [data-error="true"] { color: #fca5a5; }
        :is(.session-choice, .sessions-toggle, .session-send, .activity-scroll, .raw-output):focus-visible {
            outline: 2px solid var(--accent);
            outline-offset: -2px;
        }
        @media (max-width: 760px) {
            .mobile-header { padding-inline: 8px; }
            .mobile-header .toggle-btn { padding-inline: 7px; }
            body:has(#sectionSentinel.active) { padding: 8px; }
            body:has(#sectionSentinel.active) > header { gap: 6px; margin-bottom: 8px; padding-bottom: 8px; }
            .chat-header { flex-wrap: wrap; padding: 8px; }
            .chat-header .session-toolbar { justify-content: space-between; }
        }
`

const workspaceScript = `
    function createSessionWorkspace({ sidebar, toggle, title, feedback, form, input, activity, onSessionChange, onSend, onSuccess }) {
        const panel = document.getElementById(sidebar);
        const list = panel.querySelector('.session-list');
        const toggleButton = document.getElementById(toggle);
        const paneTitle = document.getElementById(title);
        const status = document.getElementById(feedback);
        const sendButton = form.querySelector('button[type="submit"]');
        const drafts = new Map();
        let active = '';
        let selected = '';
        let pendingSelection = null;
        let selectionTimer;
        let sending = false;
        let listSignature = '';
        let connected = false;

        function report(message, error = false) {
            status.textContent = message;
            status.dataset.error = error;
        }

        function updateSendButton() {
            sendButton.disabled = !connected || !active || pendingSelection !== null || sending || !input.value.trim();
        }

        function setOpen(open) {
            panel.classList.toggle('is-open', open);
            toggleButton.setAttribute('aria-expanded', String(open));
        }

        toggleButton.addEventListener('click', () => {
            const open = !panel.classList.contains('is-open');
            if (open) document.querySelector('.pairing-details[open]')?.removeAttribute('open');
            setOpen(open);
            if (open) list.querySelector('[aria-current="true"], button')?.focus();
        });
        document.addEventListener('click', event => {
            if (!panel.contains(event.target) && !toggleButton.contains(event.target)) setOpen(false);
        });
        function resizeDraft() {
            input.style.height = 'auto';
            input.style.height = (input.scrollHeight || 38) + 'px';
        }
        panel.addEventListener('keydown', event => {
            if (event.key === 'Escape' && panel.classList.contains('is-open')) {
                setOpen(false);
                toggleButton.focus();
            }
        });

        function describe(pane) {
            if (pane.waiting || pane.agent_state === 'blocked') {
                return ['waiting', pane.prompt_type === 'question' ? 'Waiting for reply' : 'Needs attention'];
            }
            switch (pane.agent_state) {
                case 'working': return ['working', 'Working'];
                case 'done': return ['done', 'Done'];
                case 'idle': return ['idle', 'Idle'];
                default: return ['unknown', 'Available'];
            }
        }

        function renderList(panes) {
            const sessions = panes.map(pane => {
                const [state, label] = describe(pane);
                return {
                    id: pane.pane_id,
                    name: pane.title || pane.agent || pane.pane_id,
                    state,
                    details: [label, pane.pane_id].join(' · ')
                };
            });
            sessions.sort((a, b) => Number(b.state === 'waiting') - Number(a.state === 'waiting'));
            const rows = [{ id: '', name: 'Automatic', state: 'auto', details: 'Prioritizes sessions that need you' }, ...sessions];
            const signature = JSON.stringify([rows, selected, active]);
            if (listSignature === signature) return;
            listSignature = signature;
            const focused = document.activeElement?.dataset.sessionId;
            const fragment = document.createDocumentFragment();
            let focusTarget;
            for (const row of rows) {
                const button = document.createElement('button');
                button.type = 'button';
                button.className = 'session-choice';
                button.dataset.sessionId = row.id;
                button.dataset.state = row.state;
                button.dataset.active = Boolean(row.id && row.id === active);
                if (row.id === selected) button.setAttribute('aria-current', 'true');
                for (const [cls, text] of [['session-dot', ''], ['session-name', row.name], ['session-meta', row.details]]) {
                    const span = document.createElement('span');
                    span.className = cls;
                    span.textContent = text;
                    button.appendChild(span);
                }
                if (focused === row.id) focusTarget = button;
                fragment.appendChild(button);
            }
            if (!sessions.length) {
                const empty = document.createElement('div');
                empty.className = 'session-empty';
                empty.textContent = 'No sessions available.';
                fragment.appendChild(empty);
            }
            list.replaceChildren(fragment);
            if (focused !== undefined) (focusTarget || list.firstElementChild).focus({ preventScroll: true });
        }

        function finishSelection(message = '', error = false) {
            clearTimeout(selectionTimer);
            pendingSelection = null;
            panel.removeAttribute('aria-busy');
            report(message, error);
            updateSendButton();
        }

        list.addEventListener('click', async event => {
            const button = event.target.closest('.session-choice');
            if (!button || pendingSelection !== null) return;
            const id = button.dataset.sessionId;
            if (panel.classList.contains('is-open')) {
                setOpen(false);
                toggleButton.focus();
            }
            if (id === selected) return;
            pendingSelection = id;
            panel.setAttribute('aria-busy', 'true');
            report('Switching sessions…');
            updateSendButton();
            selectionTimer = setTimeout(() => finishSelection('Session switch timed out.', true), 8000);
            try {
                const response = await fetch('/api/panes/select', {
                    method: 'POST',
                    body: new URLSearchParams({ pane_id: id })
                });
                if (!response.ok) throw new Error('Selection failed');
            } catch {
                if (pendingSelection === id) finishSelection('Could not switch sessions.', true);
            }
        });

        async function send(action, composer = false) {
            if (sending || !action.trim()) return;
            if (!connected || !active || pendingSelection !== null) {
                report(pendingSelection !== null ? 'Switching sessions…' : 'Waiting for an active session.');
                return;
            }
            const target = active;
            const params = new URLSearchParams({ action, pane_id: target });
            if (composer && action.includes('\n')) params.set('multiline', '1');
            sending = true;
            report('Sending…');
            updateSendButton();
            try {
                const response = await fetch('/action', { method: 'POST', body: params });
                if (!response.ok) {
                    const messages = {
                        400: 'Message is invalid or too long.',
                        409: 'This request was already handled.',
                        422: 'Multiline input requires a Herdr agent session.'
                    };
                    throw new Error(messages[response.status] || 'The agent did not accept the message.');
                }
                if (composer && drafts.get(target) === action) {
                    drafts.delete(target);
                    if (active === target) {
                        input.value = '';
                        resizeDraft();
                    }
                }
                if (active === target) {
                    onSend(composer ? action : action.toUpperCase(), target);
                    if (pendingSelection === null) report('Sent');
                }
                if (onSuccess) onSuccess();
            } catch (error) {
                if (active === target && pendingSelection === null) report(error.message || 'Could not send.', true);
            } finally {
                sending = false;
                updateSendButton();
            }
        }

        input.addEventListener('input', () => {
            resizeDraft();
            drafts.set(active, input.value);
            updateSendButton();
        });
        form.addEventListener('submit', event => {
            event.preventDefault();
            send(input.value, true);
        });
        input.addEventListener('keydown', event => {
            if (event.key === 'Enter' && !event.isComposing && (event.ctrlKey || event.metaKey)) {
                event.preventDefault();
                form.requestSubmit();
            }
        });
        updateSendButton();

        return {
            send,
            disconnect() {
                connected = false;
                updateSendButton();
            },
            update(data) {
                connected = true;
                const next = data.pane_id || '';
                selected = data.selected_pane || '';
                if (next !== active) {
                    active = next;
                    input.value = drafts.get(active) || '';
                    resizeDraft();
                    for (const row of activity.querySelectorAll('[data-message-pane]')) {
                        row.hidden = row.dataset.messagePane !== active;
                    }
                    if (pendingSelection === null) report('');
                    onSessionChange();
                }
                if (pendingSelection !== null && selected === pendingSelection && (selected === '' || active === selected)) {
                    finishSelection();
                }
                paneTitle.textContent = data.title || active || 'Agent output';
                renderList(data.panes || []);
                updateSendButton();
            }
        };
    }
`
