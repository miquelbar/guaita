package server

const dictationButtonHTML = `<span class="voice-meter">
    <span role="timer" aria-label="Recording time">0:00</span>
    <span class="voice-wave" aria-hidden="true"></span>
</span>
<button type="button" class="session-mic" data-local="%t" aria-label="Dictate message" aria-pressed="false" title="Dictate message" disabled>
    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
        <g><rect x="9" y="2" width="6" height="13" rx="3"/><path d="M5 10a7 7 0 0 0 14 0M12 17v5M9 22h6"/></g>
        <path class="cancel-transcription" d="M6 6l12 12M18 6 6 18"/>
        <path class="finish-recording" d="M3 3.5 22 12 3 20.5 5 13.2 15 12 5 10.8Z" fill="currentColor" stroke="none"/>
    </svg>
</button>`

const conversationStatusHTML = `<div class="conversation-empty" data-state="connecting" role="status">
    <svg class="conversation-signal" viewBox="0 0 64 64" width="64" height="64" aria-hidden="true">
        <path class="conversation-signal-frame" d="M18 14h28a9 9 0 0 1 9 9v16a9 9 0 0 1-9 9H31l-10 7v-7h-3a9 9 0 0 1-9-9V23a9 9 0 0 1 9-9Z"/>
        <circle cx="22" cy="31" r="2.5"/>
        <circle cx="32" cy="31" r="2.5"/>
        <circle cx="42" cy="31" r="2.5"/>
    </svg>
    <strong class="conversation-status">Connecting to the terminal…</strong>
    <span class="conversation-hint"></span>
</div>
<section class="terminal-preview" aria-label="Live terminal" hidden>
    <div class="preview-title">Live terminal <span></span></div>
    <pre></pre>
</section>`

const sessionsIcon = `<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="4" width="16" height="16" rx="3"/><path d="M9 4v16M13 9h4m-4 6h4"/></svg>`
const activityIcon = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 11.5a7.5 7.5 0 0 1-7.5 7.5H5l1.2-3.2a7.5 7.5 0 1 1 13.8-4.3Z"/><path d="M9 10h7m-7 4h4"/></svg>`
const terminalIcon = `<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3.5" y="5" width="17" height="14" rx="3"/><path d="m7.5 9 3 3-3 3m5.5 0h3.5"/></svg>`
const modelIcon = `<svg class="control-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 3 8l9 5 9-5-9-5ZM3 12l9 5 9-5M3 16l9 5 9-5"/></svg>`

const permissionButton = `<button class="session-icon-button permission-toggle" type="button" aria-label="Session settings" title="Session settings" aria-haspopup="dialog" disabled>
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 7h3m5 0h10M3 17h10m5 0h3"/><circle cx="8.5" cy="7" r="2.5"/><circle cx="15.5" cy="17" r="2.5"/></svg>
</button>
<dialog class="permission-dialog" aria-labelledby="permission-heading">
    <div class="permission-head"><h2 id="permission-heading">Session settings</h2>
        <button type="button" class="session-icon-button permission-close" aria-label="Close settings" autofocus><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18"/></svg></button>
    </div>
    <p class="permission-source"></p>
    <div class="review-tools permission-actions" aria-label="Session tools">
        <button type="button" data-tool="compare"><svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="M12 2v20M3 16l5-6 4 5"/></svg>Compare</button>
        <button type="button" data-tool="replay"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 11a9 9 0 1 1 3 8M3 4v7h6M10 8l6 4-6 4Z"/></svg>Replay</button>
        <button type="button" data-tool="handoff"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M13 5l7 6-7 6v-4C8 13 5 15 3 19c0-7 4-10 10-10Z"/></svg>Handoff</button>
    </div>
    <details class="session-health"><summary>Connection details</summary><p></p></details>
    <h3>Model and permissions</h3>
    <div class="chat-model" hidden>
        <label for="sessionModel" title="Chat model">` + modelIcon + `<span>Chat model</span></label>
        <select id="sessionModel" aria-label="Chat model" aria-describedby="modelHint"></select>
        <p id="modelHint"></p>
    </div>
    <p class="permission-help"></p>
    <pre class="permission-screen" hidden tabindex="0" aria-label="Agent controls"></pre>
    <div class="permission-actions"></div>
    <p class="permission-result" role="status"></p>
</dialog>`

const sessionControls = `
<form class="session-create">
    <div class="session-tools">
        <select name="agent" aria-label="Agent for new session" disabled>
            <option value="">Loading agents…</option>
        </select>
        <label class="icon-select" title="Model" hidden>` + modelIcon + `
            <select name="model" aria-label="Model"></select>
        </label>
        <label class="icon-select" title="Permissions" hidden><svg class="control-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 4 6v5c0 5 4 8 8 10 4-2 8-5 8-10V6l-8-3Zm-3 9 2 2 4-4"/></svg>
            <select name="mode" aria-label="Permissions" aria-describedby="launch-help"></select>
        </label>
        <button type="submit" class="session-icon-button" aria-label="New session" title="New session" disabled><svg class="control-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12h14M12 5v14"/></svg></button>
    </div>
    <small id="launch-help" hidden></small>
</form>
<p class="session-operation-status" role="status"></p>`

const sessionStateIcon = `<svg viewBox="0 0 10 10" aria-hidden="true"><circle cx="5" cy="5" r="3.5"/></svg>`

const themeCSS = `        :root {
            --bg: #0b0f19;
            --surface: #141c2e;
            --surface-hover: #1a253d;
            --surface-border: #22304d;
            --agent-bubble: #172138;
            --user-bubble: #1e3a5f;
            --accent: #38bdf8;
            --accent-dim: rgba(56, 189, 248, 0.12);
            --success: #10b981;
            --danger: #ef4444;
            --warning: #f59e0b;
            --text: #f8fafc;
            --text-dim: #94a3b8;
        }
`

const composerCSS = `        .input-pill-box {
            display: flex;
            align-items: center;
            background: var(--surface);
            border: 1px solid var(--surface-border);
            border-radius: 26px;
            padding: 4px 6px 4px 16px;
            gap: 8px;
            transition: border-color 0.2s, box-shadow 0.2s;
        }
        .input-pill-box:focus-within { border-color: var(--accent); }
        .input-pill-box.awaiting-reply {
            border-color: var(--warning);
            box-shadow: 0 0 12px rgba(245, 158, 11, 0.28);
        }
        .chat-input {
            flex: 1;
            background: transparent;
            border: none;
            color: #fff;
            font-size: 16px !important; /* Prevents auto-zoom and focus jump on iOS */
            outline: none;
            padding: 8px 0;
            -webkit-appearance: none;
        }
        .chat-input::placeholder { color: var(--text-dim); font-size: 0.9rem; }
        .btn-send-round {
            width: 36px;
            height: 36px;
            border-radius: 50%%;
            background: var(--accent);
            color: #0b0f19;
            border: none;
            display: flex;
            align-items: center;
            justify-content: center;
            font-size: 18px;
            font-weight: bold;
            cursor: pointer;
            flex-shrink: 0;
            touch-action: manipulation;
            transition: transform 0.1s active, opacity 0.2s;
        }
        .btn-send-round:active { transform: scale(0.92); opacity: 0.9; }
`

