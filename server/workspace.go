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

const sessionsIcon = `<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="4" width="16" height="16" rx="3"/><path d="M9 4v16M13 9h4m-4 6h4"/></svg>`
const activityIcon = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 11.5a7.5 7.5 0 0 1-7.5 7.5H5l1.2-3.2a7.5 7.5 0 1 1 13.8-4.3Z"/><path d="M9 10h7m-7 4h4"/></svg>`
const terminalIcon = `<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3.5" y="5" width="17" height="14" rx="3"/><path d="m7.5 9 3 3-3 3m5.5 0h3.5"/></svg>`
const sessionStateIcon = `<svg viewBox="0 0 10 10" aria-hidden="true"><circle cx="5" cy="5" r="3.5"/></svg>`

const workspaceCSS = `
        .mobile-header { gap: 8px; padding: max(4px, env(safe-area-inset-top)) 10px 4px; }
        .session-identity {
            display: flex;
            align-items: center;
            min-width: 0;
            gap: 8px;
        }
        .active-session-name {
            margin: 0;
            min-width: 0;
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
            font-size: 0.875rem;
            font-weight: 650;
        }
        .session-state {
            display: inline-flex;
            align-items: center;
            gap: 4px;
            flex-shrink: 0;
            color: var(--text-dim);
            font-size: 0.75rem;
        }
        .session-state svg { width: 10px; height: 10px; fill: currentColor; }
        .session-state:not([data-state="expired"]) span {
            position: absolute;
            width: 1px;
            height: 1px;
            overflow: hidden;
            clip-path: inset(50%%);
            white-space: nowrap;
        }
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
            flex-shrink: 0;
            gap: 2px;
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
        .session-icon-button {
            display: inline-grid;
            place-items: center;
            flex-shrink: 0;
            width: 44px;
            height: 44px;
            padding: 0;
            border: 1px solid transparent;
            border-radius: 8px;
            background: transparent;
            color: var(--text-dim);
            cursor: pointer;
            touch-action: manipulation;
        }
        .session-icon-button svg {
            width: 20px;
            height: 20px;
            fill: none;
            stroke: currentColor;
            stroke-width: 1.7;
            stroke-linecap: round;
            stroke-linejoin: round;
        }
        .session-icon-button:hover { color: var(--text); background: var(--surface-hover); }
        .session-icon-button:is([aria-pressed="true"], [aria-expanded="true"]) {
            color: var(--accent);
            background: color-mix(in srgb, var(--accent) 12%%, transparent);
            border-color: color-mix(in srgb, var(--accent) 32%%, transparent);
        }
        body:has(#sectionSentinel.active) { height: 100dvh; min-height: 0; }
        #sectionSentinel { min-height: 0; }
        .chat-panel { flex: 1; min-width: 0; min-height: 320px; height: auto; }
        .chat-header { gap: 8px; padding: 4px 10px; position: relative; z-index: 36; }
        .activity-scroll {
            min-height: 0;
            overscroll-behavior: contain;
            padding: 12px 12px 24px;
        }
        .activity-scroll [hidden], .active-question[hidden], .active-question [hidden],
        .conversation-message[data-live-question] { display: none; }
        .active-question {
            flex: 0 0 auto;
            max-height: 45dvh;
            overflow-y: auto;
            overscroll-behavior: contain;
            padding: 10px 12px;
            border-bottom: 1px solid var(--surface-border);
            background: var(--agent-bubble);
        }
        .active-question .conversation-text { font-size: 0.875rem; }
        .active-question .approval-card, .active-question .approval-banner {
            margin: 4px 0 0;
            padding: 0;
            border: 0;
            background: transparent;
            box-shadow: none;
            animation: none;
        }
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
            align-items: center;
            gap: 6px;
            margin-bottom: 6px;
            color: var(--accent);
            font-size: 0.75rem;
        }
        .conversation-message.user .conversation-meta { color: var(--text); }
        .conversation-speaker {
            box-sizing: border-box;
            flex: 0 0 20px;
            width: 20px;
            height: 20px;
            padding: 3px;
            border-radius: 5px;
            background: var(--surface);
            fill: none;
            stroke: currentColor;
            stroke-width: 1.75;
            stroke-linecap: round;
            stroke-linejoin: round;
        }
        .conversation-time {
            display: block;
            margin-top: 4px;
            color: var(--text-dim);
            font-size: 0.75rem;
            font-variant-numeric: tabular-nums;
            text-align: end;
            white-space: nowrap;
        }
        .conversation-text { white-space: pre-wrap; overflow-wrap: anywhere; }
        .conversation-text a { color: var(--accent); text-decoration: underline; text-underline-offset: 0.14em; }
        .conversation-text a:focus-visible { outline: 2px solid currentColor; outline-offset: 2px; }
        .conversation-message.has-table {
            width: min(100%%, 72ch);
            max-width: 100%%;
        }
        .has-table .conversation-text { container-type: inline-size; }
        .conversation-text > :is(p, h3) { margin: 0; }
        .conversation-text > h3 { font-size: 1em; font-weight: 650; }
        .has-table .conversation-text > * + * { margin-top: 0.8rem; }
        .conversation-table {
            width: 100%%;
            table-layout: fixed;
            border-collapse: collapse;
            white-space: normal;
        }
        .conversation-table :is(th, td) {
            padding: 8px;
            border-bottom: 1px solid var(--surface-border);
            text-align: start;
            vertical-align: top;
        }
        .conversation-table thead th { color: var(--text-dim); font-size: 0.8125rem; }
        .conversation-table tbody th { font-weight: 650; }
        .conversation-table[data-columns="2"] th:first-child { width: 26%%; }
        @container (max-width: 420px) {
            .conversation-table, .conversation-table :is(tbody, tr, td, th) { display: block; }
            .conversation-table thead {
                position: absolute;
                inline-size: 1px;
                block-size: 1px;
                overflow: hidden;
                clip-path: inset(50%%);
            }
            .conversation-table tbody tr {
                padding: 10px 0;
                border-bottom: 1px solid var(--surface-border);
            }
            .conversation-table tbody :is(th, td) { padding: 0; border: 0; }
            .conversation-table tbody td { margin-top: 4px; }
            .conversation-table[data-columns="2"] tbody th:first-child { width: auto; }
            .conversation-table td[data-column]::before {
                content: attr(data-column);
                display: block;
                color: var(--text-dim);
                font-size: 0.8125rem;
            }
        }
        .opt-label { min-width: 0; overflow-wrap: anywhere; white-space: pre-line; }
        .multiple-choices { border: 0; padding: 0; margin: 0; min-width: 0; }
        .multiple-choices legend { font-size: 0.75rem; color: var(--text-dim); margin-bottom: 4px; }
        .multiple-choices label {
            display: flex;
            align-items: center;
            gap: 10px;
            min-height: 40px;
            padding: 8px 10px;
            border: 1px solid var(--surface-border);
            border-radius: 8px;
            margin-bottom: 6px;
            cursor: pointer;
            overflow-wrap: anywhere;
        }
        .multiple-choices input { flex-shrink: 0; accent-color: var(--accent); }
        .multiple-choices label:has(input:checked) { border-color: var(--accent); background: var(--accent-dim); }
        .active-question .open-question:not([hidden]) { display: inline-flex; margin-right: 8px; }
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
        :is(.session-choice, .session-icon-button, .session-send, .activity-scroll, .raw-output):focus-visible {
            outline: 2px solid var(--accent);
            outline-offset: -2px;
        }
        @media (max-width: 760px) {
            .mobile-header { padding-inline: 8px; }
            body:has(#sectionSentinel.active) { padding: 8px; }
            body:has(#sectionSentinel.active) > header { gap: 6px; margin-bottom: 8px; padding-bottom: 8px; }
        }
`

