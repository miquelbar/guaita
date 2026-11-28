package server

import (
	"encoding/base64"
	"fmt"

	"github.com/skip2/go-qrcode"
)

// AdminPageData contains parameters needed to render the Localhost Admin Control Center.
type AdminPageData struct {
	PairingURL     string
	QRCodeBase64   string
	SessionDays    int
	SessionToken   string
	LocalIP        string
	Port           string
	NtfyTopic      string
	NtfyURL        string
	NtfyQRBase64   string
	TelegramActive bool
	CSPNonce       string
}

// GenerateQRBase64 encodes a target URL into a Base64-encoded PNG image string.
func GenerateQRBase64(targetURL string) string {
	pngBytes, err := qrcode.Encode(targetURL, qrcode.Medium, 240)
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(pngBytes)
}

// RenderMobileHTML renders the mobile-optimized Sentinel Gate interface in English.
func RenderMobileHTML(sessionDays int) string {
	return RenderMobileHTMLWithNonce(sessionDays, "")
}

// RenderMobileHTMLWithNonce renders the mobile-optimized Sentinel Gate interface with a CSP script nonce.
func RenderMobileHTMLWithNonce(sessionDays int, nonce string) string {
	return fmt.Sprintf(mobileTemplate, sessionDays, nonce)
}

// RenderAdminHTML renders the full Localhost Admin & Control Center interface in English.
func RenderAdminHTML(data AdminPageData) string {
	tgStatus := "Loading…"
	if data.TelegramActive {
		tgStatus = "On"
	}

	return fmt.Sprintf(adminTemplate,
		data.LocalIP,
		data.Port,
		data.SessionDays,
		data.QRCodeBase64,
		data.PairingURL,
		data.NtfyQRBase64,
		data.NtfyTopic,
		data.NtfyURL,
		tgStatus,
		data.CSPNonce,
	)
}

const mobileTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover, interactive-widget=resizes-content">
    <title>Guaita // Mobile Sentinel</title>
    <link rel="manifest" href="/manifest.json">
    <meta name="apple-mobile-web-app-capable" content="yes">
    <meta name="apple-mobile-web-app-status-bar-style" content="black-translucent">
    <meta name="apple-mobile-web-app-title" content="Guaita">
    <style>
        :root {
            --bg: #0b0f19;
            --surface: #141c2e;
            --surface-hover: #1a253d;
            --surface-border: #22304d;
            --agent-bubble: #172138;
            --user-bubble: #1e3a5f;
            --accent: #38bdf8;
            --success: #10b981;
            --danger: #ef4444;
            --warning: #f59e0b;
            --text: #f8fafc;
            --text-dim: #94a3b8;
        }
        * { box-sizing: border-box; -webkit-tap-highlight-color: transparent; }
        html, body {
            height: 100vh;
            height: 100dvh;
            margin: 0;
            padding: 0;
            background-color: var(--bg);
            color: var(--text);
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
            overflow: hidden;
        }
        body {
            display: flex;
            flex-direction: column;
        }
        header {
            padding: 12px 16px;
            padding-top: max(12px, env(safe-area-inset-top));
            background: rgba(11, 15, 25, 0.95);
            backdrop-filter: blur(12px);
            border-bottom: 1px solid var(--surface-border);
            display: flex;
            justify-content: space-between;
            align-items: center;
            z-index: 50;
            flex-shrink: 0;
        }
        .header-brand {
            display: flex;
            align-items: center;
            gap: 10px;
        }
        .avatar-circle {
            width: 32px;
            height: 32px;
            border-radius: 50%%;
            background: linear-gradient(135deg, #0284c7, #0f172a);
            display: flex;
            align-items: center;
            justify-content: center;
            font-size: 14px;
            border: 1px solid rgba(56, 189, 248, 0.4);
        }
        .brand-text h1 { font-size: 0.95rem; margin: 0; font-weight: 600; letter-spacing: -0.01em; }
        .brand-text .status-subtitle { font-size: 0.7rem; color: var(--success); display: flex; align-items: center; gap: 4px; }
        .view-toggle {
            display: flex;
            background: var(--surface);
            border: 1px solid var(--surface-border);
            border-radius: 20px;
            padding: 2px;
        }
        .toggle-btn {
            background: transparent;
            border: none;
            color: var(--text-dim);
            padding: 4px 10px;
            font-size: 0.72rem;
            font-weight: 600;
            border-radius: 16px;
            cursor: pointer;
            touch-action: manipulation;
        }
        .toggle-btn.active {
            background: var(--accent);
            color: #0b0f19;
        }

        /* Chat area */
        .chat-container {
            flex: 1;
            overflow-y: auto;
            -webkit-overflow-scrolling: touch;
            padding: 16px;
            display: flex;
            flex-direction: column;
            gap: 16px;
            position: relative;
        }

        /* Agent Live State Banner */
        @keyframes dot-pulse {
            0%%, 100%% { transform: scale(1); opacity: 1; }
            50%% { transform: scale(1.35); opacity: 0.55; }
        }
        @keyframes pulse-warning {
            0%% { border-color: rgba(245, 158, 11, 0.45); box-shadow: 0 0 0 0 rgba(245, 158, 11, 0.2); }
            50%% { border-color: rgba(245, 158, 11, 1); box-shadow: 0 0 12px 2px rgba(245, 158, 11, 0.32); }
            100%% { border-color: rgba(245, 158, 11, 0.45); box-shadow: 0 0 0 0 rgba(245, 158, 11, 0.2); }
        }

        .btn-jump-bottom {
            display: none;
            position: absolute;
            bottom: 10px;
            right: 12px;
            background: rgba(14, 165, 233, 0.92);
            color: #0b0f19;
            border: none;
            border-radius: 99px;
            padding: 5px 12px;
            font-size: 0.72rem;
            font-weight: 700;
            cursor: pointer;
            box-shadow: 0 4px 10px rgba(0,0,0,0.45);
            z-index: 20;
            touch-action: manipulation;
        }

        /* Action approval / question banner */
        .approval-card {
            background: rgba(239, 68, 68, 0.08);
            border: 1px solid var(--danger);
            border-radius: 12px;
            padding: 14px;
            margin-top: 10px;
            animation: pulse-border 2s infinite;
        }
        .approval-card.question-mode {
            background: rgba(245, 158, 11, 0.11);
            border-color: var(--warning);
            animation: pulse-warning 2s infinite;
        }
        @keyframes pulse-border {
            0%% { border-color: rgba(239, 68, 68, 0.4); box-shadow: 0 0 0 0 rgba(239, 68, 68, 0.2); }
            50%% { border-color: rgba(239, 68, 68, 1); box-shadow: 0 0 12px 2px rgba(239, 68, 68, 0.3); }
            100%% { border-color: rgba(239, 68, 68, 0.4); box-shadow: 0 0 0 0 rgba(239, 68, 68, 0.2); }
        }
        .approval-title {
            font-size: 0.82rem;
            font-weight: 700;
            color: var(--danger);
            display: flex;
            align-items: center;
            gap: 6px;
            margin-bottom: 6px;
            text-transform: uppercase;
            letter-spacing: 0.04em;
        }
        .approval-card.question-mode .approval-title {
            color: #fbbf24;
        }
        .action-pills {
            display: grid;
            grid-template-columns: 1fr 1fr;
            gap: 8px;
            margin-top: 10px;
        }
        .pill-btn {
            border: none;
            padding: 14px;
            font-size: 0.92rem;
            font-weight: 600;
            border-radius: 10px;
            cursor: pointer;
            display: flex;
            align-items: center;
            justify-content: center;
            gap: 6px;
            touch-action: manipulation;
            transition: transform 0.1s active, opacity 0.2s;
        }
        .pill-btn:active { transform: scale(0.96); opacity: 0.9; }
        .pill-approve { background: var(--success); color: #fff; }
        .pill-reject { background: var(--danger); color: #fff; }
        .pill-reply {
            background: var(--warning);
            color: #0b0f19;
            grid-column: 1 / -1;
            font-weight: 700;
        }
        .pill-secondary {
            background: var(--surface-hover);
            color: var(--text);
            border: 1px solid var(--surface-border);
            padding: 10px;
            font-size: 0.82rem;
        }
        .action-pills-column {
            display: flex;
            flex-direction: column;
            gap: 8px;
            margin-top: 10px;
        }
        .pill-option {
            background: var(--surface-hover);
            border: 1px solid var(--surface-border);
            color: var(--text);
            text-align: left;
            justify-content: flex-start;
            padding: 10px 14px;
            line-height: 1.35;
            font-size: 0.85rem;
            font-weight: 500;
        }
        .pill-option.pill-approve {
            background: rgba(34, 197, 94, 0.15);
            border: 1px solid var(--success);
            color: #86efac;
        }
        .pill-option.pill-always {
            background: rgba(56, 189, 248, 0.15);
            border: 1px solid var(--accent);
            color: #7dd3fc;
        }
        .pill-option.pill-reject {
            background: rgba(239, 68, 68, 0.15);
            border: 1px solid var(--danger);
            color: #fca5a5;
        }
        .opt-key-badge {
            display: inline-flex;
            align-items: center;
            justify-content: center;
            min-width: 22px;
            height: 22px;
            padding: 0 6px;
            background: rgba(0, 0, 0, 0.45);
            border: 1px solid rgba(255, 255, 255, 0.15);
            border-radius: 6px;
            font-family: var(--font-mono, monospace);
            font-size: 0.75rem;
            font-weight: 700;
            color: #fff;
            margin-right: 8px;
            flex-shrink: 0;
        }
        .opt-label {
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: normal;
            word-break: break-word;
        }

        /* Floating ChatGPT-style input bar */
        .bottom-bar {
            padding: 10px 16px;
            padding-bottom: max(16px, env(safe-area-inset-bottom));
            padding-left: max(16px, env(safe-area-inset-left));
            padding-right: max(16px, env(safe-area-inset-right));
            background: rgba(11, 15, 25, 0.98);
            backdrop-filter: blur(16px);
            border-top: 1px solid var(--surface-border);
            flex-shrink: 0;
            position: relative;
            z-index: 100;
        }
        .quick-chips {
            display: flex;
            gap: 6px;
            overflow-x: auto;
            padding-bottom: 8px;
            scrollbar-width: none;
            -webkit-overflow-scrolling: touch;
        }
        .quick-chips::-webkit-scrollbar { display: none; }
        .chip {
            background: var(--surface);
            border: 1px solid var(--surface-border);
            color: var(--text-dim);
            font-size: 0.76rem;
            padding: 6px 12px;
            border-radius: 99px;
            white-space: nowrap;
            cursor: pointer;
            font-weight: 500;
            touch-action: manipulation;
        }
        .chip:active { border-color: var(--accent); color: var(--accent); background: var(--surface-hover); }
        .input-pill-box {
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
        .terminal-fullscreen {
            flex: 1;
            padding: 14px;
            font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
            font-size: 11.5px;
            line-height: 1.5;
            white-space: pre-wrap;
            overflow-wrap: anywhere;
            background: #050811;
            color: #cbd5e1;
            overflow-y: auto;
            -webkit-overflow-scrolling: touch;
            display: none;
        }
    ` + workspaceCSS + `
    </style>
</head>
<body>
    <header class="mobile-header">
        <div class="header-brand">
            <div class="avatar-circle">🛡️</div>
            <div class="brand-text">
                <h1 id="mobilePaneTitle">Guaita</h1>
                <div id="connStatus" class="status-subtitle">● Connecting...</div>
            </div>
        </div>
        <div style="display: flex; align-items: center; gap: 8px;">
            <button type="button" id="mobileSessionsToggle" class="sessions-toggle" aria-expanded="false" aria-controls="mobileSessions">Sessions</button>
            <div class="view-toggle">
                <button type="button" id="tabChat" aria-pressed="true" class="toggle-btn active" data-view="chat">Activity</button>
                <button type="button" id="tabTerminal" aria-pressed="false" class="toggle-btn" data-view="terminal">Terminal</button>
            </div>
        </div>
    </header>

    <div class="mobile-workspace">
        <nav id="mobileSessions" class="session-sidebar" aria-label="Sessions">
            <h2>Sessions</h2>
            <div class="session-list">Loading sessions…</div>
            <div class="session-preferences">
                <label class="telegram-toggle">
                    <input id="mobileTelegram" type="checkbox" role="switch" disabled aria-describedby="mobileTelegramStatus">
                    <span>Telegram notifications</span>
                </label>
                <p id="mobileTelegramStatus" class="session-preference-status" role="status"></p>
            </div>
        </nav>
        <main class="mobile-session">
    <section id="mobileActiveQuestion" class="active-question" aria-label="Active question" hidden>
        <div class="conversation-text" aria-live="polite"></div>
    </section>
    <div class="activity-view" id="mobileActivity">
    <div id="chatView" class="chat-container activity-scroll" tabindex="0" aria-label="Agent conversation">
        ` + conversationStatusHTML + `
        <div id="approvalCard" class="approval-card" style="display: none;">
            <button type="button" class="pill-btn pill-reply open-question" data-action="open" hidden>Open question</button>
            <button type="button" id="reviewTerminalMobile" class="review-terminal">Review in Terminal</button>
            <div id="optionsPillsMobile" class="action-pills-column" style="display: none;"></div>
            <div id="confirmPillsMobile" class="action-pills">
                <button type="button" class="pill-btn pill-approve" data-action="approve">✓ APPROVE (Y)</button>
                <button type="button" class="pill-btn pill-reject" data-action="reject">✕ REJECT (N)</button>
            </div>
            <div id="questionPillsMobile" class="action-pills" style="display: none;">
                <button type="button" id="btnFocusReplyMobile" class="pill-btn pill-reply">Reply</button>
                <button type="button" class="pill-btn pill-secondary" data-action="enter">Send Enter</button>
                <button type="button" class="pill-btn pill-secondary" data-action="esc">Cancel (Esc)</button>
            </div>
        </div>
    </div>
    <button type="button" id="btnJumpTermMobile" class="btn-jump-bottom">Latest messages</button>
    </div>

    <!-- Terminal view -->
    <div id="rawTerminalWrap" class="activity-view" style="display: none;">
        <div id="rawTerminalView" class="terminal-fullscreen raw-output" tabindex="0" aria-label="Terminal output" style="display: block;"></div>
        <button type="button" id="btnJumpRawMobile" class="btn-jump-bottom">Latest output</button>
    </div>

    <!-- Session composer -->
    <div class="bottom-bar">
        <div class="quick-chips">
            <button type="button" class="chip" data-action="approve">✓ Approve (Y)</button>
            <button type="button" class="chip" data-action="reject">✕ Reject (N)</button>
            <button type="button" class="chip" data-action="enter">↵ Enter</button>
            <button type="button" class="chip" data-action="esc">⎋ Esc</button>
        </div>
        <form id="mobileInputForm" class="input-pill-box">
            <textarea id="userInput" class="chat-input session-draft" rows="1" aria-label="Message to agent" placeholder="Message to agent" enterkeyhint="enter" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false"></textarea>
            <button type="submit" class="btn-send-round session-send">Send</button>
        </form>
        <div class="composer-meta">
            <span id="mobileFeedback" role="status"></span>
            <span>Expires in %d days</span>
        </div>
    </div>
        </main>
    </div>

<script nonce="%s">
    ` + workspaceScript + `
    // Strip any leftover token query param from browser history; auth relies on HttpOnly cookie.
    if (window.location.search.includes('token=')) {
        try { window.history.replaceState({}, document.title, window.location.pathname); } catch(e){}
    }
    try { localStorage.removeItem('guaita_session_token'); } catch(e){}

    let ws;
    let reconnectInterval = 1000;
    const connStatus = document.getElementById('connStatus');
    const rawTerminal = document.getElementById('rawTerminalView');
    const rawTerminalWrap = document.getElementById('rawTerminalWrap');
    const approvalCard = document.getElementById('approvalCard');
    const optionsPillsMobile = document.getElementById('optionsPillsMobile');
    const confirmPillsMobile = document.getElementById('confirmPillsMobile');
    const questionPillsMobile = document.getElementById('questionPillsMobile');
    const btnFocusReplyMobile = document.getElementById('btnFocusReplyMobile');
    const chatContainer = document.getElementById('chatView');
    const mobileForm = document.getElementById('mobileInputForm');
    const userInputEl = document.getElementById('userInput');
    const btnJumpTermMobile = document.getElementById('btnJumpTermMobile');
    const btnJumpRawMobile = document.getElementById('btnJumpRawMobile');
    let wasWaiting = false;

    function createScrollTracker(el, jumpBtn) {
        let pinned = true;
        let isTouching = false;
        let pendingMutate = null;

        const checkPinned = () => {
            if (!el) return true;
            // 15px tolerance buffer: prevents subpixel rounding issues while ensuring
            // that user scrolling up (> 15px) immediately unpins and prevents rubber-banding down.
            const dist = el.scrollHeight - el.scrollTop - el.clientHeight;
            return dist <= 15;
        };

        const updateJumpBtn = () => {
            if (jumpBtn) {
                jumpBtn.style.display = pinned ? 'none' : 'block';
            }
        };

        if (el) {
            el.addEventListener('touchstart', () => {
                isTouching = true;
            }, { passive: true });

            const endTouch = () => {
                isTouching = false;
                if (pendingMutate) {
                    const fn = pendingMutate;
                    pendingMutate = null;
                    tracker.update(fn);
                }
            };

            el.addEventListener('touchend', endTouch, { passive: true });
            el.addEventListener('touchcancel', endTouch, { passive: true });

            el.addEventListener('wheel', () => {
                pinned = checkPinned();
                updateJumpBtn();
            }, { passive: true });

            el.addEventListener('scroll', () => {
                pinned = checkPinned();
                updateJumpBtn();
            }, { passive: true });
        }

        if (jumpBtn && el) {
            jumpBtn.addEventListener('click', () => {
                pinned = true;
                el.scrollTop = el.scrollHeight;
                updateJumpBtn();
            });
        }

        const tracker = {
            isPinned: () => pinned,
            update: (mutateFn) => {
                if (!el) { mutateFn(); return; }
                if (isTouching) {
                    // Do not mutate DOM or disturb user gesture while their finger is touching/swiping
                    pendingMutate = mutateFn;
                    return;
                }
                const wasPinned = pinned;
                const prevTop = el.scrollTop;
                const message = mutateFn();
                if (wasPinned) {
                    scrollToLatestMessage(el, message);
                } else {
                    el.scrollTop = prevTop;
                }
                pinned = checkPinned();
                updateJumpBtn();
            },
            scrollToBottom: () => {
                if (!el) return;
                pinned = true;
                el.scrollTop = el.scrollHeight;
                updateJumpBtn();
            }
        };
        return tracker;
    }

    const chatTracker = createScrollTracker(chatContainer, btnJumpTermMobile);
    const rawTracker = createScrollTracker(rawTerminal, btnJumpRawMobile);

    const activity = createConversation(chatContainer, approvalCard, document.getElementById('mobileActiveQuestion'));
    const terminal = createTerminalHistory(rawTerminal, rawTracker);
    const workspace = createSessionWorkspace({
        sidebar: 'mobileSessions', toggle: 'mobileSessionsToggle', title: 'mobilePaneTitle',
        feedback: 'mobileFeedback', form: mobileForm, input: userInputEl,
        activity: chatContainer,
        onSessionChange: () => chatTracker.scrollToBottom(),
        onSend: (text, paneID, questionID) => chatTracker.update(() => activity.sent(text, paneID, questionID)),
        onSuccess: () => { if (navigator.vibrate) navigator.vibrate(50); }
    });

    const mobileTelegram = document.getElementById('mobileTelegram');
    const mobileTelegramStatus = document.getElementById('mobileTelegramStatus');
    let remoteTelegramPreference;
    let remoteTelegramBusy = false;

    async function syncRemoteTelegram(enabled) {
        if (remoteTelegramBusy) return;
        remoteTelegramBusy = true;
        mobileTelegram.disabled = true;
        mobileTelegramStatus.textContent = enabled === undefined ? 'Checking status…' : 'Saving…';
        mobileTelegramStatus.dataset.error = 'false';
        try {
            const response = await fetch('/api/telegram/preference', enabled === undefined ? {} : {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ enabled })
            });
            if (!response.ok) {
                if (response.status === 401) {
                    remoteTelegramPreference = undefined;
                    throw new Error('Session expired. Scan a new pairing QR code.');
                }
                throw new Error(enabled === undefined ? 'Could not check Telegram status.' : 'Could not save the setting.');
            }
            remoteTelegramPreference = await response.json();
            mobileTelegramStatus.textContent = !remoteTelegramPreference.configured ? 'Set up Telegram in the local dashboard.' :
                'Applies to the shared Telegram chat.';
        } catch (error) {
            if (enabled === undefined) remoteTelegramPreference = undefined;
            mobileTelegramStatus.textContent = error.message || 'Telegram status unavailable.';
            mobileTelegramStatus.dataset.error = 'true';
        } finally {
            mobileTelegram.checked = Boolean(remoteTelegramPreference?.active);
            mobileTelegram.disabled = !remoteTelegramPreference?.configured;
            remoteTelegramBusy = false;
        }
    }

    document.getElementById('mobileSessionsToggle').addEventListener('click', event => {
        if (event.currentTarget.getAttribute('aria-expanded') === 'true') syncRemoteTelegram();
    });
    mobileTelegram.addEventListener('change', () => syncRemoteTelegram(mobileTelegram.checked));

    function switchView(mode) {
        document.querySelector('.mobile-session').classList.toggle('terminal-mode', mode === 'terminal');
        document.getElementById('tabChat').setAttribute('aria-pressed', String(mode === 'chat'));
        document.getElementById('tabTerminal').setAttribute('aria-pressed', String(mode === 'terminal'));
        if (mode === 'chat') {
            document.getElementById('mobileActivity').style.display = 'flex';
            if (rawTerminalWrap) rawTerminalWrap.style.display = 'none';
            else rawTerminal.style.display = 'none';
            document.getElementById('tabChat').classList.add('active');
            document.getElementById('tabTerminal').classList.remove('active');
        } else {
            document.getElementById('mobileActivity').style.display = 'none';
            if (rawTerminalWrap) rawTerminalWrap.style.display = 'flex';
            else rawTerminal.style.display = 'block';
            document.getElementById('tabTerminal').classList.add('active');
            document.getElementById('tabChat').classList.remove('active');
        }
        terminal.show(mode === 'terminal');
        if (mode === 'chat') activity.show();
    }
    document.getElementById('reviewTerminalMobile').addEventListener('click', () => {
        switchView('terminal');
        rawTerminal.focus();
    });

    function escapeHTML(str) {
        if (!str) return '';
        return String(str).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    }

    function updateMobileStateUI(data) {
        const isWaiting = Boolean(data.waiting);
        const isPendingQuestion = isWaiting && data.prompt_type === 'pending_question';
        const isGuardedChoice = data.prompt_type === 'codex_choice' || data.prompt_type === 'agy_choice';
        const isQuestion = isWaiting && (data.prompt_type === 'question' || isGuardedChoice);
        const openQuestion = approvalCard.querySelector('.open-question');
        openQuestion.hidden = !isPendingQuestion || !data.question_id;
        openQuestion.dataset.questionId = data.question_id || '';
        const isWorking = !isWaiting && data.agent_state === 'working';
        const isOffline = data.herdr_online === false;


        if (isOffline) {
            connStatus.style.color = 'var(--text-dim)';
            connStatus.innerText = '⚪ Backend Offline';
        } else if (isPendingQuestion || isQuestion) {
            connStatus.style.color = 'var(--warning)';
            connStatus.innerText = isPendingQuestion ? 'Question pending' : isGuardedChoice ? 'Choice required' : 'Waiting for reply';
        } else if (isWaiting) {
            connStatus.style.color = 'var(--danger)';
            connStatus.innerText = 'Approval required';
        } else if (isWorking) {
            connStatus.style.color = 'var(--accent)';
            connStatus.innerText = 'Working';
        } else {
            connStatus.style.color = 'var(--success)';
            connStatus.innerText = 'Idle';
        }

        const hasOptions = isWaiting && Array.isArray(data.prompt_options) && data.prompt_options.length > 0;

        if (isWaiting) {
            approvalCard.style.display = 'block';
            if (hasOptions) {
                approvalCard.classList.remove('question-mode');
                confirmPillsMobile.style.display = 'none';
                if (btnFocusReplyMobile) btnFocusReplyMobile.style.display = 'none';
                questionPillsMobile.style.display = isGuardedChoice ? 'none' : 'grid';
                optionsPillsMobile.style.display = 'flex';
                updatePromptOptions(optionsPillsMobile, data, opt => {
                    const btn = document.createElement('button');
                    btn.type = 'button';
                    let styleClass = 'pill-secondary';
                    let icon = '•';
                    if (opt.style === 'approve') {
                        styleClass = 'pill-approve';
                        icon = '✓';
                    } else if (opt.style === 'always') {
                        styleClass = 'pill-always';
                        icon = '⚡';
                    } else if (opt.style === 'reject') {
                        styleClass = 'pill-reject';
                        icon = '✕';
                    }
                    btn.className = 'pill-btn pill-option ' + styleClass;
                    btn.dataset.action = opt.key;
                    if (isGuardedChoice) btn.dataset.questionId = data.question_id || '';
                    btn.disabled = isGuardedChoice && !data.question_id;
                    btn.innerHTML = '<span class="opt-key-badge">' + escapeHTML(opt.key) + '</span><span class="opt-label">' + icon + ' ' + escapeHTML(opt.label) + '</span>';
                    return btn;
                });
                if (mobileForm) mobileForm.classList.remove('awaiting-reply');
                if (userInputEl) userInputEl.placeholder = isGuardedChoice ? 'Choose an option in Activity' : 'Enter a custom option';
            } else if (isPendingQuestion || isQuestion) {
                approvalCard.classList.add('question-mode');
                optionsPillsMobile.style.display = 'none';
                optionsPillsMobile.innerHTML = '';
                confirmPillsMobile.style.display = 'none';
                if (btnFocusReplyMobile) btnFocusReplyMobile.style.display = '';
                questionPillsMobile.style.display = isPendingQuestion ? 'none' : 'grid';
                if (mobileForm) mobileForm.classList.toggle('awaiting-reply', !isPendingQuestion);
                if (userInputEl) userInputEl.placeholder = isPendingQuestion ? 'Open the question in Activity' : 'Write your reply';
            } else {
                approvalCard.classList.remove('question-mode');
                optionsPillsMobile.style.display = 'none';
                optionsPillsMobile.innerHTML = '';
                confirmPillsMobile.style.display = 'grid';
                if (btnFocusReplyMobile) btnFocusReplyMobile.style.display = '';
                questionPillsMobile.style.display = 'none';
                if (mobileForm) mobileForm.classList.remove('awaiting-reply');
                if (userInputEl) userInputEl.placeholder = 'Message to agent';
            }

        } else {
            approvalCard.style.display = 'none';
            optionsPillsMobile.style.display = 'none';
            optionsPillsMobile.innerHTML = '';
            if (btnFocusReplyMobile) btnFocusReplyMobile.style.display = '';
            if (mobileForm) mobileForm.classList.remove('awaiting-reply');
            if (userInputEl) userInputEl.placeholder = 'Message to agent';
        }
    }

    function renderSnapshot(data, usingFallback) {
        workspace.update(data);
        terminal.receive(data.pane_id, data.output);
        const newPrompt = data.waiting && !wasWaiting;
        wasWaiting = Boolean(data.waiting);
        updateMobileStateUI(data);
        activity.updateQuestion(data);
        if (usingFallback && data.herdr_online) connStatus.innerText += ' · Refreshing';
        chatTracker.update(() => activity.receive(data));
        if (newPrompt && navigator.vibrate) navigator.vibrate([250, 100, 250, 100, 300]);
    }

    let reconnectTimer;
    let snapshotTimer;
    let lastFrame = 0;
    let lastSnapshot = 0;
    let polling = false;
    let sessionExpired = false;
    const snapshotInterval = 2000;
    const staleAfter = 4500;

    function markReconnecting() {
        connStatus.style.color = 'var(--text-dim)';
        connStatus.innerText = 'Reconnecting…';
        workspace.disconnect();
        activity.disconnect();
    }

    async function refreshSnapshot() {
        if (sessionExpired || polling || Date.now() - lastFrame < staleAfter) return;
        const frameAtStart = lastFrame;
        polling = true;
        const controller = new AbortController();
        const timeout = setTimeout(() => controller.abort(), staleAfter);
        try {
            const response = await fetch('/api/status', { signal: controller.signal, cache: 'no-store' });
            if (lastFrame !== frameAtStart) return;
            if (response.status === 401) {
                sessionExpired = true;
                clearTimeout(reconnectTimer);
                clearInterval(snapshotTimer);
                if (ws) ws.close();
                workspace.disconnect();
                activity.disconnect(true);
                connStatus.style.color = 'var(--warning)';
                connStatus.innerText = 'Session expired · Scan the pairing QR';
                return;
            }
            if (!response.ok) throw new Error('Status refresh failed');
            const data = await response.json();
            if (lastFrame !== frameAtStart) return;
            renderSnapshot(data, true);
            lastSnapshot = Date.now();
        } catch {
            if (Date.now() - Math.max(lastFrame, lastSnapshot) >= staleAfter) markReconnecting();
        } finally {
            clearTimeout(timeout);
            polling = false;
        }
    }

    function scheduleReconnect() {
        if (sessionExpired || reconnectTimer) return;
        reconnectTimer = setTimeout(() => {
            reconnectTimer = null;
            connect();
        }, reconnectInterval);
        reconnectInterval = Math.min(reconnectInterval * 1.5, 10000);
    }

    function connect() {
        if (sessionExpired || (ws && (ws.readyState === WebSocket.CONNECTING || ws.readyState === WebSocket.OPEN))) {
            return;
        }
        const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
        const socket = new WebSocket(` + "`" + `${protocol}//${location.host}/ws` + "`" + `);
        ws = socket;
        let deadline = setTimeout(() => socket.close(), staleAfter);
        socket.onmessage = event => {
            try {
                renderSnapshot(JSON.parse(event.data), false);
                lastFrame = Date.now();
                reconnectInterval = 1000;
                clearTimeout(deadline);
                deadline = setTimeout(() => socket.close(), staleAfter);
            } catch (error) {
                console.error('Could not render session status:', error);
            }
        };
        socket.onclose = () => {
            clearTimeout(deadline);
            if (sessionExpired) return;
            if (!lastSnapshot || Date.now() - lastSnapshot >= staleAfter) markReconnecting();
            lastFrame = 0;
            refreshSnapshot();
            scheduleReconnect();
        };
    }

    document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'visible') {
            refreshSnapshot();
            connect();
        }
    });

    document.addEventListener('click', (e) => {
        if (e.target.closest('#btnFocusReplyMobile')) {
            if (userInputEl) {
                userInputEl.focus();
                userInputEl.scrollIntoView({ block: 'nearest' });
            }
            return;
        }
        const viewBtn = e.target.closest('[data-view]');
        if (viewBtn) {
            switchView(viewBtn.dataset.view);
            return;
        }
        const actionBtn = e.target.closest('[data-action]');
        if (actionBtn) {
            workspace.send(actionBtn.dataset.action, false,
                actionBtn.querySelector('.opt-label')?.textContent.trim() || actionBtn.textContent.trim(),
                actionBtn.dataset.questionId);
        }
    });

    snapshotTimer = setInterval(refreshSnapshot, snapshotInterval);
    connect();