const workspaceCSS = `
        .has-linked:not(.terminal-mode) > :is(.activity-view,.active-question,.bottom-bar,.chat-footer) { display:none !important; }
        body:has(.mobile-session.terminal-mode) #filter, .terminal-mode > #linkedChat, .terminal-mode .session-toolbar #filter, #filter[hidden], .permission-toggle[hidden] { display:none; }
        .session-icon-button:disabled { opacity:.45;cursor:default; }
        .sidebar-action {
            display:flex;align-items:center;gap:10px;min-height:44px;padding:0 8px;
            font-size:.875rem;font-weight:500;cursor:pointer;border-radius:8px;
            color:var(--text);text-decoration:none;list-style:none;
        }
        .sidebar-action > span:first-of-type { flex:1; }
        .sidebar-action .control-icon { color:var(--text-dim);width:18px;height:18px; }
        .sidebar-action:hover, .sidebar-action:focus-within { background:var(--surface-hover); }
        .sidebar-action:focus-visible { outline:2px solid var(--accent);outline-offset:-2px; }
        .sidebar-action:hover .control-icon, #setup[open] summary svg:first-child { color:var(--accent); }
        #pendingCount:not([hidden]) {
            color:var(--bg);background:var(--warning);border-radius:6px;min-width:20px;
            padding:2px 6px;text-align:center;font-size:.75rem;font-weight:650;font-variant-numeric:tabular-nums;
        }
        #setup small { display:block;margin:0 8px 8px;color:var(--text-dim);font-size:.8125rem;line-height:1.5; }
        #setup .session-create { flex-wrap:nowrap;gap:0;padding:0 0 4px 8px; }
        #setup summary::-webkit-details-marker { display:none; }
        #setup[open] summary svg:last-child { transform:rotate(180deg); }
        #setup select { flex:1;min-width:0; }
        .mobile-header { gap: 8px; padding: max(4px, env(safe-area-inset-top)) 10px 4px; }
        .mobile-version { flex-shrink: 0; color: var(--text-dim); font-size: 0.7rem; }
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
            width: min(328px, 96%%);
            max-height: min(76dvh, 46rem);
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
        .telegram-toggle:has(:disabled) { cursor:default; }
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
        .session-create, .session-row {
            display: flex;
            gap: 6px;
            align-items: center;
        }
        .session-create { padding:0 8px 10px; flex-wrap:wrap; }
        .session-tools { display:flex;align-items:center;width:100%%;gap:2px;min-width:0; }
        .control-icon { width:20px;height:20px;fill:none;stroke:currentColor;stroke-width:1.75;stroke-linecap:round;stroke-linejoin:round;flex:none; }
        .icon-select:not([hidden]) {
            position:relative;display:grid;place-items:center;flex:0 0 44px;height:44px;
            border-radius:8px;color:var(--text-dim);cursor:pointer;
        }
        .icon-select select {
            position:absolute;inset:0;width:100%%;height:100%%;opacity:0;cursor:pointer;font-size:1rem;
        }
        .icon-select:hover, .icon-select:has(option:checked:not([value=""])) {
            color:var(--accent);background:var(--accent-dim);
        }
        .icon-select:focus-within { outline:2px solid var(--accent);outline-offset:-2px; }
        .icon-select:has(:disabled) { opacity:.55;cursor:default; }
        .session-create .icon-select select { opacity:0;font-size:1rem; }
        .session-tools > select, #setup select { height:44px;text-overflow:ellipsis; }
        .session-create button.session-icon-button { height:44px;width:44px;padding:0;background:transparent;border-color:transparent; }
        .session-tools button[type=submit].session-icon-button { background:var(--accent);color:var(--bg); }
        .session-tools button[type=submit]:enabled:hover { filter:brightness(1.1); }
        #setup button.session-icon-button:enabled:hover { background:var(--surface-hover); }
        .session-tools select[name=agent] { flex:1 1 0; }
        .session-sidebar { overflow-y:auto; }
        .session-sidebar .session-list { min-height:64px;scrollbar-color:var(--surface-border) transparent; }

        #launch-help { width:100%%; color:var(--text-dim); line-height:1.4; font-size:0.75rem; }
        #launch-help[data-risk="true"] { color:#fbbf24; }
        .permission-dialog {
            box-sizing:border-box; width:min(430px, calc(100vw - 24px)); max-height:88dvh;
            margin:auto; padding:16px 20px 20px; overflow:auto; overscroll-behavior:contain;
            color:var(--text); background:var(--surface); border:1px solid var(--surface-border);
            border-radius:16px; text-align:left; font:inherit; white-space:normal;
            box-shadow:0 12px 40px rgba(0,0,0,0.35);
        }
        .permission-dialog::backdrop { background:rgba(2,6,16,0.68); }
        .permission-head { display:flex; justify-content:space-between; align-items:center; }
        .permission-head h2, .permission-dialog h3 { font-weight:600; line-height:1.3; margin:0; color:var(--text); }
        .permission-head h2 { font-size:1.1rem; }
        .permission-dialog h3 { font-size:0.94rem; border-top:1px solid var(--surface-border); padding-top:16px; margin:16px 0 5px; }
        .permission-dialog p { margin:0; font-size:0.85rem; line-height:1.5; color:var(--text-dim); overflow-wrap:anywhere; }
        .chat-model:not([hidden]) { display:grid;grid-template-columns:auto minmax(0,1fr);align-items:center;gap:8px;margin:12px 0;font-size:.875rem; }
        .chat-model label { display:flex;align-items:center;gap:8px;white-space:nowrap; }
        .chat-model label svg { color:var(--accent); }
        .chat-model p { grid-column:1/-1; }
        @media(max-width:420px) { .chat-model label span { display:none; } }
        .chat-model select { min-width:0;width:100%%;min-height:44px;background:var(--bg);color:var(--text);border:1px solid var(--surface-border);border-radius:8px;font-size:1rem;padding:8px; }
        .chat-model select:focus-visible { outline:2px solid var(--accent); }
        .permission-screen { margin:14px 0 0; padding:10px; white-space:pre-wrap; overflow-wrap:anywhere; overflow:auto; max-height:25dvh; font:0.78rem/1.5 monospace; background:var(--bg); border-radius:8px; }
        .permission-actions { display:grid; gap:8px; margin-top:16px; }
        .permission-actions button {
            cursor:pointer; padding:10px 12px; min-height:44px; font:inherit; font-size:0.9rem;
            color:var(--text); background:var(--bg); border:1px solid var(--surface-border); border-radius:9px;
        }
        .permission-actions button:hover, .permission-actions .primary { border-color:var(--accent); color:var(--accent); }
        .permission-actions button:disabled { opacity:0.6; cursor:default; }
        .permission-actions .mode-option { text-align:left; font-weight:600; }
        .mode-option small { display:block; margin-top:4px; font-weight:400; line-height:1.4; color:var(--text-dim); }
        .permission-actions .current-mode { color:var(--success); border-color:var(--success); }
        .permission-actions.review-tools { display:flex; gap:0; margin:12px 0; border-block:1px solid var(--surface-border); }
        .review-tools button { flex:1; min-width:0; display:flex; gap:5px; align-items:center; justify-content:center; border:0; padding:4px 1px; font-size:.8rem; background:transparent; }
        .review-tools svg { width:17px; height:17px; fill:none; stroke:var(--accent); stroke-width:1.75; stroke-linejoin:round; stroke-linecap:round; }
        .review-tools button[data-ready] { color:var(--accent); font-weight:600; }
        .review-body { display:grid; gap:12px; min-width:0; grid-template-columns:minmax(0,1fr); margin-top:10px; }
        .review-body .permission-actions { margin:0; grid-template-columns:repeat(auto-fit,minmax(min(126px,100%%),1fr)); }
        .review-body :is(canvas,video) { display:block; max-width:100%%; max-height:40dvh; margin:auto; }
        .review-body :is(select,textarea) { box-sizing:border-box; width:100%%; min-width:0; border:1px solid var(--surface-border); border-radius:9px; font:inherit; font-size:1rem; line-height:1.45; color:var(--text); background:var(--bg); padding:10px; }
        .review-body input[type=range] { width:100%%; margin:0; height:36px; accent-color:var(--accent); }
        .review-body label { display:grid; gap:5px; color:var(--text-dim); font-size:.85rem; }
        .review-body a { color:var(--accent); text-underline-offset:3px; justify-self:start; }
        .review-frames { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:8px; }
        .review-frames button { display:grid; gap:5px; cursor:pointer; padding:0; border:0; background:none; color:var(--text); font:inherit; font-size:.8rem; font-variant-numeric:tabular-nums; }
        .review-frames canvas { border-radius:5px; max-height:18dvh; }
        .review-body [hidden] { display:none; }
        .review-body output { font-size:.85rem; color:var(--accent); font-variant-numeric:tabular-nums; overflow-wrap:anywhere; }
        .review-body output[data-error] { color:#fca5a5; }
        .permission-result:not(:empty) { margin-top:12px; }
        .permission-result[data-error="true"] { color:#fca5a5; }
        @media(max-width:520px) {
            .permission-dialog { margin:auto auto 8px; padding-bottom:max(18px,env(safe-area-inset-bottom)); }
            .mobile-version { display:none; }
        }
        .session-create select, .session-create button {
            min-height: 38px;
            min-width: 0;
            border: 1px solid var(--surface-border);
            border-radius: 8px;
            padding: 5px 8px;
            color: var(--text);
            background: var(--surface);
            font: inherit;
            font-size: 0.81rem;
        }
        .session-create select { flex: 1; }
        .session-create button { color: var(--accent); cursor: pointer; }
        .session-create :disabled, .session-close:disabled { opacity: 0.55; cursor: default; }
        .session-operation-status {
            margin: 0 8px;
            color: var(--text-dim);
            font-size: 0.81rem;
        }
        .session-operation-status:empty { display: none; }
        .session-operation-status[data-error="true"] { color: #fca5a5; }
        .session-row .session-choice { flex: 1; min-width: 0; }
        .session-row :is(.session-close,.session-history) { flex: 0 0 44px; width: 44px; height: 44px; }
        .session-preferences {
            flex-shrink: 0;
            margin-top: 8px;
            padding: 4px 0 0;
            border-top: 1px solid var(--surface-border);
        }
        .session-preferences:empty { display:none; }
        .session-preference-status {
            margin: 0 8px 4px 36px;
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
            overflow-anchor: none;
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
        .terminal-preview { flex: none; min-width: 0; color: var(--text); }
        .terminal-preview .preview-title {
            position: sticky;
            top: 0;
            display: flex;
            align-items: baseline;
            gap: 10px;
            padding: 8px 0;
            background: var(--surface);
            color: var(--accent);
            font-size: 0.8125rem;
            font-weight: 600;
            white-space: nowrap;
        }
        .terminal-preview .preview-title span {
            overflow: hidden;
            text-overflow: ellipsis;
            color: var(--text-dim);
            font-weight: 400;
        }
        .terminal-preview pre {
            margin: 6px 0 0;
            white-space: pre-wrap;
            overflow-wrap: anywhere;
            font: 0.8125rem/1.55 ui-monospace, monospace;
            tab-size: 4;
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
        .conversation-message.terminal, .conversation-message.action {
            background: var(--surface);
            border-radius: 10px;
            align-self: stretch;
            width: auto;
        }
        .conversation-message.action .conversation-meta,
        .conversation-message.terminal .conversation-meta { color: var(--text-dim); }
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
        .conversation-footer {
            display: flex;
            justify-content: flex-end;
            align-items: center;
            gap: 4px;
            margin-top: 4px;
        }
        .conversation-times {
            display: flex;
            flex-wrap: wrap;
            justify-content: flex-end;
            column-gap: 8px;
        }
        .conversation-footer .conversation-time { margin: 0; }
        .conversation-copy {
            display: inline-grid;
            place-items: center;
            width: 28px;
            height: 28px;
            padding: 0;
            border: 0;
            border-radius: 6px;
            background: transparent;
            color: var(--text-dim);
            cursor: pointer;
        }
        .conversation-copy:hover, .conversation-copy:focus-visible {
            background: var(--surface-hover);
            color: var(--text);
        }
        .conversation-copy:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
        .conversation-copy[data-state="copied"] { color: var(--success); }
        .conversation-copy[data-state="failed"] { color: var(--danger); }
        .conversation-copy svg {
            width: 15px;
            height: 15px;
            fill: none;
            stroke: currentColor;
            stroke-width: 1.75;
            stroke-linecap: round;
            stroke-linejoin: round;
        }
        .conversation-copy-status, .conversation-copy-buffer {
            position: fixed;
            inset: 0 auto auto 0;
            width: 1px;
            height: 1px;
            padding: 0;
            border: 0;
            overflow: hidden;
            clip-path: inset(50%%);
            white-space: nowrap;
        }
        @media (pointer: coarse) {
            .conversation-copy { width: 36px; height: 36px; }
        }
        .conversation-text { white-space: pre-wrap; overflow-wrap: anywhere; }
        .conversation-attachments {
            display: grid;
            gap: 6px;
            margin-top: 6px;
        }
        .conversation-attachments a {
            display: block;
            width: fit-content;
            max-width: 100%%;
            color: var(--accent);
        }
        .conversation-attachments img {
            display: block;
            width: auto;
            height: auto;
            max-width: 100%%;
            max-height: min(60dvh, 30rem);
            object-fit: contain;
            border-radius: 8px;
        }
        .conversation-text a { color: var(--accent); text-decoration: underline; text-underline-offset: 0.14em; }
        .conversation-text a:focus-visible { outline: 2px solid currentColor; outline-offset: 2px; }
        .project-file {
            display: inline-flex;
            flex-wrap: wrap;
            align-items: center;
            gap: 4px 12px;
            max-width: 100%%;
            overflow-wrap: anywhere;
        }
        .project-file img { display: block; max-width: 100%%; max-height: 15rem; border-radius: 8px; margin-block: 4px; }
        .project-file a { max-width: 100%%; padding-block: 6px; }
        .project-file a + a, .project-file button { font: inherit; font-size: 0.8rem; }
        .project-file button {
            border: 1px solid var(--surface-border);
            border-radius: 8px;
            color: var(--accent);
            background: var(--surface);
            padding: 8px 10px;
            cursor: pointer;
        }
        .conversation-message.has-table {
            width: min(100%%, 72ch);
            max-width: 100%%;
        }
        .has-table .conversation-text { container-type: inline-size; }
        .conversation-text > * { margin: 0; }
        .conversation-text > * + * { margin-top: 0.65rem; }
        .conversation-text > :is(h1, h2, h3, h4, h5, h6) { font-size: 1em; font-weight: 700; }
        .conversation-text > :is(ul, ol) { padding-inline-start: 1.4em; }
        .conversation-text code { font: 0.9em var(--mono, monospace); background: var(--surface); }
        .conversation-text > pre {
            padding: 8px 10px;
            overflow-x: auto;
            white-space: pre;
            border: 1px solid var(--surface-border);
            border-radius: 6px;
            background: var(--surface);
        }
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
        a.review-terminal:not([hidden]) {
            display:inline-flex;align-items:center;gap:8px;min-height:44px;
            font-size:.875rem;font-weight:600;text-decoration:none;
        }
        a.review-terminal:hover { text-decoration:underline; }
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
        @media (max-width: 720px) {
            .raw-output { white-space: pre-wrap; overflow-wrap: anywhere; }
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
            white-space: pre-wrap;
            overflow-wrap: anywhere;
            font: inherit;
            line-height: 1.35;
            caret-color: var(--accent);
        }
        .session-send, .session-clear {
            width: auto;
            min-width: 58px;
            height: 44px;
            padding: 0 10px;
            border-radius: 8px;
            font-size: 0.8125rem;
            flex-shrink: 0;
        }
        .session-clear {
            min-width: 44px;
            border: 0;
            background: transparent;
            color: var(--text-dim);
            font-family: inherit;
            font-weight: 600;
            cursor: pointer;
        }
        .voice-meter, .is-recording :is(.session-attach, .session-draft, .session-clear, .session-send) { display: none; }
        .is-recording .voice-meter {
            display: flex;
            align-items: center;
            gap: 10px;
            flex: 1;
            min-width: 0;
            height: 44px;
            font-variant-numeric: tabular-nums;
            font-weight: 600;
            color: var(--text);
        }
        .voice-meter::before {
            content: "";
            flex: 0 0 9px;
            height: 9px;
            border-radius: 50%%;
            background: #ef4444;
        }
        .voice-wave {
            display: flex;
            align-items: center;
            justify-content: flex-end;
            flex: 1;
            overflow: hidden;
            gap: 3px;
            color: var(--accent);
        }
        .voice-wave i {
            flex: 0 0 3px;
            height: 3px;
            border-radius: 2px;
            background: currentColor;
        }
        .session-mic {
            flex: 0 0 44px;
            height: 44px;
            display: grid;
            place-items: center;
            color: var(--accent);
            background: transparent;
            border: 0;
            border-radius: 8px;
            cursor: pointer;
        }
        .session-mic[aria-pressed="true"] { color: #052e25; background: #34d399; border-radius: 50%%; }
        .session-mic:not([data-busy]) .cancel-transcription, .session-mic[data-busy] .finish-recording,
        .session-mic[aria-pressed="false"] svg > path, .session-mic[aria-pressed="true"] g { display: none; }
        .session-mic:focus-visible { outline: 2px solid var(--accent); }
        .session-mic:disabled { opacity: 0.5; cursor: default; }
        .session-clear:hover:not(:disabled) { background: var(--surface-hover); color: var(--text); }
        :is(.session-send, .session-clear):disabled { opacity: 0.5; cursor: default; }
        :is(.mobile-session, .chat-panel):not(.terminal-mode) :is(.quick-chips, .quick-actions) { display: none; }
        .session-attach, .session-stop, .session-files button {
            display: flex;
            align-items: center;
            justify-content: center;
            height: 44px;
            flex: none;
            background: transparent;
            color: var(--text-dim);
            border: 0;
            border-radius: 8px;
            cursor: pointer;
            font: inherit;
        }
        .session-attach { width: 44px; margin-left: -8px; }
        .session-attach:disabled, .session-files button:disabled { opacity: .5; cursor: default; }
        :is(.session-attach, .session-stop, .session-files button):hover:not(:disabled) {
            color: var(--accent);
            background: var(--surface-hover);
        }
        :is(.session-attach, .session-stop, .session-files button):focus-visible {
            outline: 2px solid var(--accent);
            outline-offset: -2px;
        }
        .session-files, .session-sharing {
            display: flex;
            align-items: center;
            gap: 8px;
            max-width: 820px;
            min-width: 0;
            margin: 0 auto 6px;
            font-size: .8125rem;
            color: var(--text-dim);
        }
        .session-files { overflow-x: auto; }
        .session-files button {
            max-width: min(230px, 85%%);
            gap: 8px;
            padding: 0 10px;
            color: var(--text);
            background: var(--surface);
        }
        .session-files span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
        .session-files svg { flex: none; }
        .session-sharing { justify-content: space-between; }
        .session-stop { color: var(--accent); }
        .session-files:empty, .session-sharing:has(span:empty), .session-stop[hidden] { display: none; }
        @media (max-width: 520px) {
            .input-pill-box, .chat-input-pill { gap: 2px; padding-inline: 4px 6px; }
            .session-attach { margin: 0; }
            .session-clear:disabled, .session-draft:placeholder-shown ~ .session-clear { display: none; }
            .session-clear, .session-send { min-width: 48px; padding-inline: 6px; }
        }
        .composer-meta {
            display: flex;
            align-items: baseline;
            flex-wrap: wrap;
            justify-content: space-between;
            gap: 8px;
            max-width: 820px;
            margin: 5px auto 0;
            color: var(--text-dim);
            font-size: 0.7rem;
        }
        .composer-meta [data-error="true"] { color: #fca5a5; }
        .session-restore {
            border: 0;
            padding: 4px 0;
            background: transparent;
            color: var(--accent);
            font: inherit;
            text-decoration: underline;
            cursor: pointer;
        }
        :is(.session-choice, .session-icon-button, .session-send, .session-clear, .session-restore, .activity-scroll, .raw-output):focus-visible {
            outline: 2px solid var(--accent);
            outline-offset: -2px;
        }
        @media (max-width: 760px) {
            .mobile-header { padding-inline: 8px; }
            body:has(#sectionSentinel.active) { padding: 8px; }
            body:has(#sectionSentinel.active) > header { gap: 6px; margin-bottom: 8px; padding-bottom: 8px; }
        }
`

const draftScript = `// Only text tied to an identified conversation can survive a reload.
// Keep a bounded, per-tab history. Storage may be disabled or full.
function tabDraft(key, value) {
    if (!key) return;
    try {
        const name = 'guaita.drafts.v1';
        const now = Date.now();
        const rows = JSON.parse(sessionStorage.getItem(name) || '[]').filter(row =>
            typeof row.text === 'string' && row.expires > now);
        const saved = rows.find(row => row.key === key);
        const next = rows.filter(row => row.key !== key);
        if (value?.text) next.unshift({key, ...value, expires:now+3600000});
        if (value !== undefined || !saved) sessionStorage.setItem(name,JSON.stringify(next.slice(0,12)));
        return saved;
    } catch {}
}

`

