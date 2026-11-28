package server

const conversationStatusHTML = `<div class="conversation-empty" data-state="connecting" role="status">
    <svg class="conversation-signal" viewBox="0 0 64 64" width="64" height="64" aria-hidden="true">
        <path class="conversation-signal-frame" d="M18 14h28a9 9 0 0 1 9 9v16a9 9 0 0 1-9 9H31l-10 7v-7h-3a9 9 0 0 1-9-9V23a9 9 0 0 1 9-9Z"/>
        <circle cx="22" cy="31" r="2.5"/>
        <circle cx="32" cy="31" r="2.5"/>
        <circle cx="42" cy="31" r="2.5"/>
    </svg>
    <strong class="conversation-status">Connecting to Herdr…</strong>
    <span class="conversation-hint"></span>
</div>`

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
        .telegram-toggle { display: flex; align-items: center; gap: 8px; min-height: 38px; font-size: 0.875rem; }
        .telegram-toggle input {
            appearance: none; display: grid; align-items: center; width: 36px; height: 20px; margin: 0;
            padding: 2px; border: 1px solid var(--text-dim); border-radius: 10px;
            background: var(--bg); cursor: pointer;
        }
        .telegram-toggle input::before {
            content: ""; width: 14px; height: 14px; border-radius: 50%%; background: var(--text-dim);
        }
        .telegram-toggle input:checked { border-color: var(--accent); background: var(--accent-dim); }
        .telegram-toggle input:checked::before { justify-self: end; background: var(--accent); }
        .telegram-toggle input:disabled { opacity: 0.6; cursor: default; }
        .telegram-toggle input:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
        .session-preferences {
            flex-shrink: 0;
            margin-top: 8px;
            padding: 8px 8px 0;
            border-top: 1px solid var(--surface-border);
        }
        .session-preference-status {
            margin: 0;
            color: var(--text-dim);
            font-size: 0.75rem;
            line-height: 1.4;
        }
        .session-preference-status[data-error="true"] { color: #fca5a5; }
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
        .sessions-toggle {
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
        .sessions-toggle[aria-expanded="true"] { border-color: var(--accent); }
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
        .activity-scroll [hidden] { display: none; }
        .conversation-empty {
            display: grid;
            justify-items: center;
            gap: 6px;
            margin: auto;
            max-width: 32ch;
            color: var(--text-dim);
            text-align: center;
            font-size: 0.875rem;
            line-height: 1.5;
        }
        .conversation-status { color: var(--text); font-size: 0.9375rem; }
        .conversation-signal { color: var(--text-dim); }
        .conversation-signal-frame { fill: var(--surface); stroke: var(--surface-border); stroke-width: 1.5; }
        .conversation-signal circle { fill: currentColor; }
        .conversation-empty[data-state="working"] .conversation-signal { color: var(--accent); }
        .conversation-empty[data-state="idle"] .conversation-signal circle {
            animation: conversation-pulse 2.8s ease-in-out infinite;
        }
        .conversation-empty[data-state="working"] .conversation-signal circle {
            animation: conversation-pulse 1.35s ease-in-out infinite;
        }
        .conversation-empty .conversation-signal circle:nth-of-type(2) { animation-delay: 140ms; }
        .conversation-empty .conversation-signal circle:nth-of-type(3) { animation-delay: 280ms; }
        @keyframes conversation-pulse {
            0%%, 65%%, 100%% { opacity: 0.45; }
            25%% { opacity: 1; }
        }
        @media (prefers-reduced-motion: reduce) {
            .conversation-empty[data-state] .conversation-signal circle { animation: none; }
        }
        .conversation-message {
            align-self: flex-start;
            flex-shrink: 0;
            width: fit-content;
            max-width: min(86%%, 72ch);
            padding: 10px 12px;
            background: var(--agent-bubble);
            border: 1px solid var(--surface-border);
            border-radius: 4px 14px 14px;
            font-size: 0.875rem;
            line-height: 1.5;
        }
        .conversation-message.user {
            align-self: flex-end;
            background: var(--user-bubble);
            border-radius: 14px 4px 14px 14px;
        }
        .conversation-meta {
            display: flex;
            flex-wrap: wrap;
            gap: 4px 12px;
            margin-bottom: 4px;
            color: var(--text-dim);
            font-size: 0.75rem;
        }
        .conversation-meta strong { color: var(--accent); }
        .conversation-text { white-space: pre-wrap; overflow-wrap: anywhere; }
        .conversation-message .opt-label { min-width: 0; overflow-wrap: anywhere; }
        .review-terminal {
            padding: 6px 0;
            border: 0;
            background: transparent;
            color: var(--accent);
            font: inherit;
            text-decoration: underline;
            text-underline-offset: 0.2em;
            cursor: pointer;
        }
        .conversation-message .approval-card,
        .conversation-message .approval-banner {
            margin: 10px 0 0;
            padding: 0;
            border: 0;
            background: transparent;
            box-shadow: none;
            animation: none;
        }
        .raw-output {
            flex: 1;
            min-height: 0;
            max-height: none;
            margin: 0;
            border: 0;
            border-radius: 0;
            overflow: auto;
            overscroll-behavior: contain;
            overflow-anchor: none;
            white-space: pre;
            overflow-wrap: normal;
            font-size: 0.8125rem;
            line-height: 1.55;
        }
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
        :is(.mobile-session, .chat-panel):not(.terminal-mode) :is(.quick-chips, .quick-actions) { display: none; }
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
    function scrollToLatestMessage(container, message) {
        container.scrollTop = container.scrollHeight;
        if (!message || !container.clientHeight) return;
        const top = message.getBoundingClientRect().top - container.getBoundingClientRect().top;
        const inset = parseFloat(getComputedStyle(container).paddingTop);
        container.scrollTop -= Math.max(0, inset - top);
    }

    function createConversation(container, controls) {
        const pendingByPane = new Map();
        const empty = container.querySelector('.conversation-empty');
        const emptyStatus = empty.querySelector('.conversation-status');
        const emptyHint = empty.querySelector('.conversation-hint');
        let activePane = '';
        let unseenPrompt = false;

        function setEmptyState(state) {
            if (empty.dataset.state === state) return;
            const states = {
                reconnecting: ['Reconnecting…', 'Waiting for session updates.'],
                expired: ['Session expired.', 'Scan a new pairing QR code.'],
                offline: ['Herdr is offline.', 'Session updates will resume when it reconnects.'],
                noPane: ['No active session.', 'An agent will appear here when it starts.'],
                working: ['Agent is working…', 'Open Terminal to follow live output.'],
                done: ['Agent finished its turn.', 'Open Terminal to review its output.'],
                idle: ['Waiting for an agent request.', 'Questions and approvals will appear here.']
            };
            const [title, hint] = states[state];
            empty.dataset.state = state;
            emptyStatus.textContent = title;
            emptyHint.textContent = hint;
        }

        function append(pane, role, label, text) {
            const message = document.createElement('article');
            message.className = 'conversation-message ' + role;
            message.dataset.messagePane = pane;
            message.hidden = pane !== activePane;
            const meta = document.createElement('div');
            meta.className = 'conversation-meta';
            const author = document.createElement('strong');
            author.textContent = label;
            const time = document.createElement('time');
            const now = new Date();
            time.dateTime = now.toISOString();
            time.textContent = now.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
            meta.append(author, time);
            const content = document.createElement('div');
            content.className = 'conversation-text';
            content.textContent = text;
            message.append(meta, content);
            container.appendChild(message);
            return message;
        }

        function updateEmpty() {
            empty.hidden = container.querySelector('[data-message-pane]:not([hidden])') !== null;
        }

        return {
            show() {
                if (!unseenPrompt) return;
                unseenPrompt = false;
                const pending = pendingByPane.get(activePane);
                if (pending) scrollToLatestMessage(container, pending.message);
            },
            disconnect(expired = false) {
                setEmptyState(expired ? 'expired' : 'reconnecting');
            },
            receive(data) {
                activePane = data.pane_id || '';
                for (const pane of data.panes || []) {
                    if (pane.pane_id !== activePane && !pane.waiting) pendingByPane.delete(pane.pane_id);
                }
                if (!activePane || !data.waiting) {
                    pendingByPane.delete(activePane);
                    unseenPrompt = false;
                    controls.remove();
                    const state = data.herdr_online === false ? 'offline' : !activePane ? 'noPane' :
                        data.agent_state === 'working' || data.agent_state === 'running' ? 'working' :
                        data.agent_state === 'done' ? 'done' : 'idle';
                    setEmptyState(state);
                    updateEmpty();
                    return;
                }

                const key = JSON.stringify([data.prompt_type, data.prompt_text, data.prompt_options]);
                let pending = pendingByPane.get(activePane);
                const isNew = !pending || key !== pending.key;
                if (isNew) {
                    const label = data.prompt_options?.length ? 'Agent · Choice' :
                        data.prompt_type === 'pending_question' ? 'Agent · Pending question' :
                        data.prompt_type === 'question' ? 'Agent · Question' : 'Agent · Approval';
                    const text = data.prompt_text || 'This session needs your input.';
                    pending = { key, message: append(activePane, 'agent', label, text) };
                    pendingByPane.set(activePane, pending);
                }
                if (controls.parentElement !== pending.message) pending.message.appendChild(controls);
                updateEmpty();
                if (isNew) {
                    unseenPrompt = !container.clientHeight;
                    return pending.message;
                }
            },
            sent(text, pane) {
                append(pane, 'user', 'You', text);
                updateEmpty();
            }
        };
    }

    function terminalLines(output) {
        if (!output) return [];
        const lines = output.replace(/\r\n/g, '\n').split('\n');
        if (lines[lines.length - 1] === '') lines.pop();
        return lines;
    }

    // Find the longest suffix of the previous capture that still appears at the start of the new one.
    function terminalOverlap(previous, next) {
        if (!next.length) return 0;
        const pattern = next.map(line => line.trimEnd());
        const prefix = new Uint32Array(pattern.length);
        for (let i = 1, size = 0; i < pattern.length; i++) {
            while (size && pattern[i] !== pattern[size]) size = prefix[size - 1];
            if (pattern[i] === pattern[size]) size++;
            prefix[i] = size;
        }
        let size = 0;
        for (let i = Math.max(0, previous.length - next.length); i < previous.length; i++) {
            const line = previous[i].trimEnd();
            while (size && line !== pattern[size]) size = prefix[size - 1];
            if (line === pattern[size]) size++;
        }
        return size;
    }

    function createTerminalHistory(view, tracker) {
        const histories = new Map();
        let active = '';
        let visible = false;
        let needsBottom = true;
        let rendered = null;

        function render() {
            if (!visible) return;
            const record = histories.get(active);
            const text = record ? record.older.concat(record.screen).join('\n') : 'No active terminal.';
            if (text === rendered && !needsBottom) return;
            rendered = text;
            if (needsBottom) tracker.scrollToBottom();
            needsBottom = false;
            tracker.update(() => { view.textContent = text; });
        }

        async function loadScrollback() {
            const pane = active;
            const record = histories.get(pane);
            if (!visible || !record || record.loaded || record.loading || Date.now() < (record.retryAfter || 0)) return;
            record.loading = true;
            record.retryAfter = Date.now() + 15000;
            try {
                const response = await fetch('/api/terminal?' + new URLSearchParams({ pane_id: pane }));
                if (!response.ok) return;
                const archive = terminalLines(await response.text());
                const observed = record.older.concat(record.screen);
                const overlap = terminalOverlap(archive, observed);
                // A passive archive may end a frame earlier or later than the live capture.
                record.older = archive.slice(0, archive.length - overlap).concat(record.older);
                record.loaded = true;
                if (pane === active) render();
            } catch {
                // Keep displaying the captures already received while scrollback is unavailable.
            } finally {
                record.loading = false;
            }
        }

        return {
            show(open) {
                visible = open;
                if (visible) {
                    render();
                    loadScrollback();
                }
            },
            receive(pane, output) {
                pane = pane || '';
                if (pane !== active) {
                    active = pane;
                    needsBottom = true;
                }
                if (pane && output !== undefined) {
                    let record = histories.get(pane);
                    if (!record) {
                        record = { output: '', older: [], screen: [] };
                        histories.set(pane, record);
                    }
                    if (output !== record.output) {
                        const next = terminalLines(output);
                        if (next.length) {
                            const overlap = terminalOverlap(record.screen, next);
                            const redraw = !overlap && record.screen[0] === next[0] && next.length >= record.screen.length;
                            if (!redraw) record.older = record.older.concat(record.screen.slice(0, record.screen.length - overlap));
                            record.screen = next;
                        }
                        record.output = output;
                    }
                }
                render();
                loadScrollback();
            }
        };
    }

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

        async function send(action, composer = false, label = '') {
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
                onSend(composer ? action : (label || action.toUpperCase()), target);
                if (active === target && pendingSelection === null) report('Sent');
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