</script>
</body>
</html>`

const adminTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Guaita // Localhost Admin & Control Center</title>
    <style>
        :root {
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
        * { box-sizing: border-box; }
        body {
            background-color: var(--bg);
            color: var(--text);
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
            margin: 0;
            padding: 20px 24px;
            display: flex;
            flex-direction: column;
            min-height: 100vh;
        }
        header {
            display: grid;
            grid-template-columns: 1fr auto 1fr;
            align-items: center;
            gap: 16px;
            border-bottom: 1px solid var(--surface-border);
            padding-bottom: 14px;
            margin-bottom: 20px;
        }
        #connStatus {
            justify-self: end;
        }
        .header-title {
            display: flex;
            align-items: center;
            gap: 10px;
            flex-wrap: wrap;
        }
        h1 { font-size: 1.3rem; margin: 0; font-weight: 700; letter-spacing: -0.02em; display: flex; align-items: center; gap: 8px; }
        .badge {
            font-size: 0.72rem;
            background: var(--accent-dim);
            color: var(--accent);
            padding: 4px 10px;
            border-radius: 99px;
            border: 1px solid rgba(56, 189, 248, 0.25);
            font-weight: 600;
        }
        .badge-admin {
            background: rgba(16, 185, 129, 0.15);
            color: var(--success);
            border-color: rgba(16, 185, 129, 0.3);
        }
        .card {
            background: var(--surface);
            border: 1px solid var(--surface-border);
            border-radius: 14px;
            padding: 18px;
            margin-bottom: 18px;
            display: flex;
            flex-direction: column;
        }
        .card-header {
            display: flex;
            justify-content: space-between;
            align-items: center;
            margin-bottom: 14px;
            font-size: 0.9rem;
            font-weight: 600;
            color: var(--accent);
        }
        .qr-box {
            text-align: center;
            background: #fff;
            padding: 12px;
            border-radius: 10px;
            width: fit-content;
            margin: 0 auto 14px auto;
            box-shadow: 0 4px 12px rgba(0,0,0,0.3);
        }
        .qr-box img { display: block; max-width: 100%%; height: auto; }
        .url-field {
            display: flex;
            gap: 8px;
            background: #090d16;
            border: 1px solid var(--surface-border);
            border-radius: 8px;
            padding: 8px 10px;
            font-size: 0.76rem;
            font-family: ui-monospace, SFMono-Regular, monospace;
            align-items: center;
        }
        .url-field span {
            flex: 1;
            min-width: 0;
            color: #cbd5e1;
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
        }
        .btn-copy {
            background: var(--accent);
            color: #0b0f19;
            border: none;
            padding: 6px 12px;
            font-size: 0.75rem;
            font-weight: 600;
            border-radius: 6px;
            cursor: pointer;
            white-space: nowrap;
        }
        .btn-copy:hover { opacity: 0.9; }
        .table-wrap {
            overflow-x: auto;
            border: 1px solid var(--surface-border);
            border-radius: 8px;
        }
        table {
            width: 100%%;
            border-collapse: collapse;
            font-size: 0.78rem;
            text-align: left;
        }
        th, td {
            padding: 9px 12px;
            border-bottom: 1px solid var(--surface-border);
        }
        th { background: rgba(0,0,0,0.25); color: var(--text-dim); font-weight: 600; }
        tr:last-child td { border-bottom: none; }
        .btn-disconnect {
            background: rgba(239, 68, 68, 0.15);
            color: var(--danger);
            border: 1px solid rgba(239, 68, 68, 0.3);
            padding: 3px 8px;
            border-radius: 4px;
            font-size: 0.7rem;
            font-weight: 600;
            cursor: pointer;
        }
        .btn-disconnect:hover { background: var(--danger); color: #fff; }
        .btn-regen {
            background: transparent;
            color: var(--accent);
            border: 1px solid rgba(56, 189, 248, 0.4);
            padding: 5px 10px;
            border-radius: 6px;
            font-size: 0.75rem;
            font-weight: 600;
            cursor: pointer;
        }
        .btn-regen:hover { background: var(--accent-dim); }

        /* ChatGPT Layout for Admin */
        .chat-panel {
            background: var(--surface);
            border: 1px solid var(--surface-border);
            border-radius: 14px;
            display: flex;
            flex-direction: column;
            overflow: hidden;
            height: calc(100vh - 100px);
        }
        .chat-header {
            padding: 12px 18px;
            border-bottom: 1px solid var(--surface-border);
            display: flex;
            justify-content: space-between;
            align-items: center;
            background: rgba(0,0,0,0.15);
        }
        .agent-info {
            display: flex;
            align-items: center;
            gap: 10px;
        }
        .agent-info .avatar {
            width: 32px;
            height: 32px;
            border-radius: 50%%;
            background: linear-gradient(135deg, #0284c7, #0f172a);
            display: flex;
            align-items: center;
            justify-content: center;
            font-size: 14px;
        }
        .chat-body {
            flex: 1;
            overflow-y: auto;
            padding: 18px;
            display: flex;
            flex-direction: column;
            gap: 16px;
        }
        @keyframes admin-dot-pulse {
            0%%, 100%% { transform: scale(1); opacity: 1; }
            50%% { transform: scale(1.35); opacity: 0.55; }
        }
        @keyframes admin-pulse-warning {
            0%% { border-color: rgba(245, 158, 11, 0.45); box-shadow: 0 0 0 0 rgba(245, 158, 11, 0.2); }
            50%% { border-color: rgba(245, 158, 11, 1); box-shadow: 0 0 12px 2px rgba(245, 158, 11, 0.32); }
            100%% { border-color: rgba(245, 158, 11, 0.45); box-shadow: 0 0 0 0 rgba(245, 158, 11, 0.2); }
        }
        .terminal-viewport {
            font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
            font-size: 11.5px;
            line-height: 1.5;
            white-space: pre-wrap;
            overflow-wrap: anywhere;
            background: #070a12;
            padding: 12px;
            border-radius: 8px;
            border: 1px solid rgba(255,255,255,0.06);
            margin-top: 8px;
            max-height: 340px;
            overflow-y: auto;
            color: #cbd5e1;
        }
        .btn-jump-bottom-admin {
            display: none;
            position: absolute;
            bottom: 10px;
            right: 14px;
            background: rgba(14, 165, 233, 0.92);
            color: #0b0f19;
            border: none;
            border-radius: 99px;
            padding: 5px 12px;
            font-size: 0.72rem;
            font-weight: 700;
            cursor: pointer;
            box-shadow: 0 4px 10px rgba(0,0,0,0.45);
            z-index: 20;
        }
        .approval-banner {
            background: rgba(239, 68, 68, 0.08);
            border: 1px solid var(--danger);
            border-radius: 10px;
            padding: 14px;
            margin-top: 10px;
            animation: pulse-border 2s infinite;
        }
        .approval-banner.question-mode {
            background: rgba(245, 158, 11, 0.11);
            border-color: var(--warning);
            animation: admin-pulse-warning 2s infinite;
        }
        .action-grid {
            display: flex;
            flex-wrap: wrap;
            gap: 10px;
            margin-top: 10px;
        }
        .btn-act {
            border: none;
            padding: 10px 18px;
            font-size: 0.85rem;
            font-weight: 600;
            border-radius: 8px;
            cursor: pointer;
            display: flex;
            align-items: center;
            gap: 6px;
        }
        .btn-act-app { background: var(--success); color: #fff; }
        .btn-act-rej { background: var(--danger); color: #fff; }
        .btn-act-reply { background: var(--warning); color: #0b0f19; font-weight: 700; }
        .btn-act-sec { background: var(--surface-hover); color: var(--text); border: 1px solid var(--surface-border); }
        .action-grid-column {
            display: flex;
            flex-direction: column;
            gap: 8px;
            margin-top: 10px;
        }
        .btn-act-option {
            background: var(--surface-hover);
            color: var(--text);
            border: 1px solid var(--surface-border);
            text-align: left;
            justify-content: flex-start;
            padding: 10px 14px;
            line-height: 1.35;
            border-radius: 8px;
            cursor: pointer;
            font-size: 0.85rem;
            font-weight: 500;
            display: flex;
            align-items: center;
            width: 100%%;
            box-sizing: border-box;
            transition: background 0.15s, border-color 0.15s;
        }
        .btn-act-option:hover {
            border-color: var(--accent);
            background: var(--surface-active);
        }
        .btn-act-option.btn-act-app {
            background: rgba(34, 197, 94, 0.15);
            border: 1px solid var(--success);
            color: #86efac;
        }
        .btn-act-option.btn-act-always {
            background: rgba(56, 189, 248, 0.15);
            border: 1px solid var(--accent);
            color: #7dd3fc;
        }
        .btn-act-option.btn-act-rej {
            background: rgba(239, 68, 68, 0.15);
            border: 1px solid var(--danger);
            color: #fca5a5;
        }
        .chat-footer {
            padding: 14px 18px 16px 18px;
            border-top: 1px solid var(--surface-border);
            background: rgba(0,0,0,0.22);
        }
        .quick-actions {
            display: flex;
            justify-content: center;
            align-items: center;
            flex-wrap: wrap;
            gap: 8px;
            margin-bottom: 12px;
        }
        .btn-quick {
            background: var(--surface);
            border: 1px solid var(--surface-border);
            color: var(--text);
            padding: 7px 14px;
            border-radius: 99px;
            font-size: 0.76rem;
            font-weight: 600;
            cursor: pointer;
            display: inline-flex;
            align-items: center;
            gap: 6px;
            transition: all 0.15s ease;
        }
        .btn-quick:hover {
            background: var(--surface-hover);
            border-color: var(--accent);
            transform: translateY(-1px);
        }
        .btn-quick-approve {
            background: rgba(16, 185, 129, 0.12);
            border-color: rgba(16, 185, 129, 0.35);
            color: #34d399;
        }
        .btn-quick-approve:hover {
            background: rgba(16, 185, 129, 0.22);
            border-color: var(--success);
        }
        .btn-quick-reject {
            background: rgba(239, 68, 68, 0.12);
            border-color: rgba(239, 68, 68, 0.35);
            color: #f87171;
        }
        .btn-quick-reject:hover {
            background: rgba(239, 68, 68, 0.22);
            border-color: var(--danger);
        }
        .chat-input-pill {
            display: flex;
            align-items: center;
            background: var(--bg);
            border: 1px solid var(--surface-border);
            border-radius: 26px;
            padding: 4px 6px 4px 16px;
            gap: 8px;
            max-width: 820px;
            margin: 0 auto;
            width: 100%%;
            transition: border-color 0.2s, box-shadow 0.2s;
        }
        .chat-input-pill:focus-within { border-color: var(--accent); }
        .chat-input-pill.awaiting-reply {
            border-color: var(--warning);
            box-shadow: 0 0 12px rgba(245, 158, 11, 0.28);
        }
        .txt-chat {
            flex: 1;
            background: transparent;
            border: none;
            color: #fff;
            font-size: 0.9rem;
            outline: none;
            padding: 6px 0;
        }
        .txt-chat::placeholder { color: var(--text-dim); }
        .btn-arrow-send {
            width: 32px;
            height: 32px;
            border-radius: 50%%;
            background: var(--accent);
            color: #0b0f19;
            border: none;
            display: flex;
            align-items: center;
            justify-content: center;
            font-size: 16px;
            font-weight: bold;
            cursor: pointer;
        }
        .view-pill {
            display: flex;
            background: var(--bg);
            border: 1px solid var(--surface-border);
            border-radius: 18px;
            padding: 2px;
        }
        .btn-view-toggle {
            background: transparent;
            border: none;
            color: var(--text-dim);
            padding: 4px 10px;
            font-size: 0.72rem;
            font-weight: 600;
            border-radius: 14px;
            cursor: pointer;
        }
        .btn-view-toggle.active {
            background: var(--accent);
            color: #0b0f19;
        }

        /* iOS Push Notification Card */
        .notify-channel {
            background: rgba(0,0,0,0.25);
            border: 1px solid var(--surface-border);
            border-radius: 8px;
            padding: 10px 12px;
            margin-top: 8px;
            font-size: 0.78rem;
        }
        .channel-title {
            display: flex;
            justify-content: space-between;
            align-items: center;
            font-weight: 600;
            color: var(--text);
            margin-bottom: 4px;
        }
        .top-nav {
            display: inline-flex;
            background: var(--surface);
            border: 1px solid var(--surface-border);
            border-radius: 10px;
            padding: 4px;
            gap: 4px;
        }
        .nav-tab {
            background: transparent;
            border: none;
            color: var(--text-dim);
            padding: 7px 14px;
            border-radius: 7px;
            font-size: 0.82rem;
            font-weight: 600;
            cursor: pointer;
            display: inline-flex;
            align-items: center;
            gap: 6px;
            transition: all 0.15s ease;
        }
        .nav-tab:hover { color: var(--text); background: rgba(255, 255, 255, 0.04); }
        .nav-tab.active {
            background: var(--accent-dim);
            color: var(--accent);
            box-shadow: inset 0 0 0 1px rgba(56, 189, 248, 0.3);
        }
        .section-pane {
            display: none;
            flex-direction: column;
            flex: 1;
            gap: 18px;
        }
        .section-pane.active { display: flex; }
        .access-grid {
            display: grid;
            grid-template-columns: minmax(260px, 320px) minmax(0, 1fr);
            gap: 16px;
            align-items: start;
        }
        .access-clients { display: grid; gap: 16px; min-width: 0; }
        .pairing-card { margin: 0; }
        .pairing-card h2 { margin: 0 0 8px; font-size: 1rem; }
        .pairing-card p { margin: 0; color: var(--text-dim); font-size: 0.875rem; line-height: 1.45; }
        .pairing-card .btn-regen { align-self: flex-start; margin-top: 12px; }
        .top-nav button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
        .clients-grid {
            display: grid;
            grid-template-columns: 1.5fr 1fr;
            gap: 18px;
        }
        .telegram-settings { gap: 10px; margin-bottom: 0; }
        .telegram-settings .card-header { margin-bottom: 0; }
        .telegram-settings :is(button, input, summary):focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
        .telegram-settings .btn-small {
            align-self: flex-start; padding: 8px 12px; border-radius: 8px; cursor: pointer;
            color: var(--text); background: var(--surface-hover); border: 1px solid var(--surface-border);
        }
        .telegram-settings .btn-small:hover:enabled { border-color: var(--accent); }
        .telegram-settings .btn-small:disabled { opacity: 0.6; cursor: default; }
        .telegram-status { margin: 0; color: var(--text-dim); font-size: 0.8125rem; overflow-wrap: anywhere; }
        .telegram-status:empty { display: none; }
        .telegram-status[data-error="true"] { color: #fca5a5; }
        .telegram-credentials summary { cursor: pointer; font-size: 0.8125rem; color: var(--accent); padding: 6px 0; }
        .telegram-credentials label { display: block; margin: 8px 0 4px; font-size: 0.8125rem; }
        .telegram-credentials input {
            width: 100%%; padding: 8px; border: 1px solid var(--surface-border);
            border-radius: 8px; background: var(--bg); color: var(--text); font: inherit;
        }
        .telegram-credentials button { margin-top: 10px; }
        .settings-grid {
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(min(340px, 100%%), 1fr));
            gap: 18px;
        }
        @media (max-width: 960px) {
            header { display: flex; flex-wrap: wrap; justify-content: center; gap: 12px; }
            #connStatus { justify-self: auto; }
            .clients-grid { grid-template-columns: 1fr; }
        }
        @media (max-width: 760px) {
            .access-grid { grid-template-columns: minmax(0, 1fr); }
            .nav-tab { padding-inline: 8px; }
        }
    ` + workspaceCSS + `
    </style>
</head>
<body>
    <header>
        <div class="header-title">
            <h1>🛡️ Guaita Control Center</h1>
            <span class="badge badge-admin">LOCALHOST ADMIN</span>
            <span class="badge">LAN: %s:%s</span>
        </div>
        <nav class="top-nav" aria-label="Primary sections">
            <button id="navSentinel" class="nav-tab active" data-section="sentinel" aria-controls="sectionSentinel" aria-pressed="true">Monitor</button>
            <button id="navClients" class="nav-tab" data-section="clients" aria-controls="sectionClients" aria-pressed="false">Device access (<span id="clientCountTab">0</span>)</button>
            <button id="navSettings" class="nav-tab" data-section="settings" aria-controls="sectionSettings" aria-pressed="false">Settings</button>
        </nav>
        <div id="connStatus" style="font-size: 0.8rem; color: var(--success); font-weight: 600;">● Live Herdr Link</div>
    </header>

    <section id="sectionSentinel" class="section-pane active">
        <div class="chat-panel">
                <div class="chat-header">
                    <div class="agent-info">
                        <div>
                            <div id="adminPaneTitle" class="active-session-name">Agent output</div>
                            <div id="paneBadge" style="font-size: 0.72rem; color: var(--accent);">Connecting…</div>
                        </div>
                    </div>
                    <div class="session-toolbar">
                        <button type="button" id="adminSessionsToggle" class="sessions-toggle" aria-expanded="false" aria-controls="adminSessions">Sessions</button>
                        <div class="view-pill">
                            <button id="btnAdminChat" aria-pressed="true" class="btn-view-toggle active" data-admin-view="chat">Activity</button>
                            <button id="btnAdminTerm" aria-pressed="false" class="btn-view-toggle" data-admin-view="term">Terminal</button>
                        </div>
                    </div>
                </div>

                <div class="session-overlays">
                <nav id="adminSessions" class="session-sidebar" aria-label="Sessions">
                    <h2>Sessions</h2>
                    <div class="session-list">Loading sessions…</div>
                </nav>
                </div>

            <section id="adminActiveQuestion" class="active-question" aria-label="Active question" hidden>
                <div class="conversation-text" aria-live="polite"></div>
            </section>
            <div class="activity-view" id="adminActivity">
            <div id="adminChatBody" class="chat-body activity-scroll" tabindex="0" aria-label="Agent conversation">
                ` + conversationStatusHTML + `
                <div id="approvalBannerAdmin" class="approval-banner" style="display: none;">
                    <button type="button" class="btn-act btn-act-reply open-question" data-action="open" hidden>Open question</button>
                    <button type="button" id="reviewTerminalAdmin" class="review-terminal">Review in Terminal</button>
                    <div id="optionsActionsAdmin" class="action-grid-column" style="display: none;"></div>
                    <div id="confirmActionsAdmin" class="action-grid">
                        <button class="btn-act btn-act-app" data-action="approve">✓ APPROVE (Y)</button>
                        <button class="btn-act btn-act-rej" data-action="reject">✕ REJECT (N)</button>
                    </div>
                    <div id="questionActionsAdmin" class="action-grid" style="display: none;">
                        <button type="button" id="btnFocusReplyAdmin" class="btn-act btn-act-reply">Reply</button>
                        <button type="button" class="btn-act btn-act-sec" data-action="enter">Send Enter</button>
                        <button type="button" class="btn-act btn-act-sec" data-action="esc">Cancel (Esc)</button>
                    </div>
                </div>
            </div>
            <button type="button" id="btnJumpTermAdmin" class="btn-jump-bottom-admin">Latest messages</button>
            </div>

            <div id="adminRawWrap" class="activity-view" style="display: none;">
                <div id="adminRawBody" class="terminal-viewport raw-output" tabindex="0" aria-label="Terminal output"></div>
                <button type="button" id="btnJumpRawAdmin" class="btn-jump-bottom-admin">Latest output</button>
            </div>

            <div class="chat-footer">
                <div class="quick-actions">
                    <button class="btn-quick btn-quick-approve" data-action="approve">✓ Approve (Y)</button>
                    <button class="btn-quick btn-quick-reject" data-action="reject">✕ Reject (N)</button>
                    <button class="btn-quick" data-action="enter">↵ Enter</button>
                    <button class="btn-quick" data-action="esc">⎋ Esc</button>
                </div>
                <form id="adminInputPill" class="chat-input-pill">
                    <textarea id="adminInput" class="txt-chat session-draft" rows="1" aria-label="Message to agent" placeholder="Message to agent" enterkeyhint="enter" autocomplete="off" spellcheck="false"></textarea>
                    <button type="submit" class="btn-arrow-send session-send">Send</button>
                </form>
                <div class="composer-meta"><span id="adminFeedback" role="status"></span><span>Ctrl / ⌘ + Enter to send</span></div>
            </div>
        </div>
    </section>

    <section id="sectionClients" class="section-pane" aria-label="Device access">
        <div class="access-grid">
            <div class="card pairing-card">
                <h2>Mobile Pairing</h2>
                <p>Scan the QR code to pair a phone. The session lasts %d days.</p>
                <div class="qr-box">
                    <img id="qrImg" src="data:image/png;base64,%s" alt="Guaita mobile pairing QR code">
                </div>
                <div class="url-field">
                    <span id="pairingURL">%s</span>
                    <button type="button" class="btn-copy" data-fn="copyURL">Copy Link</button>
                </div>
                <button type="button" class="btn-regen" data-fn="regenerateToken">Regenerate Token</button>
            </div>
            <div class="access-clients">
                <div class="clients-grid">
                    <div class="card" style="margin-bottom: 0;">
                        <div class="card-header">
                            <span>👥 Connected Clients (<span id="clientCount">0</span>)</span>
                        </div>
                        <div class="table-wrap">
                            <table>
                                <thead>
                                    <tr>
                                        <th>Device / IP</th>
                                        <th>Connected</th>
                                        <th>Action</th>
                                    </tr>
                                </thead>
                                <tbody id="clientsTable">
                                    <tr><td colspan="3" style="text-align: center; color: var(--text-dim);">No active clients</td></tr>
                                </tbody>
                            </table>
                        </div>
                    </div>

                    <div class="card" style="margin-bottom: 0;">
                        <div class="card-header">
                            <span>🚫 Banned IPs (<span id="bannedCount">0</span>)</span>
                        </div>
                        <div id="bannedList" style="font-size: 0.78rem; color: var(--text-dim);">No banned IPs</div>
                    </div>
                </div>

                <div class="card" style="margin-bottom: 0;">
                    <div class="card-header">
                        <span>📜 Security Audit Log</span>
                    </div>
                    <div class="table-wrap" style="max-height: 420px; overflow-y: auto;">
                        <table>
                            <thead>
                                <tr>
                                    <th>Time</th>
                                    <th>IP</th>
                                    <th>Event</th>
                                </tr>
                            </thead>
                            <tbody id="auditTable">
                                <tr><td colspan="3" style="text-align: center; color: var(--text-dim);">No events yet</td></tr>
                            </tbody>
                        </table>
                    </div>
                </div>
            </div>
        </div>
    </section>

    <section id="sectionSettings" class="section-pane" aria-label="Notifications">
        <div class="settings-grid">
            <div class="card" style="margin-bottom: 0;">
                <div class="card-header">
                    <span>⭐️ ntfy.sh (Interactive Push)</span>
                    <span style="color: var(--success); font-size: 0.75rem;">Active</span>
                </div>
                <div style="display: flex; gap: 14px; align-items: center;">
                    <img src="data:image/png;base64,%s" style="width: 84px; height: 84px; background: #fff; padding: 6px; border-radius: 8px;" alt="ntfy QR">
                    <div style="flex: 1; font-size: 0.8rem; color: var(--text-dim); line-height: 1.5;">
                        <div>Topic: <strong style="color: var(--text);">%s</strong></div>
                        <div style="margin-top: 6px;"><a href="%s" target="_blank" style="color: var(--accent); text-decoration: none;">Open in ntfy app →</a></div>
                    </div>
                </div>
            </div>

            <div class="card telegram-settings">
                <div class="card-header">
                    <span>Telegram Bot</span>
                    <span id="tgStatusBadge">%s</span>
                </div>
                <label class="telegram-toggle">
                    <input id="tgEnabled" type="checkbox" role="switch" disabled>
                    <span>Telegram notifications</span>
                </label>
                <p id="tgDeliveryStatus" class="telegram-status"></p>
                <button id="tgTest" type="button" class="btn-small" data-fn="testTelegram" disabled>Send Test Notification</button>
                <details id="tgCredentials" class="telegram-credentials">
                    <summary>Bot credentials</summary>
                    <label for="tgTokenInput">Bot token</label>
                    <input id="tgTokenInput" type="password" placeholder="Token from @BotFather" autocomplete="off">
                    <label for="tgChatIdInput">Chat ID</label>
                    <input id="tgChatIdInput" type="text" autocomplete="off">
                    <button id="tgSave" type="button" class="btn-small" data-fn="saveTelegramConfig">Save &amp; Enable</button>
                </details>
                <p id="tgFeedback" class="telegram-status" role="status"></p>
            </div>

            <div class="card" style="margin-bottom: 0;">
                <div class="card-header">
                    <span>📱 Web Push PWA</span>
                    <span style="color: var(--text-dim); font-size: 0.75rem;">iOS 16.4+</span>
                </div>
                <div style="font-size: 0.78rem; color: var(--text-dim); line-height: 1.5;">
                    Add Guaita to Home Screen on iOS Safari after pairing to enable native APNs web notifications and standalone full-screen mode.
                </div>
            </div>

            <div class="card" style="margin-bottom: 0;">
                <div class="card-header">
                    <span>🔒 Session &amp; Security Policy</span>
                    <span style="color: var(--success); font-size: 0.75rem;">Hardened</span>
                </div>
                <div style="font-size: 0.78rem; color: var(--text-dim); line-height: 1.6;">
                    <div>• One-time pairing token exchanged for a 256-bit <code>HttpOnly</code> session cookie.</div>
                    <div>• Single active remote session enforced; older mobile sessions are auto-revoked.</div>
                    <div>• Admin controls restricted strictly to direct loopback connections.</div>
                </div>
            </div>
        </div>
    </section>

<script nonce="%s">
    ` + workspaceScript + `
    // Strip any leftover admin_token query param from browser history; auth relies on HttpOnly cookie.
    if (window.location.search.includes('admin_token=')) {
        try { window.history.replaceState({}, document.title, window.location.pathname); } catch(e){}
    }
    let ws;
    let reconnectInterval = 1000;
    const connStatus = document.getElementById('connStatus');
    const paneBadge = document.getElementById('paneBadge');
    const rawBodyAdmin = document.getElementById('adminRawBody');
    const approvalBanner = document.getElementById('approvalBannerAdmin');
    const optionsActionsAdmin = document.getElementById('optionsActionsAdmin');
    const confirmActionsAdmin = document.getElementById('confirmActionsAdmin');
    const questionActionsAdmin = document.getElementById('questionActionsAdmin');
    const btnFocusReplyAdmin = document.getElementById('btnFocusReplyAdmin');
    const adminInputPill = document.getElementById('adminInputPill');
    const adminInputEl = document.getElementById('adminInput');
    const btnJumpTermAdmin = document.getElementById('btnJumpTermAdmin');
    const clientsTable = document.getElementById('clientsTable');
    const clientCount = document.getElementById('clientCount');
    const clientCountTab = document.getElementById('clientCountTab');
    const chatBody = document.getElementById('adminChatBody');

    function createAdminScrollTracker(el, jumpBtn) {
        let pinned = true;
        let isTouching = false;
        let pendingMutate = null;

        const checkPinned = () => {
            if (!el) return true;
            const dist = el.scrollHeight - el.scrollTop - el.clientHeight;
            return dist <= 15;
        };

        const updateJumpBtn = () => {
            if (jumpBtn) {
                jumpBtn.style.display = pinned ? 'none' : 'block';
            }
        };

        if (el) {
            el.addEventListener('touchstart', () => {
                isTouching = true;
            }, { passive: true });

            const endTouch = () => {
                isTouching = false;
                if (pendingMutate) {
                    const fn = pendingMutate;
                    pendingMutate = null;
                    tracker.update(fn);
                }
            };

            el.addEventListener('touchend', endTouch, { passive: true });
            el.addEventListener('touchcancel', endTouch, { passive: true });

            el.addEventListener('wheel', () => {
                pinned = checkPinned();
                updateJumpBtn();
            }, { passive: true });

            el.addEventListener('scroll', () => {
                pinned = checkPinned();
                updateJumpBtn();
            }, { passive: true });
        }

        if (jumpBtn && el) {
            jumpBtn.addEventListener('click', () => {
                pinned = true;
                el.scrollTop = el.scrollHeight;
                updateJumpBtn();
            });
        }

        const tracker = {
            isPinned: () => pinned,
            update: (mutateFn) => {
                if (!el) { mutateFn(); return; }
                if (isTouching) {
                    pendingMutate = mutateFn;
                    return;
                }
                const wasPinned = pinned;
                const prevTop = el.scrollTop;
                const message = mutateFn();
                if (wasPinned) {
                    scrollToLatestMessage(el, message);
                } else {
                    el.scrollTop = prevTop;
                }
                pinned = checkPinned();
                updateJumpBtn();
            },
            scrollToBottom: () => {
                if (!el) return;
                pinned = true;
                el.scrollTop = el.scrollHeight;
                updateJumpBtn();
            }
        };
        return tracker;
    }

    const adminChatTracker = createAdminScrollTracker(chatBody, btnJumpTermAdmin);
    const adminRawTracker = createAdminScrollTracker(rawBodyAdmin, document.getElementById('btnJumpRawAdmin'));

    const activity = createConversation(chatBody, approvalBanner, document.getElementById('adminActiveQuestion'));
    const terminal = createTerminalHistory(rawBodyAdmin, adminRawTracker);
    const workspace = createSessionWorkspace({
        sidebar: 'adminSessions', toggle: 'adminSessionsToggle', title: 'adminPaneTitle',
        feedback: 'adminFeedback', form: adminInputPill, input: adminInputEl,
        activity: chatBody,
        onSessionChange: () => adminChatTracker.scrollToBottom(),
        onSend: (text, paneID, questionID) => adminChatTracker.update(() => activity.sent(text, paneID, questionID))
    });

    function switchAdminSection(section) {
        document.getElementById('sectionSentinel').classList.toggle('active', section === 'sentinel');
        document.getElementById('sectionClients').classList.toggle('active', section === 'clients');
        document.getElementById('sectionSettings').classList.toggle('active', section === 'settings');
        for (const button of document.querySelectorAll('.top-nav [data-section]')) {
            const active = button.dataset.section === section;
            button.classList.toggle('active', active);
            button.setAttribute('aria-pressed', String(active));
        }
    }

    function switchAdminView(mode) {
        document.querySelector('.chat-panel').classList.toggle('terminal-mode', mode === 'term');
        document.getElementById('btnAdminChat').setAttribute('aria-pressed', String(mode === 'chat'));
        document.getElementById('btnAdminTerm').setAttribute('aria-pressed', String(mode === 'term'));
        document.getElementById('adminActivity').style.display = mode === 'chat' ? 'flex' : 'none';
        document.getElementById('adminRawWrap').style.display = mode === 'term' ? 'flex' : 'none';
        document.getElementById('btnAdminChat').classList.toggle('active', mode === 'chat');
        document.getElementById('btnAdminTerm').classList.toggle('active', mode === 'term');
        terminal.show(mode === 'term');
        if (mode === 'chat') activity.show();
    }
    document.getElementById('reviewTerminalAdmin').addEventListener('click', () => {
        switchAdminView('term');
        rawBodyAdmin.focus();
    });

    function escapeHTML(str) {
        if (!str) return '';
        return String(str).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    }

    function updateAdminStateUI(data) {
        const isWaiting = Boolean(data.waiting);
        const isPendingQuestion = isWaiting && data.prompt_type === 'pending_question';
        const isGuardedChoice = data.prompt_type === 'codex_choice' || data.prompt_type === 'agy_choice';
        const isQuestion = isWaiting && data.prompt_type === 'question';
        const openQuestion = approvalBanner.querySelector('.open-question');
        openQuestion.hidden = !isPendingQuestion || !data.question_id;
        openQuestion.dataset.questionId = data.question_id || '';
        const hasOptions = isWaiting && Array.isArray(data.prompt_options) && data.prompt_options.length > 0;
        const isWorking = !isWaiting && data.agent_state === 'working';
        const isOffline = data.herdr_online === false;


        if (isOffline) {
            paneBadge.style.color = 'var(--text-dim)';
            paneBadge.innerText = '⚪ Offline • No active pane';
        } else if (isPendingQuestion) {
            paneBadge.style.color = 'var(--warning)';
            paneBadge.innerText = 'Question pending • Pane ' + (data.pane_id || 'active');
        } else if (isQuestion) {
            paneBadge.style.color = 'var(--warning)';
            paneBadge.innerText = '❓ QUESTION / INPUT REQUIRED • Pane ' + (data.pane_id || 'active');
        } else if (hasOptions) {
            paneBadge.style.color = 'var(--accent)';
            paneBadge.innerText = '⚡ CHOICE REQUIRED • Pane ' + (data.pane_id || 'active');
        } else if (isWaiting) {
            paneBadge.style.color = 'var(--danger)';
            paneBadge.innerText = '🛑 APPROVAL REQUIRED (YES/NO) • Pane ' + (data.pane_id || 'active');
        } else if (isWorking) {
            paneBadge.style.color = 'var(--accent)';
            paneBadge.innerText = '⚡ WORKING • Pane ' + (data.pane_id || 'active');
        } else {
            paneBadge.style.color = 'var(--success)';
            paneBadge.innerText = '💤 IDLE / READY • Pane ' + (data.pane_id || 'active');
        }

        if (isWaiting) {
            approvalBanner.style.display = 'block';
            if (hasOptions) {
                approvalBanner.classList.remove('question-mode');
                confirmActionsAdmin.style.display = 'none';
                if (btnFocusReplyAdmin) btnFocusReplyAdmin.style.display = 'none';
                questionActionsAdmin.style.display = isGuardedChoice ? 'none' : 'flex';
                optionsActionsAdmin.style.display = 'flex';
                updatePromptOptions(optionsActionsAdmin, data, opt => {
                    const btn = document.createElement('button');
                    btn.type = 'button';
                    let styleClass = '';
                    let icon = '•';
                    if (opt.style === 'approve') {
                        styleClass = 'btn-act-app';
                        icon = '✓';
                    } else if (opt.style === 'always') {
                        styleClass = 'btn-act-always';
                        icon = '⚡';
                    } else if (opt.style === 'reject') {
                        styleClass = 'btn-act-rej';
                        icon = '✕';
                    }
                    btn.className = 'btn-act btn-act-option ' + styleClass;
                    btn.dataset.action = opt.key;
                    if (isGuardedChoice) btn.dataset.questionId = data.question_id || '';
                    btn.disabled = isGuardedChoice && !data.question_id;
                    btn.innerHTML = '<span class="opt-key-badge">' + escapeHTML(opt.key) + '</span><span class="opt-label">' + icon + ' ' + escapeHTML(opt.label) + '</span>';
                    return btn;
                });
                if (adminInputPill) adminInputPill.classList.remove('awaiting-reply');
                if (adminInputEl) adminInputEl.placeholder = isGuardedChoice ? 'Choose an option in Activity' : 'Enter a custom option';
            } else if (isPendingQuestion || isQuestion) {
                approvalBanner.classList.add('question-mode');
                optionsActionsAdmin.style.display = 'none';
                optionsActionsAdmin.innerHTML = '';
                confirmActionsAdmin.style.display = 'none';
                if (btnFocusReplyAdmin) btnFocusReplyAdmin.style.display = '';
                questionActionsAdmin.style.display = isPendingQuestion ? 'none' : 'flex';
                if (adminInputPill) adminInputPill.classList.toggle('awaiting-reply', !isPendingQuestion);
                if (adminInputEl) adminInputEl.placeholder = isPendingQuestion ? 'Open the question in Activity' : 'Write your reply';
            } else {
                approvalBanner.classList.remove('question-mode');
                optionsActionsAdmin.style.display = 'none';
                optionsActionsAdmin.innerHTML = '';
                confirmActionsAdmin.style.display = 'flex';
                if (btnFocusReplyAdmin) btnFocusReplyAdmin.style.display = '';
                questionActionsAdmin.style.display = 'none';
                if (adminInputPill) adminInputPill.classList.remove('awaiting-reply');
                if (adminInputEl) adminInputEl.placeholder = 'Message to agent';
            }

        } else {
            approvalBanner.style.display = 'none';
            optionsActionsAdmin.style.display = 'none';
            optionsActionsAdmin.innerHTML = '';
            if (btnFocusReplyAdmin) btnFocusReplyAdmin.style.display = '';
            if (adminInputPill) adminInputPill.classList.remove('awaiting-reply');
            if (adminInputEl) adminInputEl.placeholder = 'Message to agent';
        }
    }

    let adminReconnectTimer = null;
    function scheduleAdminReconnect() {
        if (adminReconnectTimer) return;
        connStatus.style.color = 'var(--danger)';
        connStatus.innerText = '● Reconnecting...';
        adminReconnectTimer = setTimeout(() => {
            adminReconnectTimer = null;
            connect();
        }, reconnectInterval);
        reconnectInterval = Math.min(reconnectInterval * 1.5, 10000);
    }

    function connect() {
        if (ws && (ws.readyState === WebSocket.CONNECTING || ws.readyState === WebSocket.OPEN)) {
            return;
        }
        const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
        ws = new WebSocket(` + "`" + `${protocol}//${location.host}/ws` + "`" + `);

        ws.onopen = () => {
            connStatus.style.color = 'var(--success)';
            connStatus.innerText = '● Live Herdr Link';
            reconnectInterval = 1000;
            if (adminReconnectTimer) {
                clearTimeout(adminReconnectTimer);
                adminReconnectTimer = null;
            }
        };

        ws.onmessage = (event) => {
            try {
                const data = JSON.parse(event.data);
                workspace.update(data);
                terminal.receive(data.pane_id, data.output);
                updateAdminStateUI(data);
                activity.updateQuestion(data);
                adminChatTracker.update(() => activity.receive(data));

                if (data.clients) {
                    renderClients(data.clients);
                }
                if (data.banned_ips !== undefined) {
                    renderBanned(data.banned_ips);
                }
                if (data.audit_log !== undefined) {
                    renderAudit(data.audit_log);
                }
                if (data.pairing_url && data.qr_base64) {
                    const urlEl = document.getElementById('pairingURL');
                    const qrEl = document.getElementById('qrImg');
                    if (urlEl && urlEl.innerText !== data.pairing_url) {
                        urlEl.innerText = data.pairing_url;
                        qrEl.src = 'data:image/png;base64,' + data.qr_base64;
                    }
                }
            } catch (err) {
                console.error("WS error", err);
            }
        };

        ws.onclose = () => {
            workspace.disconnect();
            activity.disconnect();
            scheduleAdminReconnect();
        };

        ws.onerror = (err) => {
            console.warn("WebSocket error:", err);
        };
    }

    function escapeAdminHTML(str) {
        if (!str) return '';
        return String(str).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;');
    }

    function renderClients(clients) {
        clientCount.innerText = clients.length;
        if (clientCountTab) clientCountTab.innerText = clients.length;
        if (!clients || clients.length === 0) {
            clientsTable.innerHTML = '<tr><td colspan="3" style="text-align: center; color: var(--text-dim);">No active clients</td></tr>';
            return;
        }
        clientsTable.innerHTML = '';
        clients.forEach(c => {
            const tr = document.createElement('tr');
            const tdInfo = document.createElement('td');
            const addrDiv = document.createElement('div');
            const strong = document.createElement('strong');
            strong.textContent = c.is_localhost ? 'Localhost (Admin)' : c.remote_addr;
            addrDiv.appendChild(strong);

            const uaDiv = document.createElement('div');
            uaDiv.style.cssText = 'font-size: 0.7rem; color: var(--text-dim); max-width: 170px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;';
            uaDiv.textContent = c.user_agent || '';
            tdInfo.appendChild(addrDiv);
            tdInfo.appendChild(uaDiv);

            const tdTime = document.createElement('td');
            tdTime.style.cssText = 'color: var(--text-dim); font-size: 0.72rem;';
            tdTime.textContent = formatTime(c.connected_at);

            const tdAction = document.createElement('td');
            if (c.is_localhost) {
                const selfSpan = document.createElement('span');
                selfSpan.style.cssText = 'color: var(--success); font-size: 0.75rem;';
                selfSpan.textContent = 'Self';
                tdAction.appendChild(selfSpan);
            } else {
                const wrap = document.createElement('div');
                wrap.style.cssText = 'display: flex; gap: 4px;';
                const btnKick = document.createElement('button');
                btnKick.className = 'btn-disconnect';
                btnKick.textContent = 'Kick';
                btnKick.addEventListener('click', () => disconnectClient(c.id));

                const btnBan = document.createElement('button');
                btnBan.className = 'btn-disconnect';
                btnBan.style.background = '#7f1d1d';
                btnBan.textContent = 'Ban';
                btnBan.addEventListener('click', () => banClient(c.id));

                wrap.appendChild(btnKick);
                wrap.appendChild(btnBan);
                tdAction.appendChild(wrap);
            }

            tr.appendChild(tdInfo);
            tr.appendChild(tdTime);
            tr.appendChild(tdAction);
            clientsTable.appendChild(tr);
        });
    }

    function formatTime(isoString) {
        if (!isoString) return '';
        const d = new Date(isoString);
        return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
    }

    function disconnectClient(id) {
        fetch('/api/clients/disconnect', {
            method: 'POST',
            headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
            body: new URLSearchParams({id: id})
        });
    }

    function banClient(id) {
        if (!confirm('Ban this client IP and disconnect immediately?')) return;
        fetch('/api/clients/ban', {
            method: 'POST',
            headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
            body: new URLSearchParams({id: id})
        });
    }

    function unbanIP(ip) {
        fetch('/api/clients/unban', {
            method: 'POST',
            headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
            body: new URLSearchParams({ip: ip})
        });
    }

    function renderBanned(ips) {
        const list = document.getElementById('bannedList');
        const count = document.getElementById('bannedCount');
        if (!list || !count) return;
        count.innerText = ips.length;
        if (!ips || ips.length === 0) {
            list.textContent = 'No banned IPs';
            return;
        }
        list.innerHTML = '';
        ips.forEach(ip => {
            const row = document.createElement('div');
            row.style.cssText = 'display: flex; justify-content: space-between; align-items: center; padding: 4px 0; border-bottom: 1px solid var(--border);';
            const span = document.createElement('span');
            span.textContent = ip;
            const btn = document.createElement('button');
            btn.className = 'btn-small';
            btn.textContent = 'Unban';
            btn.addEventListener('click', () => unbanIP(ip));
            row.appendChild(span);
            row.appendChild(btn);
            list.appendChild(row);
        });
    }

    function renderAudit(entries) {
        const table = document.getElementById('auditTable');
        if (!table) return;
        if (!entries || entries.length === 0) {
            table.innerHTML = '<tr><td colspan="3" style="text-align: center; color: var(--text-dim);">No events yet</td></tr>';
            return;
        }
        table.innerHTML = '';
        entries.slice(0, 50).forEach(e => {
            const tr = document.createElement('tr');
            const tdTime = document.createElement('td');
            tdTime.style.cssText = 'color: var(--text-dim); font-size: 0.68rem; white-space: nowrap;';
            tdTime.textContent = formatTime(e.timestamp);

            const tdIP = document.createElement('td');
            tdIP.style.cssText = 'font-size: 0.7rem;';
            tdIP.textContent = e.ip || '-';

            const tdEvt = document.createElement('td');
            tdEvt.style.cssText = 'font-size: 0.7rem;';
            const evtStrong = document.createElement('strong');
            evtStrong.textContent = e.event + ' ';
            const detSpan = document.createElement('span');
            detSpan.style.color = 'var(--text-dim)';
            detSpan.textContent = e.detail || '';
            tdEvt.appendChild(evtStrong);
            tdEvt.appendChild(detSpan);

            tr.appendChild(tdTime);
            tr.appendChild(tdIP);
            tr.appendChild(tdEvt);
            table.appendChild(tr);
        });
    }

    function regenerateToken() {
        if (!confirm("Regenerate session token? All active remote clients will be disconnected.")) return;
        fetch('/api/token/regenerate', { method: 'POST' })
            .then(res => res.json())
            .then(data => {
                document.getElementById('pairingURL').innerText = data.url;
                document.getElementById('qrImg').src = 'data:image/png;base64,' + data.qr_base64;
            });
    }

    const tgEnabled = document.getElementById('tgEnabled');
    const tgTest = document.getElementById('tgTest');
    const tgSave = document.getElementById('tgSave');
    let telegramSettings;
    let telegramBusy = false;

    function setTelegramFeedback(message, error = false) {
        const feedback = document.getElementById('tgFeedback');
        feedback.textContent = message;
        feedback.dataset.error = error;
    }

    function renderTelegramSettings() {
        const data = telegramSettings;
        if (!telegramBusy) tgEnabled.checked = Boolean(data?.active);
        tgEnabled.disabled = telegramBusy || !data?.configured;
        tgTest.disabled = telegramBusy || !data?.active;
        tgSave.disabled = telegramBusy;
        if (!data) return;

        document.getElementById('tgStatusBadge').textContent = data.active ? 'On' : data.configured ? 'Off' : 'Not configured';
        const status = document.getElementById('tgDeliveryStatus');
        status.dataset.error = Boolean(data.last_error);
        status.textContent = data.last_error ? data.last_error : data.accepted_at
            ? 'Last accepted by Telegram: ' + new Date(data.accepted_at).toLocaleString()
            : data.active ? 'No delivery recorded since Telegram started.' : '';
    }

    async function loadTelegramSettings() {
        const response = await fetch('/api/telegram/config');
        if (!response.ok) throw new Error('Could not load Telegram settings.');
        telegramSettings = await response.json();
        renderTelegramSettings();
    }

    async function changeTelegramSettings(payload, testing = false) {
        if (telegramBusy) return;
        telegramBusy = true;
        renderTelegramSettings();
        setTelegramFeedback(testing ? 'Sending test notification…' : 'Saving…');
        try {
            const response = await fetch(testing ? '/api/telegram/test' : '/api/telegram/config', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(payload)
            });
            if (!response.ok) throw new Error((await response.text()).trim());
            if (!testing) telegramSettings = await response.json();
            await loadTelegramSettings();
            setTelegramFeedback(testing ? 'Telegram accepted the test. Check your Telegram chat.' : 'Settings saved.');
            return true;
        } catch (error) {
            setTelegramFeedback(error.message || 'Telegram request failed.', true);
            return false;
        } finally {
            telegramBusy = false;
            renderTelegramSettings();
        }
    }

    tgEnabled.addEventListener('change', () => changeTelegramSettings({ enabled: tgEnabled.checked }));

    async function saveTelegramConfig() {
        const token = document.getElementById('tgTokenInput');
        const chat = document.getElementById('tgChatIdInput');
        if (!token.value.trim() || !chat.value.trim()) {
            setTelegramFeedback('Enter both the bot token and chat ID.', true);
            return;
        }
        if (await changeTelegramSettings({ bot_token: token.value.trim(), chat_id: chat.value.trim() })) {
            token.value = '';
            chat.value = '';
            document.getElementById('tgCredentials').open = false;
        }
    }

    function testTelegram() {
        changeTelegramSettings({}, true);
    }

    function copyURL() {
        const urlText = document.getElementById('pairingURL').innerText;
        navigator.clipboard.writeText(urlText).then(() => {
            const btn = document.querySelector('.btn-copy');
            btn.innerText = 'Copied!';
            setTimeout(() => { btn.innerText = 'Copy Link'; }, 2000);
        });
    }

    document.addEventListener('click', (e) => {
        if (e.target.closest('#btnFocusReplyAdmin')) {
            if (adminInputEl) {
                adminInputEl.focus();
                adminInputEl.scrollIntoView({ block: 'nearest' });
            }
            return;
        }
        const secBtn = e.target.closest('[data-section]');
        if (secBtn) {
            switchAdminSection(secBtn.dataset.section);
            if (secBtn.dataset.section === 'settings' && !telegramBusy) {
                loadTelegramSettings().catch(error => setTelegramFeedback(error.message, true));
            }
            return;
        }
        const viewBtn = e.target.closest('[data-admin-view]');
        if (viewBtn) {
            switchAdminView(viewBtn.dataset.adminView);
            return;
        }
        const actionBtn = e.target.closest('[data-action]');
        if (actionBtn) {
            workspace.send(actionBtn.dataset.action, false,
                actionBtn.querySelector('.opt-label')?.textContent.trim() || actionBtn.textContent.trim(),
                actionBtn.dataset.questionId);
            return;
        }
        const fnBtn = e.target.closest('[data-fn]');
        if (fnBtn) {
            const fnMap = { regenerateToken, copyURL, saveTelegramConfig, testTelegram };
            const fn = fnMap[fnBtn.dataset.fn];
            if (fn) fn();
        }
    });

    connect();
</script>
</body>
</html>`