const workspaceScript = attachmentScript + draftScript + `
    /* session-chat.js */
    // One selection per browser document, shared by polling and WebSocket.
    const workspaceView = typeof window === 'undefined' ? '' :
        Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2,'0')).join('');
    function viewURL(path) {
        if (!workspaceView) return path;
        const params = new URLSearchParams({view:workspaceView});
        if (typeof history.state?.pane === 'string') params.set('initialPane',history.state.pane);
        return path + '?' + params;
    }
    function setSessionState(element, text, color, state = '') {
        const label = element.querySelector('span');
        if (label.textContent !== text) label.textContent = text;
        element.title = text;
        element.style.color = color;
        element.dataset.state = state;
    }

    function renderActivityImages(message, session, images) {
        message.querySelector('.conversation-attachments')?.remove();
        if (!images?.length || !/^[a-f0-9]{32}$/.test(session || '')) return;
        const gallery = document.createElement('div');
        gallery.className = 'conversation-attachments';
        for (const id of images) {
            if (!/^[a-f0-9]{64}$/.test(id)) continue;
            const link = document.createElement('a');
            link.href = '/api/activity/image/' + session + '/' + id;
            link.target = '_blank';
            link.rel = 'noopener noreferrer';
            const image = document.createElement('img');
            image.alt = 'Conversation attachment';
            image.loading = 'lazy';
            image.decoding = 'async';
            image.src = link.href;
            link.appendChild(image);
            gallery.appendChild(link);
        }
        if (gallery.childElementCount) message.querySelector('.conversation-footer').before(gallery);
    }

    function updatePromptOptions(container, data, createButton) {
        const signature = JSON.stringify([data.question_id, data.prompt_options]);
        if (container.firstChild && signature === container.dataset.options) return;
        container.dataset.options = signature;
        if (data.interaction?.input === 'multi_choice') {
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
        container.dataset.copyText = text;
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

    function projectFileLink(file, label) {
        const group = document.createElement('span');
        group.className = 'project-file';
        const url = viewURL('/api/activity/file/' + file.id);
        const link = document.createElement('a');
        link.href = url;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        link.title = file.name + ' · ' + Math.ceil(file.size / 1024) + ' KB';
        link.textContent = label || file.name;
        group.append(link);
        const image = file.type.startsWith('image/');
        if (image) {
            const preview = document.createElement('img');
            preview.alt = file.name;
            preview.loading = 'lazy';
            preview.src = url;
            link.prepend(preview);
        }
        if (image || file.type === 'application/pdf') {
            const download = document.createElement('a');
            download.download = file.name;
            download.href = url + (workspaceView ? '&download' : '?download');
            download.textContent = 'Download';
            group.append(download);
        } else {
            link.download = file.name;
        }
        if (navigator.share && navigator.canShare) {
            const button = document.createElement('button');
            button.type = 'button';
            button.textContent = 'Share';
            // Keep the final share call inside a fresh tap when a slow fetch
            // outlives the browser's transient user activation.
            let ready;
            button.onclick = async () => {
                button.disabled = true;
                try {
                    if (!ready) {
                        button.textContent = 'Preparing…';
                        const response = await fetch(url);
                        if (!response.ok) throw new Error();
                        ready = new File([await response.blob()], file.name, {type: file.type});
                        if (!navigator.canShare({files:[ready]})) {
                            button.remove();
                            return;
                        }
                        if (!navigator.userActivation?.isActive) {
                            button.textContent = 'Tap to share';
                            return;
                        }
                    }
                    await navigator.share({files:[ready]});
                    button.textContent = 'Share';
                } catch (error) {
                    button.textContent = error.name === 'AbortError' ? 'Share' : 'Retry share';
                } finally {
                    if (button.textContent !== 'Tap to share') ready = null;
                    button.disabled = false;
                }
            };
            group.append(button);
        }
        return group;
    }

    function readMarkdownTable(lines, start) {
        const cells = line => line.trim().replace(/^\||\|$/g, '').split('|').map(cell => cell.trim());
        const rule = lines[start + 1];
        if (!rule?.includes('|') || !lines[start].includes('|')) return null;
        const headers = cells(lines[start]);
        const separators = cells(rule);
        if (headers.length < 2 || headers.length !== separators.length || !separators.every(cell => /^:?-{3,}:?$/.test(cell))) return null;
        const rows = [];
        let end = start + 2;
        while (lines[end]?.includes('|')) {
            const row = cells(lines[end]);
            if (row.length !== headers.length) break;
            rows.push(row);
            end++;
        }
        return rows.length ? {headers, rows, end} : null;
    }

    function renderTerminalTable({ headers, rows }, files) {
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
                    renderInlineMarkdown(cell, value, files);
                    row.appendChild(cell);
                });
            }
        }
        return table;
    }

    function renderInlineMarkdown(node, text, files) {
        const part = /\x60([^\x60\n]+)\x60|\*\*([^*\n]+)\*\*|__([^_\n]+)__|\*([^*\n]+)\*|!?\[([^\]\n]*)\]\(([^\n]*?)\)(?=$|[\s|.,;!*])/gi;
        let offset = 0;
        const appendText = value => {
            const span = document.createElement('span');
            let start = 0;
            if (files) {
                for (const token of value.matchAll(/(?:^|\s)([^\s|<>\x60\[\]()]+)/g)) {
                    const path = token[1].replace(/[.,;!]+$/, '');
                    const file = files.get(path);
                    if (!file) continue;
                    const index = token.index + token[0].length - token[1].length;
                    renderConversationText(span, value.slice(start, index));
                    node.append(...span.childNodes, projectFileLink(file, file.name));
                    start = index + path.length;
                }
            }
            renderConversationText(span, value.slice(start));
            node.append(...span.childNodes);
        };
        for (const match of text.matchAll(part)) {
            appendText(text.slice(offset, match.index));
            let element;
            const file = files?.get(match[6] || match[1]);
            if (file) {
                element = projectFileLink(file, match[5]);
            } else if (match[6] && /^https?:\/\/\S+$/i.test(match[6])) {
                element = document.createElement('a');
                element.href = match[6];
                element.target = '_blank';
                element.rel = 'noopener noreferrer';
                element.textContent = match[5] || match[6];
            } else if (match[6] !== undefined) {
                element = document.createTextNode(match[0]);
            } else {
                element = document.createElement(match[1] ? 'code' : match[4] ? 'em' : 'strong');
                element.textContent = match[1] || match[2] || match[3] || match[4];
            }
            node.appendChild(element);
            offset = match.index + match[0].length;
        }
        appendText(text.slice(offset));
    }

    function renderObservedReply(container, text, files) {
        container.dataset.copyText = text;
        const lines = terminalLines(text);
        const fragment = document.createDocumentFragment();
        const listItem = /^ {0,3}(?:([-+*])|(\d+)[.)])\s+(.+)$/;
        const fence = /^ {0,3}(\x60{3,}|~{3,})\s*([^\s\x60~]*)\s*$/;
        let hasTable = false;
        let paragraph = [];
        const flush = () => {
            if (!paragraph.length) return;
            const node = document.createElement('p');
            renderInlineMarkdown(node, paragraph.join('\n'), files);
            fragment.appendChild(node);
            paragraph = [];
        };
        for (let index = 0; index < lines.length; index++) {
            const line = lines[index];
            const opening = fence.exec(line);
            const heading = /^ {0,3}(#{1,6}) (.+)$/.exec(line);
            const table = readMarkdownTable(lines, index) || readTerminalTable(lines, index);
            const first = listItem.exec(line);
            if (!line.trim()) {
                flush();
            } else if (opening) {
                flush();
                const body = [];
                const marker = opening[1];
                while (index + 1 < lines.length) {
                    const next = lines[++index];
                    const closing = fence.exec(next);
                    if (closing && !closing[2] && closing[1][0] === marker[0] && closing[1].length >= marker.length) break;
                    body.push(next);
                }
                const pre = document.createElement('pre');
                const code = document.createElement('code');
                code.textContent = body.join('\n');
                pre.appendChild(code);
                fragment.appendChild(pre);
            } else if (table) {
                flush();
                fragment.appendChild(renderTerminalTable(table, files));
                hasTable = true;
                index = table.end - 1;
            } else if (heading) {
                flush();
                const node = document.createElement('h' + heading[1].length);
                renderInlineMarkdown(node, heading[2], files);
                fragment.appendChild(node);
            } else if (first) {
                flush();
                const list = document.createElement(first[2] ? 'ol' : 'ul');
                if (first[2]) list.start = Number(first[2]);
                for (; index < lines.length; index++) {
                    const item = listItem.exec(lines[index]);
                    if (!item || Boolean(item[2]) !== Boolean(first[2])) break;
                    const entry = document.createElement('li');
                    const body = [item[3]];
                    while (index + 1 < lines.length && /^ {2,}\S/.test(lines[index + 1]) && !listItem.test(lines[index + 1])) {
                        body.push(lines[++index].slice(2));
                    }
                    renderInlineMarkdown(entry, body.join('\n'), files);
                    list.appendChild(entry);
                }
                fragment.appendChild(list);
                index--;
            } else {
                paragraph.push(line);
            }
        }
        flush();
        container.parentElement.classList.toggle('has-table', hasTable);
        container.replaceChildren(fragment);
    }

    function createScrollTracker(el, jumpButton, anchorMessages = false) {
        let pinned = true;
        let lastTop = el.scrollTop;
        let touching = false;
        const pendingMutate = [];
        const bottomPadding = anchorMessages && typeof getComputedStyle === 'function'
            ? Number.parseFloat(getComputedStyle(el).paddingBottom) || 0 : 0;
        const jumpThreshold = Math.max(15, bottomPadding + 1);

        function remainingScroll() {
            return el.scrollHeight - Math.max(0, el.scrollTop) - el.clientHeight;
        }

        function updateJumpButton() {
            if (jumpButton) jumpButton.style.display = el.clientHeight && remainingScroll() > jumpThreshold ? 'block' : 'none';
        }

        function trackUserScroll() {
            if (!el.clientHeight) return;
            const top = Math.max(0, el.scrollTop);
            if (top !== lastTop) {
                pinned = top >= lastTop && remainingScroll() <= 15;
                lastTop = top;
            }
            updateJumpButton();
        }

        function scrollToBottom() {
            pinned = true;
            el.scrollTop = el.scrollHeight;
            lastTop = el.scrollTop;
            updateJumpButton();
        }

        function apply(mutate) {
            trackUserScroll();
            const top = el.scrollTop;
            const anchors = [];
            if (!pinned && anchorMessages && el.clientHeight) {
                const viewport = el.getBoundingClientRect();
                for (const row of el.children) {
                    if (!row.getClientRects().length) continue;
                    const rect = row.getBoundingClientRect();
                    if (rect.top >= viewport.bottom) break;
                    if (rect.bottom > viewport.top) anchors.push([row, rect.top - viewport.top]);
                }
            }
            mutate();
            if (!el.clientHeight) return;
            if (pinned) {
                if (el.scrollHeight - el.scrollTop > el.clientHeight) scrollToBottom();
            } else {
                const anchor = anchors.find(([row]) => row.parentElement === el && row.getClientRects().length);
                const offset = anchor ? anchor[0].getBoundingClientRect().top - el.getBoundingClientRect().top - anchor[1] : 0;
                const nextTop = anchor ? el.scrollTop + offset : top;
                if (Math.abs(el.scrollTop - nextTop) >= 1) el.scrollTop = nextTop;
            }
            lastTop = el.scrollTop;
            updateJumpButton();
        }

        function show() {
            if (pinned && !touching && el.clientHeight) {
                scrollToBottom();
            } else {
                lastTop = el.scrollTop;
                updateJumpButton();
            }
        }

        el.addEventListener('scroll', trackUserScroll, { passive: true });
        el.addEventListener('wheel', event => {
            if (event.deltaY >= 0 || !el.scrollTop) return;
            pinned = false;
        }, { passive: true });
        el.addEventListener('touchstart', () => { touching = true; }, { passive: true });
        const endTouch = event => {
            if (event.touches.length) return;
            touching = false;
            if (pendingMutate.length) apply(() => {
                for (const { mutate } of pendingMutate.splice(0)) mutate();
            });
        };
        el.addEventListener('touchend', endTouch, { passive: true });
        el.addEventListener('touchcancel', endTouch, { passive: true });
        jumpButton?.addEventListener('click', scrollToBottom);
        if (typeof ResizeObserver === 'function') new ResizeObserver(show).observe(el);

        return {
            update(mutate, coalesce = true) {
                if (!touching) {
                    apply(mutate);
                } else if (coalesce && pendingMutate.at(-1)?.coalesce) {
                    pendingMutate.at(-1).mutate = mutate;
                } else {
                    pendingMutate.push({ mutate, coalesce });
                }
            },
            show,
            scrollToBottom
        };
    }

    function isGuardedQuestion(data) {
        return ['choice', 'multi_choice'].includes(data.interaction?.input);
    }

    function activityPromptKey(data) {
        return JSON.stringify([data.interaction?.id, data.prompt_type, data.prompt_text,
            data.prompt_options?.map(option => [option.key, option.label])]);
    }

    function hasActiveQuestion(data) {
        return data.waiting && (Boolean(data.interaction) || ['question', 'terminal_review'].includes(data.prompt_type));
    }

    function captureUnavailable(data) {
        return Boolean(data.panes?.some(pane => pane.pane_id === data.pane_id && pane.capture_missing));
    }

    function reviewLabel(data) {
        if (data.native_request) return 'Answer in Requests';
        switch (data.interaction?.state) {
            case 'sending': return 'Sending response…';
            case 'advanced': return 'Answered · Waiting for terminal';
            case 'unconfirmed': return 'Delivery unconfirmed';
            default: return 'Review in Terminal';
        }
    }

    function activeQuestionText(data) {
        if (data.interaction?.state === 'sending') return 'Waiting for the agent to confirm your response.';
        if (data.interaction?.state === 'unconfirmed') return 'The agent did not confirm the response. Review the current prompt in Terminal.';
        if (data.interaction?.state === 'advanced') return 'Response accepted. Waiting for the terminal to refresh.';
        const text = data.prompt_text || 'This session needs your input.';
        if (data.prompt_type === 'pending_question' && data.question_id) {
            return text.replace(/ Press Shift\+Left in Codex to open the question form\.$/, '');
        }
        return text;
    }

    const conversationClock = new Intl.DateTimeFormat(undefined, {
        hour: '2-digit', minute: '2-digit', hourCycle: 'h23'
    });

    function setConversationTime(time, at, label) {
        time.hidden = false;
        time.dateTime = at.toISOString();
        time.textContent = label + ' ' + conversationClock.format(at);
        time.title = label + ' ' + at.toLocaleString();
    }

    async function copyConversationText(text) {
        try {
            if (navigator.clipboard?.writeText) {
                await navigator.clipboard.writeText(text);
                return true;
            }
        } catch {
            // Browsers may deny the Clipboard API and still allow copying a selection.
        }
        const buffer = document.createElement('textarea');
        buffer.className = 'conversation-copy-buffer';
        buffer.value = text;
        buffer.readOnly = true;
        const focused = document.activeElement;
        document.body.appendChild(buffer);
        try {
            buffer.select();
            buffer.setSelectionRange(0, buffer.value.length);
            return document.execCommand('copy');
        } catch {
            return false;
        } finally {
            buffer.remove();
            focused?.focus({ preventScroll: true });
        }
    }

    function createConversationFooter(content) {
        const footer = document.createElement('div');
        footer.className = 'conversation-footer';
        const times = document.createElement('div');
        times.className = 'conversation-times';
        for (const kind of ['sent', 'seen']) {
            const time = document.createElement('time');
            time.className = 'conversation-time';
            time.dataset.time = kind;
            time.hidden = true;
            times.appendChild(time);
        }
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'conversation-copy';
        button.title = 'Copy message';
        button.setAttribute('aria-label', 'Copy message');
        const svgNamespace = 'http://www.w3.org/2000/svg';
        const icon = document.createElementNS(svgNamespace, 'svg');
        icon.setAttribute('viewBox', '0 0 24 24');
        icon.setAttribute('aria-hidden', 'true');
        const shape = document.createElementNS(svgNamespace, 'path');
        const copyPath = 'M8 8V5a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-3M5 8h9a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2Z';
        shape.setAttribute('d', copyPath);
        icon.appendChild(shape);
        button.appendChild(icon);
        const status = document.createElement('span');
        status.className = 'conversation-copy-status';
        status.setAttribute('role', 'status');
        let reset;
        let attempt = 0;
        button.addEventListener('click', async () => {
            const current = ++attempt;
            clearTimeout(reset);
            const copied = await copyConversationText(content.dataset.copyText || '');
            if (current !== attempt) return;
            button.dataset.state = copied ? 'copied' : 'failed';
            button.title = copied ? 'Copied' : 'Could not copy message';
            shape.setAttribute('d', copied ? 'm5 12 4 4L19 6' : 'M12 5v9m0 4h.01');
            status.textContent = button.title;
            reset = setTimeout(() => {
                delete button.dataset.state;
                button.title = 'Copy message';
                shape.setAttribute('d', copyPath);
                status.textContent = '';
            }, 2000);
        });
        footer.append(times, button, status);
        return footer;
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
        if (role === 'terminal' || role === 'action') meta.append(author);
        else meta.append(icon, author);
        return meta;
    }

    function createConversation(container, controls, questionPanel) {
        const pendingByPane = new Map();
        const observedByPane = new Map();
        const activityByPane = new Map();
        const preview = container.querySelector('.terminal-preview');
        const screen = preview.querySelector('pre');
        const screenTitle = preview.querySelector('span');
        const empty = container.querySelector('.conversation-empty');
        const emptyStatus = empty.querySelector('.conversation-status');
        const emptyHint = empty.querySelector('.conversation-hint');
        let activePane = '';
        let liveQuestion = null;
        let questionKey = '';
        const questionText = questionPanel.querySelector('.conversation-text');
        const requests = document.createElement('a');
        requests.href = '/requests';
        requests.className = 'review-terminal';
        requests.innerHTML = '` + inboxIcon + `<span>Answer in Requests</span>';
        requests.hidden = true;
        const questionFooter = createConversationFooter(questionText);
        const questionTime = questionFooter.querySelector('[data-time="seen"]');
        questionText.before(createConversationMeta('agent', 'Agent'));
        questionText.after(requests, questionFooter);

        function markLiveQuestion(message) {
            if (liveQuestion !== message) {
                liveQuestion?.removeAttribute('data-live-question');
                liveQuestion = message;
                if (message) message.dataset.liveQuestion = '';
            }
        }

        function findQuestion(pane, id) {
            if (!id) return null;
            return Array.from(container.querySelectorAll('[data-message-pane][data-question-id]')).find(
                row => row.dataset.messagePane === pane && row.dataset.questionId === id
            );
        }

        function pendingConversationMessage(pane) {
            const message = pendingByPane.get(pane)?.message;
            return message?.hasAttribute('data-answered') ? null : message || null;
        }

        function setEmptyState(state) {
            if (empty.dataset.state === state) return;
            const states = {
                reconnecting: ['Reconnecting…', 'Waiting for session updates.'],
                expired: ['Session expired.', 'Scan a new pairing QR code.'],
                offline: ['Terminal backend is offline.', 'Session updates will resume when it reconnects.'],
                missing: ['Waiting for terminal output.', 'The latest screen is unavailable.'],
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

        function append(pane, role, label, text, { sentAt, seenAt, observed = false, files, questionID = '' } = {}) {
            const message = document.createElement('article');
            message.className = 'conversation-message ' + role;
            message.dataset.messagePane = pane;
            message.hidden = pane !== activePane;
            const content = document.createElement('div');
            content.className = 'conversation-text';
            const footer = createConversationFooter(content);
            if (sentAt) setConversationTime(footer.querySelector('[data-time="sent"]'), sentAt, 'Sent');
            if (seenAt) setConversationTime(footer.querySelector('[data-time="seen"]'), seenAt, 'Seen');
            footer.querySelector('button').hidden = !text.trim();
            message.append(createConversationMeta(role, label), content, footer);
            if (observed && role === 'agent') renderObservedReply(content, text, files);
            else renderConversationText(content, text);
            const question = findQuestion(pane, questionID);
            const before = question ? question.nextSibling : observed ? pendingConversationMessage(pane) : null;
            container.insertBefore(message, before);
            return message;
        }

        function updateEmpty() {
            empty.hidden = !preview.hidden || Boolean(liveQuestion) ||
                container.querySelector('[data-message-pane]:not([hidden])') !== null;
        }

        function syncActivitySession(current) {
            const previous = activityByPane.get(activePane);
            if (previous && current.session !== previous.session) {
                for (const row of container.querySelectorAll('[data-message-pane]')) {
                    if (row.dataset.messagePane === activePane) row.remove();
                }
                pendingByPane.delete(activePane);
                markLiveQuestion(null);
                observedByPane.delete(activePane);
            }
            if (previous && Array.isArray(current.messages) !== previous.native) {
                for (const item of observedByPane.get(activePane) || []) item.message.remove();
                observedByPane.delete(activePane);
            }
            activityByPane.set(activePane, {
                session: current.session,
                terminal: current.terminal,
                native: Array.isArray(current.messages)
            });
        }

        function receiveConversationMessages(messages, references) {
            const files = references && new Map(Object.entries(references));
            const fileKey = files && Array.from(files.values(), file => file.id).join();
            const previous = new Map((observedByPane.get(activePane) || []).map(item => [item.id, item]));
            const seenAt = new Date();
            const ids = new Set();
            const observed = [];
            for (const item of messages) {
                if (!item.id || ids.has(item.id)) continue;
                ids.add(item.id);
                const at = item.timestamp ? new Date(item.timestamp) : null;
                const originalTime = at && Number.isFinite(at.getTime()) ? at : null;
                const existing = previous.get(item.id);
                if (existing && existing.role === item.role) {
                    previous.delete(item.id);
                    if (existing.text !== item.text || existing.fileKey !== fileKey) {
                        existing.fileKey = fileKey;
                        const content = existing.message.querySelector('.conversation-text');
                        if (item.role === 'agent') renderObservedReply(content, item.text, files);
                        else renderConversationText(content, item.text);
                        existing.message.querySelector('.conversation-copy').hidden = !item.text.trim();
                        existing.text = item.text;
                    }
                    if ((existing.images || []).join() !== (item.images || []).join()) {
                        renderActivityImages(existing.message, activityByPane.get(activePane)?.session, item.images);
                        existing.images = item.images;
                    }
                    if (originalTime && existing.originalTime?.getTime() !== originalTime.getTime()) {
                        existing.originalTime = originalTime;
                        setConversationTime(existing.message.querySelector('[data-time="sent"]'), originalTime, 'Sent');
                    }
                    observed.push(existing);
                    continue;
                }
                const message = append(activePane, item.role, item.role === 'user' ? 'You' : item.role === 'agent' ? 'Agent' : 'Terminal', item.text, {
                    sentAt: originalTime,
                    seenAt,
                    files, observed: true
                });
                renderActivityImages(message, activityByPane.get(activePane)?.session, item.images);
                observed.push({ ...item, fileKey, message, seenAt, originalTime });
            }
            for (const item of previous.values()) item.message.remove();
            let before = pendingConversationMessage(activePane);
            for (let i = observed.length - 1; i >= 0; i--) {
                const message = observed[i].message;
                if (before && (message.compareDocumentPosition(before) & Node.DOCUMENT_POSITION_PRECEDING)) {
                    container.insertBefore(message, before);
                }
                before = message;
            }
            observedByPane.set(activePane, observed);
        }

        // The current screen is context only. It never becomes a transcript
        // row, a reply target or evidence that a message was delivered.
        function showScreen(data) {
            const available = data?.pane_id && data.herdr_online !== false && !captureUnavailable(data) &&
                !data.archive && !data.activity?.messages?.length && data.output?.trim();
            const text = available ? data.output.trimEnd() : '';
            const title = available ? data.title || '' : '';
            if (screen.textContent !== text) screen.textContent = text;
            if (screenTitle.textContent !== title) screenTitle.textContent = title;
            preview.hidden = !text;
        }

        function receiveMessages(data) {
            if (!activePane) return;
            const archive = data.archive;
            const source = archive ? {session:archive.session, messages:archive.page.rows} : data.activity;
            syncActivitySession(source || {session:'',terminal:''});
            receiveConversationMessages(source?.messages || [], archive ? undefined : data.files);
        }

        return {
            updateQuestion(data) {
                requests.hidden = !data.native_request;
                requests.href = data.native_request_ids?.length
                    ? '/requests#' + data.native_request_ids.map(encodeURIComponent).join(',')
                    : '/requests';
                const pendingID = data.question_id || '';
                questionPanel.dataset.pendingQuestion = pendingID;
                const visible = hasActiveQuestion(data) && !findQuestion(data.pane_id, pendingID)?.hasAttribute('data-answered');
                questionPanel.hidden = !visible;
                if (!visible) {
                    questionKey = '';
                    return;
                }
                const text = activeQuestionText(data);
                const prompt = data.interaction?.input === 'multi_choice' ? activityPromptKey(data) : (data.interaction?.id || text);
                const key = JSON.stringify([data.pane_id, prompt]);
                if (questionText.dataset.copyText !== text) {
                    renderConversationText(questionText, text);
                }
                if (key !== questionKey) {
                    questionKey = key;
                    setConversationTime(questionTime, new Date(), 'Seen');
                    questionPanel.scrollTop = 0;
                }
                if (controls.parentElement !== questionPanel) questionPanel.insertBefore(controls, questionFooter);
            },
            disconnect(expired = false) {
                showScreen(null);
                updateEmpty();
                setEmptyState(expired ? 'expired' : 'reconnecting');
            },
            receive(data) {
                activePane = data.pane_id || '';
                showScreen(data);
                receiveMessages(data);
                for (const pane of data.panes || []) {
                    if (pane.pane_id !== activePane && !pane.waiting) {
                        pendingByPane.get(pane.pane_id)?.message.remove();
                        pendingByPane.delete(pane.pane_id);
                    }
                }
                if (!activePane || !data.waiting) {
                    const pending = pendingByPane.get(activePane);
                    pending?.message.remove();
                    markLiveQuestion(null);
                    pendingByPane.delete(activePane);
                    controls.remove();
                    const state = data.herdr_online === false ? 'offline' : !activePane ? 'noPane' :
                        data.agent_state === 'working' || data.agent_state === 'running' ? 'working' :
                        data.agent_state === 'done' ? 'done' : 'idle';
                    setEmptyState(activePane && data.herdr_online !== false && captureUnavailable(data) ? 'missing' : state);
                    updateEmpty();
                    return;
                }
                if (data.prompt_type === 'terminal_review') {
                    const pending = pendingByPane.get(activePane);
                    pending?.message.remove();
                    markLiveQuestion(null);
                    pendingByPane.delete(activePane);
                    empty.hidden = true;
                    return;
                }

                const key = data.question_id || activityPromptKey(data);
                let pending = pendingByPane.get(activePane);
                const isNew = !pending || key !== pending.key;
                const standalone = hasActiveQuestion(data);
                if (isNew) {
                    pending?.message.remove();
                    const label = data.prompt_type === 'codex_approval' ? 'Agent · Approval' :
                        data.prompt_options?.length ? 'Agent · Choice' :
                        data.prompt_type === 'pending_question' ? 'Agent · Pending question' :
                        standalone ? 'Agent · Question' : 'Agent · Approval';
                    const text = activeQuestionText(data);
                    const message = findQuestion(activePane, data.question_id) ||
                        append(activePane, 'agent', label, text, { seenAt: new Date() });
                    pending = { key, message, opening: data.interaction?.input === 'open' };
                    pendingByPane.set(activePane, pending);
                }
                if (data.question_id) pending.message.dataset.questionId = data.question_id;
                if (standalone) {
                    markLiveQuestion(pending.message.hasAttribute('data-answered') ? null : pending.message);
                } else {
                    markLiveQuestion(null);
                    if (controls.parentElement !== pending.message) {
                        pending.message.insertBefore(controls, pending.message.querySelector('.conversation-footer'));
                    }
                }
                updateEmpty();
            },
            sent(text, pane, { questionID }) {
                const question = findQuestion(pane, questionID);
                if (question) {
                    question.dataset.answered = '';
                    if (question === liveQuestion) markLiveQuestion(null);
                    if (pane === activePane && questionPanel.dataset.pendingQuestion === questionID) questionPanel.hidden = true;
                }
                // Submission state belongs in the composer. Only an observed
                // provider item or a terminal row belongs in the transcript.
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
            const text = record ? record.history + record.older.concat(record.screen).join('\n') : 'No active terminal.';
            if (text === rendered && !needsBottom) return;
            rendered = text;
            if (needsBottom) tracker.scrollToBottom();
            needsBottom = false;
            tracker.update(() => { view.textContent = text; });
        }

        async function loadScrollback() {
            const pane = active;
            const record = histories.get(pane);
            if (!visible || !record?.output || record.loaded || record.loading || Date.now() < (record.retryAfter || 0)) return;
            record.loading = true;
            record.retryAfter = Date.now() + 15000;
            try {
                const response = await fetch('/api/terminal?' + new URLSearchParams({ pane_id: pane }));
                if (!response.ok) return;
                const archive = terminalLines(await response.text());
                if (histories.get(pane) !== record) return;
                const observed = record.older.concat(record.screen);
                const overlap = terminalOverlap(archive, observed);
                // A passive archive may end a frame earlier or later than the live capture.
                if (overlap > 1) record.older = archive.slice(0, archive.length - overlap).concat(record.older);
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
            receive(pane, output, session, activity) {
                pane = pane || '';
                if (pane !== active) {
                    active = pane;
                    needsBottom = true;
                }
                if (pane && output !== undefined) {
                    let record = histories.get(pane);
                    if (!record || record.session !== session || !output || !!record.recovered !== !!activity?.recovered) {
                        needsBottom = true;
                        record = { session, recovered: !!activity?.recovered, output: '', older: [], screen: [] };
                        histories.set(pane, record);
                    }
                    const earlier = activity?.recovered && activity.earlier ? activity.messages.slice(0, activity.earlier) : [];
                    record.history = earlier.length ? '── Earlier conversation ──\n\n' +
                        earlier.map(item => (item.role === 'user' ? 'You' : 'Agent') + '\n' + item.text).join('\n\n') +
                        '\n\n── Live terminal ──\n' : '';
                    if (output !== record.output) {
                        const next = terminalLines(output);
                        if (next.length) {
                            const overlap = terminalOverlap(record.screen, next);
                            const redraw = !overlap && record.screen[0] === next[0] && next.length >= record.screen.length;
                            if (overlap > 1) record.older = record.older.concat(record.screen.slice(0, record.screen.length - overlap)).slice(-5000);
                            else if (!redraw) record.older = [];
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

    const maxVoiceMinutes = 5;

    // Keep MediaRecorder as a compressed backup until the stream succeeds.
    async function openVoiceStream(stream, signal) {
        if (!window.AudioWorkletNode || !window.WebSocket || !window.AudioContext) return null;
        let context, socket, node, timeout, resolve, closed = false;
        const result = new Promise(done => { resolve = done; });
        function close(reply = null) {
            if (closed) return;
            closed = true;
            clearTimeout(timeout);
            signal.removeEventListener('abort', abort);
            node?.port.close();
            if (context?.state !== 'closed') context?.close().catch(() => {});
            socket?.close();
            resolve(reply);
        }
        const abort = () => close();
        signal.addEventListener('abort', abort);
        try {
            context = new AudioContext({sampleRate: 16000});
            await Promise.race([
                Promise.all([context.resume(), context.audioWorklet.addModule('/api/voice/pcm.js')]),
                new Promise((_, reject) => { timeout = setTimeout(reject, 2500); }),
                result
            ]);
            clearTimeout(timeout);
            if (signal.aborted || context.sampleRate !== 16000 || context.state !== 'running') return close();
            node = new AudioWorkletNode(context, 'voice-pcm', {numberOfOutputs: 0});
            const url = new URL('/api/voice/stream', location.href);
            url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
            socket = new WebSocket(url);
            const pending = [];
            let bytes = 0;
            const started = performance.now();
            socket.onopen = () => {
                for (const frame of pending) socket.send(frame);
                pending.length = 0;
            };
            socket.onclose = abort;
            socket.onmessage = event => {
                try { close(JSON.parse(event.data)); } catch { abort(); }
            };
            node.port.onmessage = ({data}) => {
                if (data === null) {
                    clearTimeout(timeout);
                    context.close().catch(() => {});
                    if (socket.readyState !== WebSocket.OPEN || !bytes) return abort();
                    socket.send('finish');
                    return;
                }
                if (pending.length >= 20 || socket.bufferedAmount > 512000) return abort();
                const remaining = maxVoiceMinutes * 60 * 32000 - bytes;
                if (remaining <= 0) return;
                const frame = data.byteLength > remaining ? data.slice(0, remaining) : data;
                bytes += frame.byteLength;
                if (socket.readyState === WebSocket.CONNECTING) pending.push(frame);
                else if (socket.readyState === WebSocket.OPEN) socket.send(frame);
            };
            context.createMediaStreamSource(stream).connect(node);
            return {
                finish() {
                    if (closed) return result;
                    if (context.state !== 'running' || bytes < (performance.now() - started - 1000) * 32) {
                        abort();
                    } else {
                        timeout = setTimeout(abort, 1500);
                        node.port.postMessage('finish');
                    }
                    return result;
                }
            };
        } catch {
            close();
            return null;
        }
    }

    async function microphonePCM(blob) {
        const decoder = new OfflineAudioContext(1, 1, 16000);
        const audio = await decoder.decodeAudioData(await blob.arrayBuffer());
        const length = Math.min(audio.length, maxVoiceMinutes * 60 * 16000);
        const pcm = new DataView(new ArrayBuffer(length * 2));
        const samples = audio.getChannelData(0);
        let peak = 0;
        for (let i = 0; i < length; i++) {
            peak = Math.max(peak, Math.abs(samples[i]));
            pcm.setInt16(i * 2, Math.max(-1, Math.min(1, samples[i])) * 32767, true);
        }
        if (peak < 0.001 || length < 4000) return null;
        return pcm.buffer;
    }

    function startVoiceMeter(form, stream) {
        const clock = form.querySelector('.voice-meter [role="timer"]');
        const wave = form.querySelector('.voice-wave');
        const started = performance.now();
        form.classList.add('is-recording');
        clock.textContent = '0:00';
        wave.replaceChildren();
        let context, analyser, samples;
        const Audio = window.AudioContext || window.webkitAudioContext;
        if (stream && Audio) {
            try {
                context = new Audio();
                const source = context.createMediaStreamSource(stream);
                const node = context.createAnalyser();
                node.fftSize = 2048;
                source.connect(node);
                samples = new Float32Array(node.fftSize);
                analyser = node;
                context.resume().catch(() => {});
            } catch {
                // Keep elapsed time available when audio analysis is unsupported.
            }
        }
        if (analyser) {
            for (let i = 0; i < 140; i++) wave.append(document.createElement('i'));
        }
        let elapsed = 0;
        const interval = setInterval(() => {
            const seconds = Math.floor((performance.now() - started) / 1000);
            if (seconds !== elapsed) {
                elapsed = seconds;
                const minutes = Math.floor(seconds / 60);
                clock.textContent = minutes + ':' + String(seconds - minutes * 60).padStart(2, '0');
            }
            if (!analyser) return;
            analyser.getFloatTimeDomainData(samples);
            let power = 0;
            for (const sample of samples) power += sample * sample;
            const rms = Math.sqrt(power / samples.length);
            const level = Math.min(1, Math.sqrt(Math.max(0, rms - 0.003) * 7));
            const bar = wave.firstElementChild;
            bar.style.height = Math.round(3 + 29 * level) + 'px';
            wave.append(bar);
        }, analyser ? 60 : 250);
        return () => {
            clearInterval(interval);
            context?.close().catch(() => {});
            form.classList.remove('is-recording');
            wave.replaceChildren();
        };
    }

    function createDictation(button, input, report, refresh) {
        let current = null;
        const localConsentKey = 'guaita.localDictation.v1';
        let localConsent = false;
        let browserConsent = false;
        try {
            localConsent = window.localStorage.getItem(localConsentKey) === 'yes';
        } catch {
            // Storage may be disabled. Keep consent for this page only.
        }
        let target = '';
        let stopTimer;
        let stopMeter;

        function hideMeter() {
            stopMeter?.();
            stopMeter = undefined;
        }

        function finish(message, error = false) {
            current = null;
            hideMeter();
            clearTimeout(stopTimer);
            stopTimer = undefined;
            if (button.dataset) delete button.dataset.busy;
            button.setAttribute('aria-pressed', 'false');
            button.setAttribute('aria-label', 'Dictate message');
            button.title = 'Dictate message';
            report(message, error);
            refresh();
        }

        function cancel() {
            if (!current) return;
            const recognition = current;
            finish('Dictation stopped.');
            recognition.abort();
        }

        function appendTranscript(text) {
            if (!text) return finish('No speech detected. Try again.', true);
            input.value += (input.value && !/\s$/.test(input.value) ? ' ' : '') + text;
            finish('Review your message, then tap Send.');
            input.dispatchEvent(new Event('input', { bubbles: true }));
        }

        async function record() {
            const controller = new AbortController();
            let stream, recorder, timer, live, resolveBackup;
            const chunks = [];
            const backup = new Promise(resolve => { resolveBackup = resolve; });
            function release() {
                if (current === recording) hideMeter();
                clearTimeout(timer);
                stream?.getTracks().forEach(track => track.stop());
            }
            const recording = {
                local: true,
                abort() {
                    controller.abort();
                    resolveBackup(false);
                    release();
                },
                stop() {
                    if (recorder?.state !== 'recording') return cancel();
                    recording.busy = true;
                    stopTimer = setTimeout(cancel, 7 * 60000);
                    button.dataset.busy = 'true';
                    button.title = 'Cancel transcription';
                    button.setAttribute('aria-label', button.title);
                    const reply = live?.finish();
                    recorder.stop();
                    release();
                    report('Transcribing on the host…');
                    refresh();
                    transcribe(reply);
                }
            };
            async function transcribe(reply) {
                try {
                    const streamed = await reply;
                    if (current !== recording) return;
                    if (streamed?.status === 200) return appendTranscript(streamed.text.trim());
                    if (streamed?.status === 422) return appendTranscript('');
                    if (streamed && streamed.status !== 400) throw new Error();
                    // Only the fallback upload needs the recorder's final data.
                    const deadline = setTimeout(() => resolveBackup(false), 5000);
                    const ready = await backup;
                    clearTimeout(deadline);
                    if (!ready) throw new Error();
                    if (current !== recording) return;
                    const pcm = await microphonePCM(new Blob(chunks, {type: recorder.mimeType}));
                    if (current !== recording) return;
                    if (!pcm) return appendTranscript('');
                    const response = await fetch('/api/voice', {
                        method: 'POST', body: pcm, signal: controller.signal,
                        headers: {'Content-Type': 'application/octet-stream'}
                    });
                    const text = await response.text();
                    if (current !== recording) return;
                    if (response.status === 422) return appendTranscript('');
                    if (!response.ok) throw new Error();
                    appendTranscript(text.trim());
                } catch {
                    if (current === recording) finish('Could not transcribe the recording. Try again.', true);
                }
            }
            current = recording;
            report('Requesting microphone access…');
            button.setAttribute('aria-pressed', 'true');
            button.setAttribute('aria-label', 'Finish recording and review text');
            button.title = 'Finish recording and review text';
            refresh();
            try {
                stream = await navigator.mediaDevices.getUserMedia({audio: {channelCount: 1}, video: false});
                if (current !== recording) return release();
                live = await openVoiceStream(stream, controller.signal);
                if (current !== recording) return release();
                recorder = new MediaRecorder(stream);
                recorder.ondataavailable = event => { if (event.data.size) chunks.push(event.data); };
                recorder.onerror = () => {
                    controller.abort();
                    release();
                    if (current === recording) finish('Recording failed. Try again.', true);
                };
                recorder.onstop = () => {
                    if (current === recording && !recording.busy) {
                        controller.abort();
                        release();
                        return finish('Recording interrupted. Try again.', true);
                    }
                    release();
                    if (current !== recording) return;
                    resolveBackup(true);
                };
                recorder.start();
                stopMeter = startVoiceMeter(input.form, stream);
                report('Recording… Tap the arrow to review.');
                timer = setTimeout(() => {
                    if (current === recording) recording.stop();
                }, maxVoiceMinutes * 60000);
            } catch {
                controller.abort();
                release();
                if (current === recording) finish('Check microphone access and try again.', true);
            }
        }

        button.addEventListener('click', () => {
            if (current) {
                if (current.busy) return cancel();
                if (current.local) return current.stop();
                stopTimer = setTimeout(cancel, 5000);
                button.disabled = true;
                hideMeter();
                report('Finishing dictation…');
                try {
                    current.stop();
                } catch {
                    cancel();
                }
                return;
            }
            if (button.dataset?.local === 'true' && window.isSecureContext && navigator.mediaDevices?.getUserMedia &&
                window.MediaRecorder && window.OfflineAudioContext) {
                if (!localConsent) {
                    if (!window.confirm('Stream up to ' + maxVoiceMinutes + ' minutes of audio to your Guaita host as you speak for local transcription? Guaita will remember your choice in this browser. You can review the text before sending.')) return;
                    localConsent = true;
                    try {
                        window.localStorage.setItem(localConsentKey, 'yes');
                    } catch {
                        // Recording still works without persistent storage.
                    }
                }
                return record();
            }
            const Recognition = window.SpeechRecognition || window.webkitSpeechRecognition;
            if (!Recognition || !window.isSecureContext) {
                input.focus();
                report(!window.isSecureContext ? 'Open Guaita over HTTPS or use keyboard dictation.' :
                    'Speech recognition unavailable. Use keyboard dictation.', true);
                return;
            }
            if (!browserConsent && !window.confirm('Your browser may send audio to its speech service. Guaita only sends the text when you tap Send. Start dictation?')) return;
            browserConsent = true;
            try {
                const recognition = new Recognition();
                current = recognition;
                recognition.lang = navigator.language;
                recognition.continuous = true;
                recognition.onaudiostart = () => {
                    if (current === recognition && !stopTimer) stopMeter = startVoiceMeter(input.form);
                };
                recognition.onspeechstart = () => {
                    if (current === recognition && !stopTimer) report('Speech detected.');
                };
                let transcript = '';
                recognition.onresult = event => {
                    if (current !== recognition) return;
                    transcript = Array.from(event.results, result => result[0].transcript.trim()).join(' ').trim();
                    report('Listening… Tap the arrow to review.');
                };
                recognition.onerror = event => {
                    if (current !== recognition) return;
                    const denied = ['not-allowed', 'service-not-allowed'].includes(event.error);
                    finish(denied ? 'Allow microphone and speech access or use keyboard dictation.' :
                        'Dictation failed. Try again or use keyboard dictation.', true);
                };
                recognition.onend = () => {
                    if (current !== recognition) return;
                    appendTranscript(transcript);
                };
                button.setAttribute('aria-pressed', 'true');
                button.setAttribute('aria-label', 'Finish dictation and review text');
                button.title = 'Finish dictation and review text';
                report('Listening… Tap the arrow to review.');
                refresh();
                recognition.start();
            } catch {
                finish('Could not start dictation. Use keyboard dictation.', true);
            }
        });
        window.addEventListener('pagehide', cancel);
        document.addEventListener('visibilitychange', () => { if (document.hidden) cancel(); });
        return {
            update(next, enabled) {
                if (current && (!enabled || next !== target)) cancel();
                target = next;
                button.disabled = !enabled || (stopTimer !== undefined && !current?.busy);
                return Boolean(current);
            },
            active: () => Boolean(current)
        };
    }

    function composerKey(pane, session, reply) {
        return JSON.stringify([pane, session, reply]);
    }

    function createSessionWorkspace({ sidebar, toggle, title, feedback, form, input, activity, onSessionChange, onSend, onSuccess }) {
        const panel = document.getElementById(sidebar);
        const list = panel.querySelector('.session-list');
        const toggleButton = document.getElementById(toggle);
        const paneTitle = document.getElementById(title);
        const status = document.getElementById(feedback);
        const sendButton = form.querySelector('button[type="submit"]');
        const clearButton = form.querySelector('.session-clear');
        const restoreButton = status.parentElement.querySelector('.session-restore');
        const attachments = createAttachments(form,input,report,updateSendButton);
        let fileSession = '';
        const drafts = new Map();
        const draftsToReview = new Map();
        let draftKey = '';
        const reviewSubmission = 'Delivery unconfirmed. Check Chat or Terminal before retrying to avoid a duplicate.';
        const pendingSubmission = 'Sent to terminal. Check Chat or Terminal for confirmation.';
        const staleDraft = 'This draft belongs to an earlier prompt. Copy anything you want to keep, then use Clear.';
        const createForm = panel.querySelector('form.session-create');
        const agent = createForm.elements.namedItem('agent');
        const createButton = createForm.querySelector('button');
        const operationFeedback = panel.querySelector('.session-operation-status');
        const launchModel = createForm.elements.namedItem('model');
        const launchMode = createForm.elements.namedItem('mode');
        const launchHelp = createForm.querySelector('small');
        let tools = [];
        function describeMode() {
            const option = tools.find(t => t.id === agent.value)?.modes?.find(mode => mode.id === launchMode.value);
            launchHelp.hidden = !option;
            launchHelp.textContent = option?.detail || '';
            launchHelp.dataset.risk = String(Boolean(option?.risk));
            return option;
        }
        function resetModes() {
            const models = tools.find(t => t.id === agent.value)?.models || [];
            launchModel.closest('label').hidden = !models.length;
            launchModel.replaceChildren(new Option('Agent default', ''), ...models.map(m => new Option(m, m)));
            const modes = tools.find(t => t.id === agent.value)?.modes || [];
            launchMode.closest('label').hidden = !modes.length;
            launchMode.replaceChildren(new Option('Agent default', ''), ...modes.map(m => new Option(m.name, m.id)));
            describeMode();
            describeSelectors();
        }
        agent.addEventListener('change', resetModes);
        launchMode.addEventListener('change', describeMode);
        function describeSelectors() {
            for (const select of [launchModel, launchMode]) {
                const choice = select.selectedOptions[0]?.textContent || 'Agent default';
                select.parentElement.title = select.getAttribute('aria-label') + ' · ' + choice;
            }
        }
        createForm.addEventListener('change', describeSelectors);
        let changingSessions = false;
        let loadingAgents = false;
        let herdrAvailable = false;
        let sourcePane = '';
        let active = '';
        let selected = '';
        let pendingSelection = null;
        let selectionTimer;
        let listSignature = '';
        let terminalRevision = '', transcriptID = '', delivery = null, deferred = null;
        let connected = false;
        let activeQuestion = '';
        let acceptsQuestionReply = false;
        let confirmsSubmission = false;
        let latestMessages;
        let sessionID = '';
        const dictation = createDictation(form.querySelector('.session-mic'), input, report, updateSendButton);

        const settingsButton = document.querySelector('.permission-toggle');
        const settings = document.querySelector('.permission-dialog');
        const permissionActions = settings.querySelector('.permission-actions:not(.review-tools)');
        const permissionHelp = settings.querySelector('.permission-help');
        const permissionResult = settings.querySelector('.permission-result');
        const permissionScreen = settings.querySelector('.permission-screen');
        let livePane, liveData, settingsTarget, renderedVersion, pendingPermission;
        const agentNames = {codex:'Codex', agy:'Antigravity', claude:'Claude Code', vibe:'Vibe', opencode:'OpenCode', kimi:'Kimi'};
        const modeDescriptions = {
            'Ask for approval':'Ask before network use and edits outside the workspace.',
            'Approve for me':'Automatically review actions and ask about risky ones.',
            'Full Access':'Allow edits outside the workspace and internet access without asking.',
            'Read Only':'Ask before edits and internet access.'
        };
        const modelGroup = settings.querySelector('.chat-model');
        const modelChoice = settings.querySelector('#sessionModel');
        function chatOnly() {
            return linked && (!linked.pane || linked.pane !== active);
        }
        function permissionTarget() {
            return JSON.stringify(chatOnly() ? [linked.key] : [active, sessionID, livePane?.agent,linked?.key]);
        }
        modelChoice.onchange = () => {
            if (!linked || settingsTarget !== permissionTarget()) return;
            chat.chooseModel(modelChoice.value);
            permissionResult.dataset.error = 'false';
            permissionResult.textContent = modelChoice.value ? 'Selected for new turns in this tab.' : 'Using the agent default.';
            renderList(latestPanes);
        };
        function updatePermissions(data, pane) {
            liveData = data;
            livePane = pane;
            review.sync();
            if (!settings.open) return;
            if (settingsTarget !== permissionTarget()) return settings.close();
            renderPermissions();
        }
        function permissionButton(label, action, cls = '') {
            const button = document.createElement('button');
            button.type = 'button';
            button.className = cls;
            button.textContent = label;
            button.dataset.permission = action;
            permissionActions.append(button);
            return button;
        }
        function renderPermissions() {
            modelGroup.hidden = !linked?.info.models?.length;
            if (!modelGroup.hidden) {
                chat.syncModel(modelChoice);
                settings.querySelector('#modelHint').textContent = linked.state === 'working'
                    ? 'Applies to the next new turn. The current turn keeps its model.'
                    : 'Applies to new turns in this conversation and browser tab.';
            }
            if (chatOnly()) {
                settings.querySelector('.permission-source').textContent = [linked.source,linked.info.name].filter(Boolean).join(' · ');
                settings.querySelector('.session-health p').textContent = 'Linked conversation · '+linked.state;
                permissionScreen.hidden = true;
                permissionActions.replaceChildren();
                permissionHelp.textContent = modelGroup.hidden ? 'This client does not offer model selection.' : '';
                return;
            }
            const control = liveData?.permissions;
            const kind = livePane?.agent;
            const name = agentNames[kind] || kind || 'Terminal';
            settings.querySelector('.permission-source').textContent = [...new Set([name, livePane?.title, active].filter(Boolean))].join(' · ');
            settings.querySelector('.session-health p').textContent = [
                livePane?.backend, livePane?.agent_state,
                liveData.archive ? 'Read-only history' : Array.isArray(liveData.activity?.messages) ? 'Native history' : 'Terminal only',
                liveData.native_request ? 'Native request' : liveData.interaction?.input,
                'Updated ' + new Date().toLocaleTimeString()
            ].filter(Boolean).join(' · ');
            const signature = JSON.stringify([control, liveData?.waiting, livePane?.agent_state]);
            if (renderedVersion === signature) return;
            renderedVersion = signature;
            const hadFocus = permissionActions.contains(document.activeElement);
            permissionActions.replaceChildren();
            permissionScreen.hidden = true;
            if (['select','picker','toggle'].includes(control?.action)) permissionResult.textContent = '';
            if (['model','effort'].includes(control?.action)) {
                permissionResult.textContent = '';
                permissionHelp.textContent = control.action === 'model' ? 'Choose a model, then reasoning depth.' : 'Choose reasoning depth for this session only.';
                control.choices.forEach((choice, index) => permissionButton(choice, index+1, 'mode-option' + (index === control.cursor ? ' current-mode' : '')));
                permissionButton('↑ Previous', 'up');
                permissionButton('↓ Next', 'down');
                permissionButton('Back', 'esc');
            } else if (control?.action === 'select') {
                permissionHelp.textContent = 'Choose a mode for this Codex session.';
                control.choices.forEach((choice, index) => {
                    const current = choice.includes('(current)');
                    const title = choice.replace(/\s*\(current\)/, '');
                    const button = permissionButton(title + (current ? ' · Current' : ''), index + 1, 'mode-option' + (current ? ' current-mode' : ''));
                    const detail = document.createElement('small');
                    detail.textContent = modeDescriptions[title] || '';
                    button.append(detail);
                });
                permissionButton('Back', 'esc');
            } else if (control?.action === 'toggle') {
                permissionHelp.textContent = control.choices[0].startsWith('Enable') ?
                    'OpenCode currently asks for approval. Auto-approve allows every request unless explicitly denied.' :
                    'OpenCode currently approves requests automatically. Disable this to restore prompts.';
                permissionButton(control.choices[0], 'enter', 'primary');
                permissionButton('Back', 'esc');
            } else if (control?.action === 'cycle' || control?.action === 'picker') {
                const cycle = control.action === 'cycle';
                permissionHelp.textContent = cycle ?
                    'Each tap sends Shift + Tab once. Check the mode shown by ' + name + ' after each change.' :
                    'Review the highlighted option in ' + name + ' before applying it.';
                const lines = terminalLines(liveData.output).map(line => line.trim()).filter(Boolean);
                const start = lines.findLastIndex(line => /Select permission mode|^Commands$/i.test(line));
                const visible = lines.slice(cycle ? -5 : start < 0 ? -16 : start);
                permissionScreen.textContent = visible.filter(line => !/^[─━▁]+$/.test(line)).map(line => line.replace(/\s+/g,' ')).join('\n');
                permissionScreen.hidden = false;
                if (cycle) permissionButton('Next permission mode', 'cycle', 'primary');
                else {
                    permissionButton('↑ Previous', 'up');
                    permissionButton('↓ Next', 'down');
                    permissionButton('Apply highlighted option', 'enter', 'primary');
                    permissionButton('Back', 'esc');
                }
            } else if (control) {
                permissionHelp.textContent = control.action === 'palette' ?
                    'Find the auto-approve toggle in the OpenCode command palette.' :
                    'Review the available modes and current selection in ' + name + '.';
                if (kind === 'codex' && control.action === 'open') permissionButton(linked ? 'Change terminal model' : 'Change model', 'model', 'primary');
                permissionButton(control.action === 'palette' ? 'Find auto-approve' : 'Open ' + name + ' permissions', control.action, 'primary');
            } else {
                permissionHelp.textContent = livePane?.agent_state === 'working' ? 'Wait for this turn to finish before changing the terminal model or permissions.' :
                    liveData?.waiting ? 'Resolve the current prompt before changing permissions.' :
                    'No permission control detected. Check the agent prompt and any unsent text in Terminal.';
            }
            permissionButton('View terminal', 'terminal');
            if (hadFocus) permissionActions.querySelector('button')?.focus({preventScroll:true});
        }
        settingsButton.addEventListener('click', () => {
            if ((!active && !linked) || !connected) return;
            settingsTarget = permissionTarget();
            renderedVersion = '';
            permissionResult.textContent = '';
            renderPermissions();
            settings.showModal();
        });
        function dismissPermissions() {
            const back = permissionActions.querySelector('[data-permission="esc"]');
            if (back && !pendingPermission) back.click();
            else settings.close();
        }
        settings.querySelector('.permission-close').addEventListener('click', dismissPermissions);
        settings.addEventListener('cancel', event => { event.preventDefault(); dismissPermissions(); });
        permissionActions.addEventListener('click', async event => {
            const button = event.target.closest('[data-permission]');
            if (!button || pendingPermission) return;
            const action = button.dataset.permission;
            if (action === 'terminal') {
                settings.close();
                document.querySelector('[data-view="terminal"], [data-admin-view="term"]').click();
                return;
            }
            const control = liveData.permissions;
            if (!connected || !control || chatOnly() || settingsTarget !== permissionTarget()) return;
            if (button.textContent.startsWith('Enable auto-approve') && !window.confirm('Allow all requests except explicitly denied actions in OpenCode?')) return;
            if (button.textContent.startsWith('Full Access') && !window.confirm('Allow Codex to edit outside this workspace and use the internet without approval?')) return;
            const target = settingsTarget;
            pendingPermission = true;
            for (const item of permissionActions.children) item.disabled = true;
            permissionResult.dataset.error = 'false';
            permissionResult.textContent = 'Waiting for the agent…';
            try {
                const response = await fetch(viewURL('/api/panes/permissions'), {method:'POST',
                    body:new URLSearchParams({pane_id:active, version:control.version, action})});
                if (target !== settingsTarget) return;
                if (!response.ok) throw new Error();
                permissionResult.textContent = action === 'cycle' ? 'Shortcut sent. Check the agent status above.' :
                    (action === 'open' || action === 'palette') && liveData.permissions?.version === control.version ? 'Check Terminal if the menu does not appear.' : '';
                if (control.action === 'effort' && /^[0-9]+$/.test(action) && !button.textContent.includes('…')) {
                    settings.close();
                    report('Model selection sent for this session.');
                }
                if (['select','picker','toggle'].includes(control.action) && !['up','down'].includes(action)) {
                    settings.close();
                    if (button.textContent.startsWith('Full Access')) document.querySelector('[data-view="terminal"], [data-admin-view="term"]').click();
                    report(action === 'esc' ? '' : 'Selection sent. Check Terminal for any further confirmation.');
                }
            } catch {
                if (target === settingsTarget) {
                    permissionResult.dataset.error = 'true';
                    permissionResult.textContent = 'The agent screen changed or was unavailable. Check Terminal before trying again.';
                }
            } finally {
                pendingPermission = false;
                for (const item of permissionActions.children) item.disabled = false;
            }
        });


        function report(message, error = false) {
            status.textContent = message;
            status.dataset.error = error;
        }

        function replyTarget() {
            return acceptsQuestionReply ? activeQuestion : '';
        }

        function needsReview(draft) {
            const review = draftsToReview.get(draftKey)?.draft;
            return draft && review?.text === draft.text && review.questionID === draft.questionID;
        }

        function confirmReviewedDraft() {
            const review = draftsToReview.get(draftKey);
            if (!review || review.draft.questionID || !latestMessages?.some(item => item.role === 'user' &&
                item.text.trim() === review.draft.text.trim() && Date.parse(item.timestamp) >= review.at.getTime())) return;
            draftsToReview.delete(draftKey);
            const draft = drafts.get(draftKey);
            if (draft === review.draft) {
                drafts.delete(draftKey);
                showDraft();
            }
            saveDraft(draftKey);
            if (!draft || draft === review.draft) report('Accepted by Codex');
        }

        function draftContextChanged(draft) {
            return draft && draft.questionID !== replyTarget();
        }

        function updateSendButton() {
            const sending = inFlight.has(active);
            const draft = drafts.get(draftKey);
            restoreButton.hidden = Boolean(draft) || !draftsToReview.has(draftKey) || pendingSelection !== null || changingSessions;
            settingsButton.disabled = !connected || (!active && !linked) || sending || changingSessions || pendingSelection !== null || dictation.active();
            const recording = dictation.update(JSON.stringify([active, sessionID, activeQuestion]),
                connected && active && !sending && !changingSessions && pendingSelection === null &&
                (!activeQuestion || acceptsQuestionReply) && !draftContextChanged(draft));
            input.readOnly = recording || Boolean(inFlight.get(active)?.composer);
            restoreButton.disabled = sending || recording;
            attachments.update(fileSession,connected && active && !terminalRevision && !activeQuestion && !recording && !sending && !changingSessions && pendingSelection === null && !draftContextChanged(draft));
            clearButton.disabled = !active || (!draft && !attachments.ready()) || input.readOnly || pendingSelection !== null || changingSessions;
            const retry = needsReview(draft);
            sendButton.textContent = deferred ? 'Cancel' : inFlight.get(active)?.composer ? 'Sending…' : retry ? 'Retry' : 'Send';
            sendButton.title = captureMissing ? 'Waiting for a fresh terminal capture' : deferred ? 'Cancel verification and keep draft' : retry ? reviewSubmission : terminalRevision && !delivery ? 'Waiting for thread verification' : 'Send';
            sendButton.disabled = captureMissing || recording || !connected || !active || (Boolean(activeQuestion) && !acceptsQuestionReply) || pendingSelection !== null ||
                sending || changingSessions || (!input.value.trim() && (activeQuestion || !attachments.ready())) || draftContextChanged(draft);
            launchModel.disabled = launchMode.disabled = agent.disabled = createButton.disabled = !connected || !herdrAvailable || !agent.value ||
                loadingAgents || changingSessions || pendingSelection !== null;
            for (const close of list.querySelectorAll('.session-close')) {
                close.disabled = inFlight.has(close.dataset.closePane) || !connected || changingSessions || pendingSelection !== null;
            }
        }

        function setOpen(open) {
            panel.classList.toggle('is-open', open);
            toggleButton.setAttribute('aria-expanded', String(open));
        }

        toggleButton.addEventListener('click', () => {
            const open = !panel.classList.contains('is-open');
            setOpen(open);
            if (open) {
                loadAgentTools();
                list.querySelector('[aria-current="true"], button')?.focus();
            }
        });
        document.addEventListener('click', event => {
            if (!panel.contains(event.target) && !toggleButton.contains(event.target)) setOpen(false);
        });
        function resizeDraft() {
            input.style.height = 'auto';
            input.style.height = (input.scrollHeight || 38) + 'px';
        }

        function showDraft() {
            input.readOnly = Boolean(inFlight.get(active)?.composer);
            const text = drafts.get(draftKey)?.text || '';
            if (input.value !== text) input.value = text;
            resizeDraft();
        }
        panel.addEventListener('keydown', event => {
            if (event.key === 'Escape' && panel.classList.contains('is-open')) {
                setOpen(false);
                toggleButton.focus();
            }
        });

        function describe(pane) {
            if (pane.capture_missing && !pane.decision) return ['unknown', 'Waiting for terminal'];
            if (pane.waiting) {
                return ['waiting', pane.prompt_type === 'question' ? 'Waiting for reply' : 'Needs attention'];
            }
            switch (pane.agent_state) {
                case 'working': return ['working', 'Working'];
                case 'done': return ['done', 'Done'];
                case 'idle': return ['idle', 'Idle'];
                default: return ['unknown', 'Available'];
            }
        }

        const host = document.getElementById('linkedChat');
        const shell = form.closest('.mobile-session,.chat-panel');
        const terminalButton = document.querySelector('#tabTerminal,#btnAdminTerm');
        const chatButton = document.querySelector('#tabChat,#btnAdminChat');
        const badge = document.querySelector('.session-identity .session-state');
        let chats = [], latestPanes = [], chosen = '', linked = null;
        let usePaneActivity = false;
        let paneLabel = '', firstFrame = true, awaitingLink = false;
        let restoreChat = history.state?.conversation;
        let expiredLink = false;
        const identity = item => JSON.stringify([item.source,item.info.id]);
        let initialLink = /^[a-f0-9]{32}$/.test(location.hash.slice(1)) ? location.hash.slice(1) : '';
        const chat = host ? mountChat(key => {
            initialLink = key;
            awaitingLink = true;
            setOpen(false);
        },reportOperation) : null;

        const review = mountReview(settings, () => {
            const provider = linked && chat.review(linked.key);
            const available = connected && !changingSessions && pendingSelection===null && !inFlight.has(active) &&
                !dictation.active() && !expiredLink && !awaitingLink && !deferred;
            const canDraft = available && (linked ? provider?.draft : active && !activeQuestion && !liveData?.waiting && !liveData?.native_request &&
                !input.readOnly && !draftContextChanged(drafts.get(draftKey)) && !needsReview(drafts.get(draftKey)));
            return {
                target: JSON.stringify([permissionTarget(),linked ? '' : transcriptID]),
                name: linked?.info.name || liveData?.title || active,
                rows: linked ? provider?.rows : liveData?.archive?.page?.rows || liveData?.activity?.messages,
                files: linked ? null : liveData?.files,
                draft: canDraft ? (linked ? provider.draft : input) : null,
                attach: !linked && fileSession && !terminalRevision && !attachments.ready() ? attachments.add : null,
                focus: () => {chatButton.click();setOpen(false)}
            };
        });

        function updateChat(inventory) {
            if (!chat) return;
            chats = inventory;
            if (restoreChat && !chosen && !awaitingLink && (!initialLink || !chats.some(c=>c.key===initialLink))) {
                const restored = chats.find(c=>identity(c)===restoreChat);
                if (restored) initialLink=restored.key;
            }
            if (initialLink) {
                if (chats.some(c => c.key === initialLink)) {
                    expiredLink = false;
                    chosen = initialLink;
                    initialLink = '';
                    awaitingLink = false;
                    chatButton.click();
                } else if (!awaitingLink) {
                    initialLink = '';
                    expiredLink = true;
                    reportOperation('This link has expired. Choose a session.',true);
                    setOpen(true);
                }
            } else if (new URLSearchParams(location.search).has('sessions')) {
                if (chats.length === 1) chosen = chats[0].key;
                else setOpen(true);
            } else if (firstFrame && !restoreChat && typeof history.state?.pane !== 'string' &&
                       chats.length === 1 && (!active || !chats[0].pane)) {
                chosen = chats[0].key;
                chatButton.click();
            }
            firstFrame = false;
            // Losing pane identity must never retarget an open provider conversation.
            if (!chosen && linked?.pane && linked.pane === active && !shell.classList.contains('terminal-mode') &&
                chats.some(c=>c.key===linked.key && c.pane!==active)) chosen = linked.key;
            if (chosen && !chats.some(c => c.key === chosen)) {
                chosen = '';
                history.replaceState({conversation:restoreChat},'',location.pathname);
                setOpen(true);
                expiredLink = true;
                reportOperation('Conversation disconnected. Choose a session.',true);
            }
            if (chosen) {
                const item = chats.find(c=>c.key===chosen);
                const ref = identity(item);
                if (restoreChat === ref && linked?.key !== chosen) setOpen(false);
                restoreChat = ref;
                if (history.state?.conversation !== ref || location.hash !== '#'+chosen || location.search === '?sessions=1') {
                    history.replaceState({conversation:ref},'',location.pathname+'#'+chosen);
                }
            } else if (location.search === '?sessions=1') history.replaceState(null,'',location.pathname);
            // Keep the terminal composer hidden while a selected link is missing.
            const unavailable = !chosen && Boolean(restoreChat || expiredLink);
            linked = chosen ? chats.find(c => c.key === chosen) : unavailable ? null : chats.find(c => c.pane && c.pane === active);
            // Keep native questions and verified transcripts in the pane UI.
            if (linked?.source==='Managed' && linked.pane===active && usePaneActivity) linked=null;
            const detached = unavailable || Boolean(linked && (!linked.pane || linked.pane !== active));
            if (detached && shell.classList.contains('terminal-mode')) chatButton.click();
            terminalButton.disabled = detached;
            if (settings.open && settingsTarget !== permissionTarget()) settings.close();
            host.hidden = !linked && !unavailable;
            shell.classList.toggle('has-linked',Boolean(linked) || unavailable);
            chat.select(linked,unavailable);
            const displayName = unavailable ? 'Choose a session' : linked ? linked.info.name || linked.source : paneLabel;
            if (paneTitle.textContent !== displayName) paneTitle.textContent = displayName;
            if (!linked) {
                paneTitle.title = paneLabel;
                return;
            }
            paneTitle.title = [linked.source,linked.info.name,linked.info.model].filter(Boolean).join(' · ');
            setSessionState(badge,linked.source+' · '+linked.state,
                linked.state==='waiting'?'var(--warning)':linked.state==='working'?'var(--accent)':linked.state==='offline'?'var(--text-dim)':'var(--success)');
        }

        function sessionRows(panes) {
            // Group a confirmed history link for navigation only. It never
            // changes terminal selection or grants a write capability.
            const grouped = new Set();
            const sessions = panes.map(pane => {
                const [state, label] = describe(pane);
                const match = chats.find(c=>c.pane===pane.pane_id);
                const history = !match && chats.find(c=>!c.pane && (c.history_pane===pane.pane_id ||
                    (pane.pane_id===active && c.key===delivery?.key)));
                if (history) grouped.add(history.key);
                const paired = match || history;
                const waiting = state==='waiting' || Boolean(pane.decision) || paired?.state==='waiting';
                const reason = !waiting ? '' : paired?.permission || pane.decision==='permission' || pane.prompt_type==='codex_approval' ? 'Permission' :
                    pane.decision==='question' || paired?.state==='waiting' || pane.prompt_type?.includes('question') ? 'Question' : 'Review';
                return {
                    reason,
                    id: pane.pane_id,
                    name: match?.info.name || pane.title || pane.agent || pane.pane_id,
                    state: waiting ? 'waiting' : match?.state || state,
                    chat: match?.key || history?.key,
                    history: history?.key,
                    closeVersion: pane.backend === 'herdr' && pane.close_version,
                    details: [reason,match?.source || pane.agent,match && chat.preference(match),!reason && (match?.state || label),pane.backend === 'core' ? 'Core · '+pane.pane_id.split(':')[1] : pane.pane_id].filter(Boolean).join(' · ')
                };
            });
            for (const item of chats.filter(c=>!c.pane && !grouped.has(c.key))) {
                const reason = item.state==='waiting' ? (item.permission?'Permission':'Question') : '';
                sessions.push({reason,chat:item.key,name:item.info.name||item.source,state:item.state,
                    details:[reason,item.source,chat.preference(item),!reason && item.state,item.info.id.slice(-8)].filter(Boolean).join(' · ')});
            }
            const priority = {Permission:3,Question:2,Review:1};
            sessions.sort((a,b)=>(priority[b.reason]||0)-(priority[a.reason]||0));
            return [{ id: '', name: 'Automatic', state: 'auto', details: 'Switches to sessions that need you' }, ...sessions];
        }
        function renderList(panes) {
            const rows = sessionRows(panes);
            const signature = JSON.stringify([rows, selected, active, chosen]);
            if (listSignature === signature) return;
            listSignature = signature;
            const focused = document.activeElement?.dataset.sessionId;
            const focusedClose = document.activeElement?.dataset.closePane;
            const fragment = document.createDocumentFragment();
            let focusTarget;
            for (const row of rows) {
                const button = document.createElement('button');
                button.type = 'button';
                button.className = 'session-choice';
                if (row.id !== undefined) button.dataset.sessionId = row.id;
                else button.dataset.chatKey = row.chat;
                button.dataset.state = row.state;
                button.dataset.active = chosen ? row.chat === chosen : Boolean(row.id && row.id === active);
                if (chosen ? row.chat === chosen : row.id === selected) button.setAttribute('aria-current', 'true');
                for (const [cls, text] of [['session-dot', ''], ['session-name', row.name], ['session-meta', row.details]]) {
                    const span = document.createElement('span');
                    span.className = cls;
                    span.textContent = text;
                    button.appendChild(span);
                }
                if (focused !== undefined && focused === row.id) focusTarget = button;
                const line = document.createElement('div');
                line.className = 'session-row';
                line.appendChild(button);
                if (row.history) {
                    const open = document.createElement('button');
                    open.type = 'button';
                    open.className = 'session-icon-button session-history';
                    open.dataset.chatKey = row.history;
                    open.title = 'Open linked chat';
                    open.setAttribute('aria-label',open.title+' · '+row.name);
                    open.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 4h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H9l-6 3V6a2 2 0 0 1 2-2Z"/><path d="M7 9h10M7 13h6"/></svg>';
                    line.appendChild(open);
                }
                if (row.closeVersion) {
                    const close = document.createElement('button');
                    close.type = 'button';
                    close.className = 'session-icon-button session-close';
                    close.dataset.closePane = row.id;
                    close.dataset.version = row.closeVersion;
                    close.title = 'Close session';
                    close.setAttribute('aria-label', 'Close ' + row.name);
                    close.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18"/></svg>';
                    if (focusedClose === row.id) focusTarget = close;
                    line.appendChild(close);
                }
                fragment.appendChild(line);
            }
            if (rows.length === 1) {
                const empty = document.createElement('div');
                empty.className = 'session-empty';
                empty.textContent = 'No sessions available.';
                fragment.appendChild(empty);
            }
            list.replaceChildren(fragment);
            if (focused !== undefined || focusedClose !== undefined) {
                (focusTarget || list.querySelector('button'))?.focus({ preventScroll: true });
            }
        }

        function finishSelection(message = '', error = false) {
            clearTimeout(selectionTimer);
            pendingSelection = null;
            panel.removeAttribute('aria-busy');
            report(message, error);
            updateSendButton();
        }

        function reportOperation(message, error = false) {
            operationFeedback.textContent = message;
            operationFeedback.dataset.error = String(error);
        }

        async function loadAgentTools() {
            if (loadingAgents || changingSessions) return;
            loadingAgents = true;
            updateSendButton();
            try {
                const response = await fetch('/api/agents');
                if (!response.ok) throw new Error('Agent discovery failed');
                tools = await response.json();
                const previous = agent.value;
                agent.replaceChildren(...tools.map(tool => new Option(tool.name, tool.id)));
                if (!tools.length) agent.appendChild(new Option('No supported agents installed', ''));
                if (tools.some(tool => tool.id === previous)) agent.value = previous;
                resetModes();
            } catch {
                if (!agent.value) agent.replaceChildren(new Option('Could not load agents', ''));
            } finally {
                loadingAgents = false;
                updateSendButton();
            }
        }

        async function changeSessions(action, params) {
            cancelDeferred();
            if (changingSessions || !connected || pendingSelection !== null) return;
            changingSessions = true;
            const creating = action === 'create';
            reportOperation(creating ? 'Starting session…' : 'Closing session…');
            updateSendButton();
            try {
                const response = await fetch(viewURL('/api/panes/' + action), {
                    method: 'POST', signal: AbortSignal.timeout(20000),
                    body: new URLSearchParams(params)
                });
                if (creating && response.status === 409) {
                    reportOperation('Unlink or close a conversation to free a session slot.', true);
                    return;
                }
                if (creating && response.status === 422) {
                    reportOperation('That agent is no longer installed.', true);
                    agent.selectedOptions[0]?.remove();
                    resetModes();
                    if (!agent.options.length) agent.appendChild(new Option('No supported agents installed', ''));
                    return;
                }
                if (!response.ok) throw new Error('Session operation failed');
                if (creating) {
                    const result = await response.json();
                    expiredLink = false; restoreChat = null;
                    chosen = initialLink = '';
                    linked = null;
                    history.replaceState({pane:result.pane_id},'',location.pathname);
                    resetModes();
                    if (result.ready) {
                        reportOperation('');
                        setOpen(false);
                        toggleButton.focus();
                    } else {
                        reportOperation('Session opened. Check Terminal to finish starting the agent.', true);
                        list.querySelector('[aria-current="true"], button')?.focus();
                    }
                } else {
                    for (const map of [drafts, draftsToReview]) {
                        for (const key of map.keys()) if (JSON.parse(key)[0] === params.pane_id) { map.delete(key); tabDraft('pane:'+key,null); }
                    }
                    if (sourcePane === params.pane_id) sourcePane = '';
                    reportOperation('Session closed');
                    list.querySelector('[aria-current="true"], button')?.focus();
                }
            } catch (error) {
                if (error.name === 'TimeoutError') {
                    reportOperation('Session change unconfirmed. Check the session list before retrying.', true);
                } else {
                    reportOperation(creating ? 'Could not start the session.' : 'Could not close the session.', true);
                }
            } finally {
                changingSessions = false;
                updateSendButton();
            }
        }

        createForm.addEventListener('submit', event => {
            event.preventDefault();
            if (herdrAvailable && agent.value && !loadingAgents) {
                const option = describeMode();
                if (option?.risk && !window.confirm(option.name + ' for this new session? ' + option.detail)) return;
                changeSessions('create', { agent: agent.value, model: launchModel.value, pane_id: sourcePane, mode: option?.id || '', confirmed: option?.risk ? '1' : '0' });
            }
        });
        list.addEventListener('click', async event => {
            cancelDeferred();
            const close = event.target.closest('.session-close');
            if (close) {
                const name = close.parentElement.querySelector('.session-name').textContent;
                if (window.confirm('Close ' + name + '? This ends the terminal session.')) {
                    changeSessions('close', { pane_id: close.dataset.closePane, version: close.dataset.version });
                }
                return;
            }
            const button = event.target.closest('.session-choice,.session-history');
            if (!button || pendingSelection !== null || changingSessions) return;
            const id = button.dataset.sessionId;
            if (panel.classList.contains('is-open')) {
                setOpen(false);
                toggleButton.focus();
            }
            if (button.dataset.chatKey) {
                initialLink = '';
                chosen = button.dataset.chatKey;
                expiredLink = false; restoreChat = null;
                chatButton.click();
                updateChat(chats);
                renderList(latestPanes);
                return;
            }
            expiredLink = false; restoreChat = null;
            history.replaceState({pane:id},'',location.pathname);
            if (chosen || initialLink) {
                chosen = initialLink = '';
                linked = null;
                updateChat(chats);
                renderList(latestPanes);
            }
            if (id === selected) return;
            pendingSelection = id;
            panel.setAttribute('aria-busy', 'true');
            report('Switching sessions…');
            updateSendButton();
            selectionTimer = setTimeout(() => finishSelection('Session switch timed out.', true), 8000);
            try {
                const response = await fetch(viewURL('/api/panes/select'), {
                    method: 'POST',
                    body: new URLSearchParams({ pane_id: id })
                });
                if (!response.ok) throw new Error('Selection failed');
            } catch {
                if (pendingSelection === id) finishSelection('Could not switch sessions.', true);
            }
        });

        terminalButton.addEventListener('click', cancelDeferred);
        window.addEventListener('pagehide', cancelDeferred);

        const inFlight = new Map();

        function saveDraft(key, sendingAt) {
            if (!key) return;
            const [pane, session, reply] = JSON.parse(key);
            if (!pane || !session || reply) return;
            const review = draftsToReview.get(key);
            const draft = drafts.get(key) || review?.draft;
            const at = sendingAt || (draft && draft.text === review?.draft.text ? review.at : null);
            tabDraft('pane:'+key, {text:draft?.text, review:at?.getTime(), pending:!sendingAt && !drafts.has(key) && review?.pending});
        }

        function restoreDraft(key) {
            const [pane, session, reply] = JSON.parse(key);
            if (!pane || !session || reply || drafts.has(key) || draftsToReview.has(key)) return;
            const saved = tabDraft('pane:'+key);
            if (!saved) return;
            const draft = {text:saved.text, questionID:''};
            if (saved.review) draftsToReview.set(key,{draft,at:new Date(saved.review),pending:saved.pending});
            if (!saved.pending) drafts.set(key,draft);
        }

        let captureMissing = false;

        function cancelDeferred() {
            if (!deferred) return;
            clearTimeout(deferred.timer);
            deferred = null;
            report('Message not sent. Draft kept.', true);
            updateSendButton();
        }

        function resumeDeferred() {
            if (!deferred) return;
            const job = deferred;
            if (Date.now() >= job.until || !connected || job.key !== draftKey || drafts.get(job.key) !== job.draft ||
                activeQuestion || pendingSelection !== null || changingSessions || linked || inFlight.has(active) ||
                shell.classList.contains('terminal-mode') || (job.thread && job.thread !== transcriptID)) {
                cancelDeferred();
                return;
            }
            if (terminalRevision && !delivery) return;
            if (!delivery && !Array.isArray(latestMessages)) return cancelDeferred();
            clearTimeout(job.timer);
            deferred = null;
            send(job.draft.text, true);
        }

        async function send(action, composer = false, label = '', questionID = '', terminalKey = false, retry = false) {
            if (captureMissing) {
                report('Terminal unavailable. Draft kept.', true);
                return;
            }
            if (composer && deferred) return;
            const sentKey = draftKey;
            const sharing = composer && !activeQuestion && attachments.ready();
            if ((!action.trim() && !sharing) || (composer && dictation.active()) || (sharing && activeQuestion)) return;
            if (sharing && !drafts.has(draftKey)) drafts.set(draftKey,{text:action,questionID:''});
            const draft = composer ? drafts.get(draftKey) : null;
            if (composer && (!draft || draftContextChanged(draft))) {
                report(staleDraft, true);
                return;
            }
            if (composer && needsReview(draft) && !retry) {
                const pending = draftsToReview.get(draftKey).pending;
                report(pending ? pendingSubmission : reviewSubmission, !pending);
                return;
            }
            const current = inFlight.get(active);
            if (current) {
                if (current.openingQuestion && questionID && questionID === activeQuestion &&
                    questionID !== current.openingQuestion && action !== 'open') {
                    current.queuedChoice = { action, label, questionID, pane: active };
                    report('Sending choice…');
                }
                return;
            }
            if (composer && activeQuestion && !acceptsQuestionReply) {
                report('Use the question controls in Chat.');
                return;
            }
            if (!connected || !active || pendingSelection !== null || changingSessions) {
                report(pendingSelection !== null ? 'Switching sessions…' : 'Waiting for an active session.');
                return;
            }
            const target = active;
            if (composer) questionID = draft.questionID;
            if (terminalKey) questionID = activeQuestion;
            const confirm = confirmsSubmission;
            const targetSession = sessionID;
            const params = new URLSearchParams({ action, pane_id: target });
            if (questionID) params.set('question_id', questionID);
            if (terminalKey) params.set('terminal_key', '1');
            if (composer) params.set('message', '1');
            if ((terminalKey || composer && !questionID) && sessionID) params.set('session_id', sessionID);
            const direct = composer && !questionID && !sharing && !shell.classList.contains('terminal-mode') ? delivery : null;
            if (composer && !questionID && terminalRevision && !direct) {
                if (sharing) {
                    report('Wait for a verified conversation before sharing files.', true);
                    return;
                }
                if (shell.classList.contains('terminal-mode')) {
                    params.set('terminal_revision', terminalRevision);
                } else {
                    if (retry) {
                        report('Thread unverified. Draft kept. Check Chat before retrying.', true);
                        return;
                    }
                    if (!deferred) {
                        deferred = { key:sentKey, thread:transcriptID, draft, until:Date.now()+15000, timer:setTimeout(cancelDeferred,15000) };
                        report('Verifying thread for up to 15 seconds. Cancel keeps your draft.');
                        updateSendButton();
                    }
                    return;
                }
            }
            if (composer && action.includes('\n')) params.set('multiline', '1');
            const job = { composer, openingQuestion: !composer && action === 'open' ? questionID : '' };
            inFlight.set(target, job);
            try {
                if (composer) showDraft();
                report(job.openingQuestion ? 'Opening question…' : 'Sending…');
                updateSendButton();
                const at = new Date();
                if (sharing) {
                    const result = await attachments.share(target,action);
                    if (retry) draftsToReview.delete(sentKey);
                    if (drafts.get(sentKey) === draft) drafts.delete(sentKey);
                    if (active === target && targetSession === sessionID) onSend(result.text,target,{questionID,at,composer});
                    if (active === target) report(result.status === 202 ? pendingSubmission : 'Sent to agent');
                    if (onSuccess) onSuccess();
                    return;
                }
                if (composer && !questionID) saveDraft(sentKey,at);
                const nonce = composer && !questionID ? Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('') : '';
                if (nonce) params.set('nonce', nonce);
                if (direct) {
                    let response;
                    try {
                        response = await fetch('/api/chats/'+direct.key, {
                            method:'POST', headers:{'Content-Type':'application/json'}, signal:AbortSignal.timeout(20000),
                            body:JSON.stringify({text:action,revision:direct.revision,nonce})
                        });
                    } catch {
                        draftsToReview.set(sentKey, { draft, at });
                        throw Error(reviewSubmission);
                    }
                    if (!response.ok) {
                        if (response.status >= 500) draftsToReview.set(sentKey, { draft, at });
                        throw Error(response.status===409 ? 'Thread changed. Draft kept.' : reviewSubmission);
                    }
                    if (retry) draftsToReview.delete(sentKey);
                    if (drafts.get(sentKey)===draft) drafts.delete(sentKey);
                    if (sentKey===draftKey) report('Sent to linked conversation');
                    if (onSuccess) onSuccess();
                    return;
                }
                let response;
                try {
                    response = await fetch(viewURL('/action'), { method: 'POST', body: params, signal: AbortSignal.timeout(20000) });
                } catch {
                    if (!composer) throw Error('Delivery unconfirmed. Check the current prompt.');
                    draftsToReview.set(sentKey, { draft, at });
                    throw Error(reviewSubmission);
                }
                if (composer && response.status === 202) {
                    draftsToReview.set(sentKey, { draft, at, pending: true });
                    if (drafts.get(sentKey) === draft) drafts.delete(sentKey);
                    if (sentKey === draftKey && pendingSelection === null) {
                        report(pendingSubmission);
                        confirmReviewedDraft();
                    }
                    return;
                }
                if (!response.ok) {
                    if (composer && [502,504].includes(response.status)) draftsToReview.set(sentKey, { draft, at });
                    const messages = {
                        400: 'Invalid message. Check the text and try again.',
                        412: 'Read the entire option in Codex before choosing it.',
                        413: composer ? 'Message exceeds 120 KiB of UTF-8 text. Shorten it before sending.' : 'Request too large.',
                        409: terminalKey ? 'The terminal changed. Check the current prompt before sending a key.' :
                            questionID ? 'This request changed. Check Chat for the current options.' :
                            composer ? 'The session changed or needs input. Review Chat before sending.' : 'This request was already handled.',
                        422: 'This pane is not ready for multiline input. Check the agent in Terminal.',
                        429: 'A message is already being sent to this session.',
                        502: composer ? reviewSubmission : 'Could not confirm delivery. Review the current prompt in Terminal.',
                        504: composer ? reviewSubmission : 'The agent did not confirm the response. Review the current prompt in Terminal.'
                    };
                    throw new Error(messages[response.status] || 'The agent did not accept the message.');
                }
                if (retry) draftsToReview.delete(sentKey);
                if (composer && drafts.get(sentKey) === draft) {
                    drafts.delete(sentKey);
                }
                if (!terminalKey && active === target && targetSession === sessionID && (composer || !questionID || action !== 'open')) {
                    onSend(composer ? action : (label || action.toUpperCase()), target, { questionID, at, composer });
                }
                if (active === target && pendingSelection === null) {
                    report(terminalKey ? 'Key sent to terminal' :
                        !composer && questionID && action === 'open' ? (activeQuestion === questionID ? 'Opening question…' : '') :
                        questionID ? 'Terminal updated' : composer && confirm ? 'Submission observed' : composer ? 'Sent to terminal' : 'Sent');
                }
                if (onSuccess) onSuccess();
            } catch (error) {
                if (active === target && pendingSelection === null) report(error.message || 'Could not send.', true);
            } finally {
                inFlight.delete(target);
                if (composer) saveDraft(sentKey);
                if (composer && active === target) showDraft();
                const next = job.queuedChoice;
                updateSendButton();
                if (next && next.pane === active && targetSession === sessionID && next.questionID === activeQuestion) {
                    send(next.action, false, next.label, next.questionID);
                }
            }
        }

        clearButton.addEventListener('click', () => {
            cancelDeferred();
            if (!activeQuestion) attachments.clear();
            if (needsReview(drafts.get(draftKey))) draftsToReview.delete(draftKey);
            drafts.delete(draftKey);
            saveDraft(draftKey);
            showDraft();
            report('');
            updateSendButton();
            input.focus();
        });
        restoreButton.addEventListener('click', () => {
            const review = draftsToReview.get(draftKey);
            if (inFlight.has(active) || drafts.has(draftKey) || !review) return;
            drafts.set(draftKey, review.draft);
            showDraft();
            report(review.pending ? pendingSubmission : reviewSubmission, !review.pending);
            updateSendButton();
            input.focus();
        });
        input.addEventListener('input', () => {
            resizeDraft();
            cancelDeferred();
            if (input.value) {
                const questionID = drafts.get(draftKey)?.questionID ?? replyTarget();
                const draft = { text: input.value, questionID };
                drafts.set(draftKey, draft);
                if (!inFlight.has(active) && needsReview(draft)) {
                    const pending = draftsToReview.get(draftKey).pending;
                    report(pending ? pendingSubmission : reviewSubmission, !pending);
                }
            } else {
                drafts.delete(draftKey);
                if (status.textContent === staleDraft) report('');
            }
            saveDraft(draftKey);
            updateSendButton();
        });
        form.addEventListener('submit', event => {
            event.preventDefault();
            if (deferred) return cancelDeferred();
            const draft = drafts.get(draftKey);
            if (needsReview(draft)) {
                // A keyboard shortcut or automatic resume cannot authorize a duplicate.
                if (event.submitter !== sendButton || sendButton.disabled || sendButton.textContent !== 'Retry') {
                    report(reviewSubmission, true);
                    return;
                }
                return send(input.value, true, '', '', false, true);
            }
            return send(input.value, true);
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
                cancelDeferred();
                settings.close();
                updateSendButton();
            },
            update(data) {
                connected = true;
                captureMissing = captureUnavailable(data);
                const missingReview = data.waiting && data.prompt_type === 'terminal_review' && !data.interaction;
                const nextQuestion = data.interaction?.id || (missingReview ? 'terminal-review' : '');
                if (activeQuestion !== nextQuestion && status.textContent === 'Opening question…') report('');
                activeQuestion = nextQuestion;
                acceptsQuestionReply = data.interaction?.input === 'reply';
                for (const key of form.parentElement.querySelectorAll('[data-terminal-key]')) {
                    key.disabled = captureMissing || data.interaction?.state === 'sending' || Boolean(data.native_request) || missingReview || Boolean(data.interaction && data.interaction.input !== 'review');
                }
                const next = data.pane_id || '';
                selected = data.selected_pane || '';
                sessionID = data.attachment_session || data.activity?.session || '';
                const key = composerKey(next, sessionID, replyTarget());
                if (key !== draftKey) {
                    draftKey = key;
                    restoreDraft(key);
                    showDraft();
                }
                terminalRevision = data.terminal_revision || '';
                transcriptID = data.archive?.session || (data.activity?.recovered ? data.activity.session : '');
                delivery = data.delivery || data.archive?.delivery || null;
                latestMessages = data.activity?.messages;
                if (next !== active) {
                    active = next;
                    for (const row of activity.querySelectorAll('[data-message-pane]')) {
                        row.hidden = row.dataset.messagePane !== active;
                    }
                    if (pendingSelection === null) {
                        const review = draftsToReview.get(draftKey);
                        const pending = review?.pending;
                        report(!review ? '' : pending ? pendingSubmission : reviewSubmission, Boolean(review && !pending));
                    }
                    onSessionChange();
                }
                if (pendingSelection !== null && selected === pendingSelection && (selected === '' || active === selected)) {
                    finishSelection();
                }
                const sessionName = data.title || active || 'Agent output';
                const source = Array.isArray(latestMessages) ? 'Native transcript' : 'Terminal only';
                const title = data.archive ? 'History · ' + sessionName : sessionName + ' · ' + source;
                paneLabel = title;
                if (!chat && paneTitle.textContent !== title) {
                    paneTitle.textContent = title;
                    paneTitle.title = title;
                }
                const panes = data.panes || [];
                const activeSession = panes.find(pane => pane.pane_id === active);
                fileSession = activeSession?.agent && activeSession.backend !== 'core' ? data.attachment_session || '' : '';
                confirmsSubmission = Boolean(data.codex_activity && activeSession?.backend === 'herdr');
                confirmReviewedDraft();
                if (!inFlight.has(active) && draftContextChanged(drafts.get(draftKey))) report(staleDraft, true);
                else if (status.textContent === staleDraft) report('');
                sourcePane = activeSession?.backend === 'herdr' ? active : '';
                herdrAvailable = panes.some(pane => pane.backend === 'herdr') || (data.herdr_online && !panes.length);
                const count = document.getElementById('pendingCount');
                if (count) {
                    count.hidden = !data.pending_requests;
                    count.textContent = String(data.pending_requests || 0);
                }
                usePaneActivity = Boolean(data.waiting || data.native_request || Array.isArray(data.activity?.messages));
                latestPanes = panes;
                updateChat(data.chats || []);
                updatePermissions(data,activeSession);
                renderList(panes);
                if (captureMissing || data.waiting || data.native_request) cancelDeferred();
                else resumeDeferred();
                updateSendButton();
            }
        };
    }
`