const workspaceScript = `
    function setSessionState(element, text, color, state = '') {
        const label = element.querySelector('span');
        if (label.textContent !== text) label.textContent = text;
        element.title = text;
        element.style.color = color;
        element.dataset.state = state;
    }

    function codexMessages(output) {
        const lines = terminalLines(output);
        const draftFooter = /^(?:(?:gpt-|codex)\S*[^·]*·|←\s+for agents\b)/i;
        const status = /^(?:[•●]\s+)?(?:Queued follow-up inputs|Working \(|Worked for |Searched |Ran |Edited |Explored |Planning |Called |Reconnecting|Conversation compacted)/;
        const turnBoundary = /^(?:Worked for \d|Working \(|Queued follow-up inputs$)/;
        let end = lines.length;
        for (let i = end - 1; i >= 0; i--) {
            if (draftFooter.test(lines[i].trim())) {
                // A composer is followed by the model and shortcut footer.
                for (let j = i - 1; j >= 0; j--) {
                    if (/^›(?:\s|$)/.test(lines[j])) { end = j; break; }
                    if (/^[•●]|^\s*Question \d+\/\d+|^\s*\? \d+ questions?/.test(lines[j])) break;
                }
                break;
            }
        }
        const messages = [];
        const width = lines.reduce((max, line) => Math.max(max, line.trimEnd().length), 0);
        let current = null;
        let blank = false;
        let previousWidth = 0;
        for (const line of lines.slice(0, end)) {
            const body = line.trim();
            if (/^Question \d+\/\d+|^\? \d+ questions?/.test(body)) break;
            const match = /^([›•●])\s+(.+)$/.exec(line);
            if (match) {
                current = null;
                blank = false;
                if (status.test(line) || /^(?:Ask Codex to do anything|\d+[.)]\s)/.test(match[2])) continue;
                current = {role: match[1] === '›' ? 'user' : 'agent', text: match[2].trimEnd()};
                messages.push(current);
                previousWidth = line.trimEnd().length;
            } else if (turnBoundary.test(body)) {
                current = null;
            } else if (current && !blank && /^ {2}[└├│]\s/.test(line)) {
                // Tool output groups begin with a nested tree row.
                messages.pop();
                current = null;
            } else if (!body) {
                if (current?.role === 'user') current = null;
                blank = true;
            } else if (/^\+\s+(?:show details|\d+ lines?\b)/i.test(body)) {
                current = null;
            } else if (current && /^ {2,}\S/.test(line) && !draftFooter.test(body) &&
                (current.role === 'agent' || (/^ {2}\S/.test(line) && previousWidth >= Math.max(24, width - 16)))) {
                current.text += (blank ? '\n\n' : '\n') + line.slice(2).trimEnd();
                previousWidth = line.trimEnd().length;
                blank = false;
            } else {
                current = null;
            }
        }
        return messages;
    }

    function updatePromptOptions(container, data, createButton) {
        const signature = JSON.stringify([data.question_id, data.prompt_options]);
        if (container.firstChild && signature === container.dataset.options) return;
        container.dataset.options = signature;
        if (data.prompt_type === 'multiple_choice') {
            const fieldset = document.createElement('fieldset');
            fieldset.className = 'multiple-choices';
            const legend = document.createElement('legend');
            legend.textContent = 'Select all that apply';
            fieldset.append(legend);
            const submit = createButton({ key: '', label: 'Continue' });
            submit.textContent = 'Continue';
            const choices = data.prompt_options.filter(option => !option.manual).map(option => {
                const label = document.createElement('label');
                const checkbox = document.createElement('input');
                checkbox.type = 'checkbox';
                checkbox.checked = Boolean(option.selected);
                const text = document.createElement('span');
                text.textContent = option.label;
                label.append(checkbox, text);
                fieldset.append(label);
                return { option, checkbox };
            });
            const update = () => {
                const selected = choices.filter(item => item.checkbox.checked).map(item => item.option);
                submit.disabled = !data.question_id || !selected.length;
                submit.dataset.action = selected.map(item => item.key).join(',');
                submit.dataset.label = selected.map(item => item.label).join(', ');
            };
            fieldset.addEventListener('change', update);
            update();
            container.replaceChildren(fieldset, submit);
            return;
        }
        container.replaceChildren(...data.prompt_options.map(createButton));
    }

    function readTerminalTable(lines, start) {
        const headerRule = lines[start + 1] || '';
        if (!/^━{2,}(?: {2,}━{2,})+$/.test(headerRule)) return null;
        const cuts = Array.from(headerRule.matchAll(/━{2,}/g), section => section.index);
        const readCells = line => {
            const characters = Array.from(line);
            if (cuts.slice(1).some(index => index < characters.length && characters[index] !== ' ')) return null;
            return cuts.map((offset, index) => characters.slice(offset, cuts[index + 1]).join('').trim());
        };
        const headers = readCells(lines[start]);
        if (!headers || headers.some(cell => !cell)) return null;
        const rows = [];
        let row = null;
        let end = start + 2;
        for (; end < lines.length && lines[end].trim(); end++) {
            if (/^─{2,}(?: {2,}─{2,})+$/.test(lines[end])) {
                if (!row) return null;
                rows.push(row);
                row = null;
                continue;
            }
            const cells = readCells(lines[end]);
            if (!cells || (!row && !cells[0])) return null;
            row = row ? row.map((cell, index) => [cell, cells[index]].filter(Boolean).join(' ')) : cells;
        }
        if (row) rows.push(row);
        return rows.length ? { headers, rows, end } : null;
    }

    function renderConversationText(container, text) {
        const content = document.createDocumentFragment();
        const opening = { ')': '(', ']': '[', '}': '{' };
        let offset = 0;
        for (const match of text.matchAll(/\bhttps?:\/\/[^\s<>"'\x60]+/gi)) {
            let address = match[0];
            // Leave sentence punctuation and unmatched closing delimiters outside the link.
            while (address) {
                const last = address.at(-1);
                const opener = opening[last];
                if (!/[.,;:!?]/.test(last) && (!opener || address.split(last).length <= address.split(opener).length)) break;
                address = address.slice(0, -1);
            }
            let url;
            try { url = new URL(address); } catch { continue; }
            const link = document.createElement('a');
            link.href = url.href;
            link.target = '_blank';
            link.rel = 'noopener noreferrer';
            link.textContent = address;
            content.append(text.slice(offset, match.index), link);
            offset = match.index + address.length;
        }
        content.append(text.slice(offset));
        container.replaceChildren(content);
    }

    function renderTerminalTable({ headers, rows }) {
        const table = document.createElement('table');
        table.className = 'conversation-table';
        table.dataset.columns = headers.length;
        table.setAttribute('role', 'table');
        const head = table.createTHead();
        const body = table.createTBody();
        head.setAttribute('role', 'rowgroup');
        body.setAttribute('role', 'rowgroup');
        for (const [group, values] of [[head, [headers]], [body, rows]]) {
            for (const valuesForRow of values) {
                const row = group.insertRow();
                row.setAttribute('role', 'row');
                valuesForRow.forEach((value, index) => {
                    const heading = group === head || index === 0;
                    const cell = document.createElement(heading ? 'th' : 'td');
                    cell.setAttribute('role', group === head ? 'columnheader' : heading ? 'rowheader' : 'cell');
                    if (heading) cell.scope = group === head ? 'col' : 'row';
                    else if (headers.length > 2) cell.dataset.column = headers[index];
                    renderConversationText(cell, value);
                    row.appendChild(cell);
                });
            }
        }
        return table;
    }

    function renderObservedReply(container, text) {
        const lines = terminalLines(text);
        const blocks = [];
        let textStart = 0;
        for (let index = 0; index < lines.length; index++) {
            const table = readTerminalTable(lines, index);
            if (!table) continue;
            blocks.push(lines.slice(textStart, index).join('\n'), table);
            textStart = table.end;
            index = table.end - 1;
        }
        container.parentElement.classList.toggle('has-table', blocks.length > 0);
        if (!blocks.length) {
            renderConversationText(container, text);
            return;
        }
        blocks.push(lines.slice(textStart).join('\n'));
        container.replaceChildren();
        for (const block of blocks) {
            if (typeof block !== 'string') {
                container.appendChild(renderTerminalTable(block));
                continue;
            }
            for (const paragraph of block.trim().split(/\n\s*\n/)) {
                if (!paragraph) continue;
                const heading = /^#{1,6} (.+)$/.exec(paragraph);
                const node = document.createElement(heading ? 'h3' : 'p');
                const structured = /(?:^|\n)(?:\s|[-*•>] |\d+\. )/.test(paragraph);
                renderConversationText(node, heading ? heading[1] : structured ? paragraph : paragraph.replace(/\n/g, ' '));
                container.appendChild(node);
            }
        }
    }

    function scrollToLatestMessage(container, message) {
        container.scrollTop = container.scrollHeight;
        if (!message || !container.clientHeight) return;
        const top = message.getBoundingClientRect().top - container.getBoundingClientRect().top;
        const inset = parseFloat(getComputedStyle(container).paddingTop);
        container.scrollTop -= Math.max(0, inset - top);
    }

    function isGuardedQuestion(kind) {
        return ['codex_choice', 'agy_choice', 'cursor_choice', 'multiple_choice', 'choice_review', 'numbered_choice'].includes(kind);
    }

    function activityPromptKey(data) {
        return JSON.stringify([data.prompt_type, data.prompt_text,
            data.prompt_options?.map(option => [option.key, option.label])]);
    }

    function hasActiveQuestion(data) {
        return data.waiting && (isGuardedQuestion(data.prompt_type) || ['pending_question', 'question', 'terminal_review'].includes(data.prompt_type));
    }

    function activeQuestionText(data) {
        const text = data.prompt_text || 'This session needs your input.';
        if (data.prompt_type === 'pending_question' && data.question_id) {
            return text.replace(/ Press Shift\+Left in Codex to open the question form\.$/, '');
        }
        return text;
    }

    const conversationClock = new Intl.DateTimeFormat(undefined, {
        hour: '2-digit', minute: '2-digit', hourCycle: 'h23'
    });

    function setConversationTime(time, at, sent = false) {
        const clock = conversationClock.format(at);
        time.dateTime = at.toISOString();
        time.textContent = sent ? clock : 'Seen ' + clock;
        time.title = (sent ? 'Sent ' : 'Seen ') + at.toLocaleString();
    }

    function createConversationMeta(role, label) {
        const meta = document.createElement('div');
        meta.className = 'conversation-meta';
        const svgNamespace = 'http://www.w3.org/2000/svg';
        const icon = document.createElementNS(svgNamespace, 'svg');
        icon.setAttribute('class', 'conversation-speaker');
        icon.setAttribute('viewBox', '0 0 24 24');
        icon.setAttribute('aria-hidden', 'true');
        const shape = document.createElementNS(svgNamespace, 'path');
        shape.setAttribute('d', role === 'user'
            ? 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8Zm-7 8a7 5 0 0 1 14 0'
            : 'M12 4v3M4 12H2m20 0h-2M8.5 12h.01m7 0h.01M10 16h4M7 7h10a3 3 0 0 1 3 3v7a3 3 0 0 1-3 3H7a3 3 0 0 1-3-3v-7a3 3 0 0 1 3-3Z');
        icon.appendChild(shape);
        const author = document.createElement('strong');
        author.textContent = label;
        meta.append(icon, author);
        return meta;
    }

    function createConversation(container, controls, questionPanel) {
        const pendingByPane = new Map();
        const observedByPane = new Map();
        const activityByPane = new Map();
        const mirroredSends = new Map();
        const empty = container.querySelector('.conversation-empty');
        const emptyStatus = empty.querySelector('.conversation-status');
        const emptyHint = empty.querySelector('.conversation-hint');
        let activePane = '';
        let unseenPrompt = false;
        let liveQuestion = null;
        let questionKey = '';
        const questionText = questionPanel.querySelector('.conversation-text');
        const questionTime = document.createElement('time');
        questionTime.className = 'conversation-time';
        questionText.before(createConversationMeta('agent', 'Agent'));
        questionText.after(questionTime);

        function echoText(text) {
            return text.trim().replace(/\s+/g, ' ');
        }

        function recentSends(pane, at) {
            const recent = (mirroredSends.get(pane) || []).filter(item => at - item.at <= 60000);
            if (recent.length) mirroredSends.set(pane, recent);
            else mirroredSends.delete(pane);
            return recent;
        }

        function markLiveQuestion(message) {
            if (liveQuestion !== message) {
                liveQuestion?.removeAttribute('data-live-question');
                liveQuestion = message;
                if (message) message.dataset.liveQuestion = '';
            }
        }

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

        function append(pane, role, label, text, { at = new Date(), sent = false, observed = false, questionID = '' } = {}) {
            const message = document.createElement('article');
            message.className = 'conversation-message ' + role;
            message.dataset.messagePane = pane;
            message.hidden = pane !== activePane;
            const content = document.createElement('div');
            content.className = 'conversation-text';
            const time = document.createElement('time');
            time.className = 'conversation-time';
            setConversationTime(time, at, sent);
            message.append(createConversationMeta(role, label), content, time);
            if (observed && role === 'agent') renderObservedReply(content, text);
            else renderConversationText(content, text);
            const question = questionID && Array.from(container.querySelectorAll('[data-question-id]')).find(
                row => row.dataset.messagePane === pane && row.dataset.questionId === questionID
            );
            const before = question ? question.nextSibling : observed ? pendingByPane.get(pane)?.message : null;
            container.insertBefore(message, before || null);
            return message;
        }

        function updateEmpty() {
            empty.hidden = Boolean(liveQuestion) || container.querySelector('[data-message-pane]:not([hidden])') !== null;
        }

        function syncActivitySession(data) {
            if (!data.activity) return;
            const current = data.activity;
            const previous = activityByPane.get(activePane);
            if (previous && current.session !== previous.session) {
                if (current.terminal === previous.terminal && !previous.native) {
                    for (const item of observedByPane.get(activePane) || []) item.message.remove();
                } else {
                    for (const row of container.querySelectorAll('[data-message-pane]')) {
                        if (row.dataset.messagePane === activePane) row.remove();
                    }
                    pendingByPane.delete(activePane);
                    mirroredSends.delete(activePane);
                    markLiveQuestion(null);
                }
                observedByPane.delete(activePane);
            }
            if (Array.isArray(current.messages) && !previous?.native) {
                for (const item of observedByPane.get(activePane) || []) item.message.remove();
                observedByPane.delete(activePane);
            }
            activityByPane.set(activePane, {
                session: current.session,
                terminal: current.terminal,
                native: Array.isArray(current.messages) || (previous?.session === current.session && previous.native)
            });
        }

        function receiveNativeMessages(messages) {
            const previous = new Map((observedByPane.get(activePane) || []).map(item => [item.id, item]));
            const seenAt = new Date();
            const recent = recentSends(activePane, seenAt);
            const observed = [];
            for (const item of messages) {
                const at = item.timestamp ? new Date(item.timestamp) : null;
                const originalTime = at && Number.isFinite(at.getTime()) ? at : null;
                const existing = previous.get(item.id);
                if (existing) {
                    previous.delete(item.id);
                    if (existing.text !== item.text) {
                        const content = existing.message.querySelector('.conversation-text');
                        if (item.role === 'agent') renderObservedReply(content, item.text);
                        else renderConversationText(content, item.text);
                        existing.text = item.text;
                    }
                    if (originalTime && existing.originalTime?.getTime() !== originalTime.getTime()) {
                        existing.originalTime = originalTime;
                        setConversationTime(existing.message.querySelector('time'), originalTime, true);
                    }
                    observed.push(existing);
                    continue;
                }
                const sentIndex = item.role === 'user' ? recent.findIndex(send => send.text === echoText(item.text) &&
                    (!originalTime || originalTime >= send.at - 2000)) : -1;
                const send = sentIndex === -1 ? null : recent.splice(sentIndex, 1)[0];
                send?.message?.remove();
                const stamp = originalTime || send?.at;
                const message = append(activePane, item.role, item.role === 'user' ? 'You' : 'Agent', item.text, {
                    at: stamp || seenAt,
                    sent: Boolean(stamp),
                    observed: true
                });
                observed.push({ ...item, message, seenAt, originalTime, sentAt: send?.at });
            }
            for (const item of previous.values()) item.message.remove();
            observedByPane.set(activePane, observed);
        }

        function receiveMessages(data) {
            if (!activePane) return;
            syncActivitySession(data);
            if (Array.isArray(data.activity?.messages)) {
                receiveNativeMessages(data.activity.messages);
                return;
            }
            if (!data.codex_activity || activityByPane.get(activePane)?.native) return;
            const next = codexMessages(data.output);
            if (!next.length) return;
            const observed = observedByPane.get(activePane) || [];
            const same = (a, b) => a.role === b.role && a.text === b.text;
            let overlap = Math.min(observed.length, next.length);
            while (overlap && !next.slice(0, overlap).every((item, i) => {
                const previous = observed[observed.length - overlap + i];
                return same(item, previous) || (i === overlap - 1 && item.role === 'agent' &&
                    previous.role === item.role && item.text.startsWith(previous.text));
            })) overlap--;
            if (!overlap) {
                // A shorter snapshot may expose an earlier part of the same conversation.
                const anchor = next.findLastIndex(item => observed.some(previous => same(item, previous)));
                if (anchor >= 0) overlap = anchor + 1;
            }
            if (overlap && observed.length && observed.at(-1).role === 'agent' &&
                !same(next[overlap - 1], observed.at(-1)) &&
                next[overlap - 1].role === 'agent' && next[overlap - 1].text.startsWith(observed.at(-1).text)) {
                const last = observed.at(-1);
                last.text = next[overlap - 1].text;
                renderObservedReply(last.message.querySelector('.conversation-text'), last.text);
            }
            const seenAt = new Date();
            const recent = recentSends(activePane, seenAt);
            const additions = next.slice(overlap).map(item => {
                const sentIndex = item.role === 'user' ? recent.findIndex(send => send.text === echoText(item.text)) : -1;
                const sent = sentIndex === -1 ? null : recent.splice(sentIndex, 1)[0];
                sent?.message?.remove();
                const sentAt = sent?.at;
                const message = append(activePane, item.role, item.role === 'user' ? 'You' : 'Agent', item.text, {
                    at: sentAt || seenAt,
                    sent: Boolean(sentAt),
                    observed: true
                });
                return { ...item, message, seenAt, sentAt };
            });
            const merged = observed.concat(additions);
            for (const item of merged.splice(0, Math.max(0, merged.length - 150))) item.message.remove();
            observedByPane.set(activePane, merged);
        }

        return {
            updateQuestion(data) {
                const visible = hasActiveQuestion(data);
                questionPanel.hidden = !visible;
                if (!visible) {
                    questionKey = '';
                    return;
                }
                const text = activeQuestionText(data);
                const prompt = data.prompt_type === 'multiple_choice' ? activityPromptKey(data) : (data.question_id || text);
                const key = JSON.stringify([data.pane_id, prompt]);
                if (key !== questionKey) {
                    questionKey = key;
                    setConversationTime(questionTime, new Date());
                }
                if (questionText.textContent !== text) {
                    renderConversationText(questionText, text);
                    questionPanel.scrollTop = 0;
                }
                if (controls.parentElement !== questionPanel) questionPanel.insertBefore(controls, questionTime);
            },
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
                receiveMessages(data);
                for (const pane of data.panes || []) {
                    if (pane.pane_id !== activePane && !pane.waiting) pendingByPane.delete(pane.pane_id);
                }
                if (!activePane || !data.waiting) {
                    markLiveQuestion(null);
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

                const key = activityPromptKey(data);
                let pending = pendingByPane.get(activePane);
                const isNew = !pending || key !== pending.key;
                const standalone = hasActiveQuestion(data);
                if (isNew) {
                    const label = data.prompt_options?.length ? 'Agent · Choice' :
                        data.prompt_type === 'pending_question' ? 'Agent · Pending question' :
                        standalone ? 'Agent · Question' : 'Agent · Approval';
                    const text = activeQuestionText(data);
                    pending = { key, message: append(activePane, 'agent', label, text) };
                    pendingByPane.set(activePane, pending);
                }
                if (data.question_id) pending.message.dataset.questionId = data.question_id;
                if (standalone) {
                    markLiveQuestion(pending.message);
                } else {
                    markLiveQuestion(null);
                    if (controls.parentElement !== pending.message) {
                        pending.message.insertBefore(controls, pending.message.querySelector('time'));
                    }
                }
                updateEmpty();
                if (isNew && !standalone) {
                    unseenPrompt = !container.clientHeight;
                    return pending.message;
                }
            },
            sent(text, pane, { questionID, at, mirrored, composer }) {
                if (composer) {
                    // A terminal echo may arrive before the action response.
                    const normalized = echoText(text);
                    const echo = observedByPane.get(pane)?.find(item => item.role === 'user' &&
                        !item.sentAt && item.seenAt >= at && (!item.originalTime || item.originalTime >= at - 2000) &&
                        echoText(item.text) === normalized);
                    if (echo) {
                        echo.sentAt = at;
                        if (!echo.originalTime) setConversationTime(echo.message.querySelector('time'), at, true);
                        return;
                    }
                    if (mirrored) {
                        const recent = recentSends(pane, at);
                        recent.push({ text: normalized, at });
                        mirroredSends.set(pane, recent);
                        return;
                    }
                }
                const message = append(pane, 'user', 'You', text, { questionID, at, sent: true });
                if (composer) {
                    const recent = recentSends(pane, at);
                    recent.push({ text: echoText(text), at, message });
                    mirroredSends.set(pane, recent);
                }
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
        let openingQuestion = '';
        let queuedChoice = null;
        let listSignature = '';
        let connected = false;
        let terminalConversation = false;
        let activeQuestion = '';

        function report(message, error = false) {
            status.textContent = message;
            status.dataset.error = error;
        }

        function updateSendButton() {
            sendButton.disabled = !connected || !active || Boolean(activeQuestion) || pendingSelection !== null || sending || !input.value.trim();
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

        async function send(action, composer = false, label = '', questionID = '') {
            if (!action.trim()) return;
            if (sending) {
                if (openingQuestion && questionID && questionID === activeQuestion &&
                    questionID !== openingQuestion && action !== 'open') {
                    queuedChoice = { action, label, questionID, pane: active };
                    report('Sending choice…');
                }
                return;
            }
            if (composer && activeQuestion) {
                report('Use the question controls in Activity.');
                return;
            }
            if (!connected || !active || pendingSelection !== null) {
                report(pendingSelection !== null ? 'Switching sessions…' : 'Waiting for an active session.');
                return;
            }
            const target = active;
            const params = new URLSearchParams({ action, pane_id: target });
            if (questionID) params.set('question_id', questionID);
            const mirrored = composer && terminalConversation;
            if (composer && action.includes('\n')) params.set('multiline', '1');
            sending = true;
            openingQuestion = action === 'open' ? questionID : '';
            report(openingQuestion ? 'Opening question…' : 'Sending…');
            updateSendButton();
            try {
                const at = new Date();
                const response = await fetch('/action', { method: 'POST', body: params });
                if (!response.ok) {
                    const messages = {
                        400: 'Message is invalid or too long.',
                        409: questionID ? 'This question changed. Check Activity for the current options.' : 'This request was already handled.',
                        412: 'Read the entire option in Codex before choosing it.',
                        422: 'Multiline input requires a Herdr agent session.',
                        504: 'The agent did not advance. Check the active question and try again.'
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
                if (!questionID || action !== 'open') {
                    onSend(composer ? action : (label || action.toUpperCase()), target, { questionID, at, mirrored, composer });
                }
                if (active === target && pendingSelection === null) {
                    report(questionID && action === 'open' ? (activeQuestion === questionID ? 'Opening question…' : '') : 'Sent');
                }
                if (onSuccess) onSuccess();
            } catch (error) {
                if (active === target && pendingSelection === null) report(error.message || 'Could not send.', true);
            } finally {
                sending = false;
                openingQuestion = '';
                const next = queuedChoice;
                queuedChoice = null;
                updateSendButton();
                if (next && next.pane === active && next.questionID === activeQuestion) {
                    send(next.action, false, next.label, next.questionID);
                }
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
                terminalConversation = Boolean(data.codex_activity && !Array.isArray(data.activity?.messages));
                const nextQuestion = data.question_id || (data.waiting && data.prompt_type === 'terminal_review' ? 'terminal-review' : '');
                if (activeQuestion !== nextQuestion && status.textContent === 'Opening question…') report('');
                activeQuestion = nextQuestion;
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
                const sessionName = data.title || active || 'Agent output';
                if (paneTitle.textContent !== sessionName) {
                    paneTitle.textContent = sessionName;
                    paneTitle.title = sessionName;
                }
                renderList(data.panes || []);
                updateSendButton();
            }
        };
    }
`
