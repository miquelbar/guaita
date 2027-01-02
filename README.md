<p align="center">
  <img src="assets/logo.png" width="84" alt="Guaita Logo">
</p>

<h1 align="center">Guaita</h1>
<p align="center"><strong>Your coding agents in your pocket.</strong></p>

Keep working from your phone while your agents run on your Mac or Linux machine. Read a reply, answer a question, check the terminal or dictate the next step from a mobile browser.

**No SSH app or SSH keys on your phone.** Pair by QR code over a trusted network or VPN. Guaita uses HTTPS and WSS by default. Herdr Core may use SSH separately to reach another machine.

**[Download Guaita](https://github.com/miquelbar/guaita/releases/latest)** · [Watch the 30-second demo](https://miquelbar.github.io/guaita/#demo) · [Quick start](#quick-start) · [MIT license](LICENSE)

<p align="center">
  <a href="docs/assets/guaita-mobile.png">
    <img src="docs/assets/guaita-mobile.png" width="320" alt="Guaita on a phone showing the agent’s question, two theme choices and the preceding chat">
  </a>
</p>

The demo shows a fictional task in the mobile browser. Choose a theme, check the tests in Terminal and ask for another test in Chat.

## What works with my setup?

| What you use | What you can do |
| --- | --- |
| Herdr TUI or tmux | Monitor existing terminals, switch panes and send input. Available controls depend on the client. |
| Codex or OpenCode | Link a supported conversation for structured chat, model selection and live questions. |
| ACP v1 | [Link a configured session](docs/chat-adapters.md#acp-over-standard-input-and-output) with history replay, text and permissions when the agent supports loading. |
| Herdr Core | [Select machines](docs/chat-adapters.md#herdr-core-terminals) to monitor through the Core CLI. |

[Voice dictation](#voice-messages) · [File sharing](#send-attachments) · [Web Push, Telegram and ntfy](#mobile-push-notifications-ios--android)

## Quick Start

### Run a release

1. Download the archive on the computer running your agents. Pick `darwin_arm64` for Apple silicon, `darwin_amd64` for Intel Macs, or `linux_arm64` or `linux_amd64` for Linux.
2. Check the archive against the published `checksums.txt`. Extract it and open a terminal in the extracted folder.
3. Run `./guaita` on a trusted network. Open the printed admin link on the computer and scan the pairing QR with your phone. Keep these links private.
4. Open **Sessions** and select a terminal. To enable chat history, use **Manage shared conversations** on the host and link a supported conversation.

For an optional per-user installation, run `sh install.sh` in the extracted folder. It copies the included executable to `~/.local/bin/guaita`, leaves existing installations untouched and makes no shell profile changes. Run `"$HOME/.local/bin/guaita"` to start it.

Prebuilt archives for macOS (`darwin/arm64`, `darwin/amd64`) and Linux (`linux/amd64`, `linux/arm64`) with SHA-256 checksums are automatically published on every push to `master`:
* **[Download Latest Release](https://github.com/miquelbar/guaita/releases/latest)** · [All Releases](https://github.com/miquelbar/guaita/releases)

### Build & Install from Source
```bash
make install   # Installs `guaita` to ~/.local/bin
```

Check the installed version with `guaita --version` or in the dashboard header on desktop and mobile. Local builds after a release include the tag and commit, and builds without release tags display `dev`.

### Run (Encrypted HTTPS/WSS — Default)
```bash
./guaita -port 8085 -days 7
```
Guaita generates a temporary self-signed certificate by default. For browser features that require a trusted origin, provide a certificate your devices trust.

Or with your own trusted certificate (e.g., generated via `mkcert`):
```bash
./guaita -tls-cert ./cert.pem -tls-key ./key.pem
```

### Run (Plain HTTP — Behind a Reverse Proxy / Tunnel Only)
```bash
./guaita -tls=false -port 8085 -days 7
```

### Pairing and reconnecting
* **On your Mac (Admin Dashboard):** Open the admin link printed at startup. The dashboard is at `https://localhost:8085/admin` (or `http://localhost:8085/admin` with `-tls=false`).
* **On your iPhone (Mobile Gate):** Scan the QR code shown in the terminal or on the Admin web page. The one-time pairing token is immediately exchanged for a single-device `HttpOnly` session cookie and stripped from the URL.

When the mobile page returns to the foreground or the device comes back online, Guaita reconnects and requests a fresh snapshot. Replies from retired connections cannot replace the current view.

The paired device can reconnect after Guaita restarts using the same configuration file and address. The original session deadline still applies. Regenerating the pairing token revokes the existing pairing across restarts.

## Managed sessions

**Sessions → New session** automatically starts a managed, shared session in the selected Herdr workspace when profile storage is available. The session keeps the selected launch model and permissions. Chat and Terminal share one entry. No shell command is needed.

Launch a trusted CLI with `guaita run -- example-client` to keep local history independently of Herdr. Add `-share` before `--` to grant the paired device live input and history access for that run, including across web server restarts. Managed sessions store terminal text locally in SQLite. Avoid entering secrets. See [managed sessions](docs/managed-sessions.md) for native event hooks, migration, privacy and delivery limits.

## Additional clients and machines

Use `-core-machines local` to include existing Herdr Core terminals alongside the usual monitor. Use `-acp-config` with a private profile file to link existing ACP conversations with text history and permission requests. Both integrations are opt-in. Review the [configuration, sharing scope and compatibility limits](docs/chat-adapters.md#acp-over-standard-input-and-output) before enabling them.

## Linked chats and model selection

Open **Sessions** on the host dashboard, expand **Manage shared conversations**, select a conversation and choose **Link**. Review the sharing prompt first. Choose the conversation from **Sessions** on the paired device. A linked conversation and its terminal share a row only when the provider and complete session ID identify exactly one pane. Use **Chat** and **Terminal** to switch views. Chat-only sessions have no terminal controls. Choose **Unlink current chat** on the host to remove access. Link only conversations intended for the paired device. Manual links expire when Guaita restarts.

To share all eligible current and future local sessions with paired devices, opt in at startup with `-attach-live codex` or `-attach-live codex,opencode`. Read the [sharing scope and identity checks](docs/chat-adapters.md#automatic-attachment) first.

Guaita can use an existing local Codex daemon when no explicit Codex WebSocket endpoint is configured. Start a first turn in the client before linking. OpenCode uses the configured local server. Other clients can use the [private adapter contract](docs/chat-adapters.md), or register the generic question tool with `guaita request-mcp MCP SOCKET` on an enabled request socket. Terminal monitoring remains available independently.

For Herdr panes where the Codex integration supplies no conversation ID, the host can enable `"recover_codex_history": true` in the private configuration file and restart Guaita. This shares verified text history with paired devices, including earlier messages that have scrolled off the screen. The default is off. Guaita checks the existing local daemon for a unique loaded top-level conversation matching the full working directory and terminal title. It then verifies an exchange against the local journal. Missing or ambiguous evidence can leave Chat waiting for history. Terminal stays available. This process does not subscribe to a conversation, grant access to files or enable provider writes.

In **Chat**, tap the question mark to filter the loaded messages. Use **Earlier messages** for older turns. A question remains visible when its turn ends. Answer live requests inline. You can quote a closed question in a new draft. **Answered** requires a recorded answer matched to the original question. **Closed · No reply confirmed** means the source no longer accepts a reply and Guaita cannot verify an answer. Providers that only emit live requests retain up to 64 closed questions in memory for the current link.

When a provider records only part of an asynchronous form, Guaita shows the remaining fields with their original positions. A reply with unknown delivery stays visible in Requests for review. It does not prompt you to answer again. Each answer allows up to 8,000 UTF-16 code units. The combined JSON response must fit in 512 KiB.

For a linked conversation, use **Session settings → Chat model** or the selector above the composer. The choice applies to new turns in this tab while the link exists. An active turn keeps its model. Choose **Agent default** to clear the preference. In **Sessions**, choose a launch model from the local catalog, recent models or supported aliases when available. For a Codex terminal, open **Session settings → Change model** (or **Change terminal model** when linked), then choose the model and reasoning level. Wait for an idle, empty composer. Guaita uses the session-only shortcut when offered. Provider and account availability may differ.

## Session tools

Open **Session settings** in the toolbar. Tools prepare drafts for you to review. Only **Send** submits them.

- **Compare** loads a pair of screenshots from your device or the selected session's project files. Use **Draft screenshot request** to ask an agent to capture the same viewport before and after a change. When you open Compare, it selects unique project files named `before.png` and `after.png` automatically. Drag the divider or highlight changed pixels. A pixel difference alone cannot tell you whether the change is correct. Both images must have identical dimensions. PNG, JPEG and WebP are supported up to 5 megapixels and 16 MiB each.
- **Replay** opens a recording up to 250 MiB in your browser. Pause at a bug, choose **Extract frames**, and add the steps and expected behavior. Guaita prepares a request to reproduce the bug and write a regression test. Review the three frames for private details before sending. With an available attachment slot and an empty file selection, the draft includes a single image. For text-only drafts, use **Save frames** separately. The original recording and audio stay on your device.
- **Handoff** starts with the latest request and replies in the visible transcript window, or a blank note when unavailable. Remove private details and add the next step. Choose **Keep in tab**, switch to another session and open **Session settings → Resume**. Check the destination and choose **Add to draft**. Existing draft text is preserved. The handoff stays in this tab until inserted, discarded or the page is left. It transfers text only. Check the text for secrets before using it with another provider.

**Sessions** lists permission decisions first, followed by questions and terminal reviews. **Requests** prioritizes pending permissions reported by the provider. This ordering never grants permission or changes your selected session.

## Chat and sessions

Open **Sessions** to start an installed agent such as OpenCode, Vibe, Codex, Claude Code, or Hermes, or close an existing Herdr pane. New sessions use the selected workspace and working directory when available. In Chat, press **Enter** to add a line and **Send** or **Ctrl/Cmd + Enter** to submit the draft. Multiline sending works with Herdr agents and recognized tmux agents that enable bracketed paste.

When session storage is available, the tab can restore up to 12 recent text drafts for one hour after the last save. Recovery requires the same terminal session or linked conversation. Files and answers in question forms are excluded. Avoid entering secrets. Clear site data to remove stored drafts. Restoring a draft never submits it. If delivery is uncertain, check history before choosing **Retry**.

The web composer assigns a unique ID to each terminal text submission. With profile storage, Guaita remembers the last 4,096 delivery reservations across restarts, shared with linked conversations. Replaying a reserved ID cannot write again. An explicit retry creates a new attempt and can duplicate an earlier message. Older clients without an ID lack this protection.

A verified history link appears beside its terminal in the same row. Tap the chat icon to open the linked conversation. Linked drafts follow the same provider and conversation across link changes. After an uncertain provider send, check history before retrying. Guaita keeps a local fingerprint of the message scoped to the provider, conversation and revision to block a duplicate while allowing different text.

Choose **Permissions** under **Sessions** before starting an agent. The choice applies to that launch and resets to **Agent default** for the next one. Use **Session settings** in the toolbar for an open session. Finish any pending prompt first. Guaita uses the native controls and does not change global configuration or answer future prompts on your behalf. Account policies and installed versions can limit available modes.

| Agent | Control in the open session |
| --- | --- |
| Codex | Open the native permissions menu and select a reported mode, including **Approve for me** when available. |
| Antigravity, Claude Code, Vibe | Cycle one mode at a time with **Next permission mode** and check the agent status. |
| Kimi | Open the permission picker and navigate its options. |
| OpenCode | Find the auto-approve toggle in the command palette and confirm the change. |

Chat reads structured messages from a linked provider or a verified local transcript. Each row keeps its source identity, author and text. If a client supplies only screen output, open **Terminal** or link a conversation. Recognized questions and approvals appear in Chat with the controls Guaita can verify. **Terminal** provides raw output and manual key controls for prompts that need review. Native transcripts with attachment support can show embedded PNG, JPEG, or GIF images. OpenCode history requires `sqlite3` on the Guaita host.

The desktop and paired mobile session keep independent pane selections. Both use server-rendered message roles and a shared Herdr inventory for up to half a second. Actions always refresh the inventory. The conversation title indicates the available source. For a privately provisioned read-only history link, Guaita verifies the selected terminal against the approved thread before opening it. If the screen later changes, **Read-only history** follows that same thread independently. You can keep writing in Chat. For text messages, Chat uses a separate active send link for the exact provider and thread across both live and read-only views. Pending requests appear in Chat. Without a send link, Chat can send through a verified live terminal. If verification is missing, pressing Send waits up to 15 seconds in the current tab. Tap **Cancel** to stop waiting and keep the draft. Editing, switching sessions, a new question, a disconnect or a timeout also cancels the wait. If a text submission to a pane remains unconfirmed after 20 seconds, check the conversation before tapping **Retry**. Retrying can duplicate a message that already arrived. A failed provider send never falls back to terminal input. File sharing pauses until verification returns. Switch to **Terminal** to inspect the live session. A new terminal identity or a different native session cannot inherit the history. After a server restart, the association must be verified again. The first pane stays pinned until you choose another pane or **Automatic**. Submission feedback appears in the composer. Only observed rows enter the transcript. The terminal screen never supplies chat rows.

For a queued question, select **Open question** in Chat. The reply editor becomes available when the terminal displays a recognized input field. Chat drafts and question replies are separate. If the terminal already contains a partially typed answer, review it in **Terminal**. For a request owned by the native inbox, select **Answer in Requests**. This link shows only the request IDs observed for that session. If they close, return to the monitor to open a new request. A changed terminal or a closed request alone cannot confirm which answer reached the agent.

### Send attachments

Select the **Attach files** paperclip on mobile or desktop, or paste a screenshot into the message field. Add an optional message and press **Send**. Keep the page open until the transfer finishes. **Stop sharing** closes the stream. Up to five nonempty files (25 MiB combined) can be offered for five minutes, one batch at a time.

The agent receives one-time commands for a private Unix socket on the host. It needs local access and a suitable stream reader for the format. A remote or restricted agent may be unable to read the files. The browser sends bytes on demand in blocks of up to 64 KiB. Guaita does not save the contents to disk. The agent's own history can include the commands, extracted content or its response. Share only with a trusted agent.

### Project files in replies

When the selected agent reports its native conversation and working directory, Chat links local files mentioned in agent replies, including Markdown tables. Use a relative path such as `[Mobile PDF](exports/mobile.pdf)` or an absolute path inside the project. A terminal capture that only shows a link label cannot provide the file.

Open PDFs and images in the browser, download Office documents and ZIP archives, or tap **Share** in browsers that support file sharing. On a slow connection, tap **Tap to share** once the file is ready. Guaita checks the active conversation again on each request. Up to 32 references are available, starting with recent replies, with a 64 MiB limit per file. Hidden paths and symbolic links are excluded. Anyone with an active paired session can read these linked files.

### tmux

Run `guaita -backend=tmux` to select tmux when Herdr is also running. Guaita uses the tmux server visible to that process. For a named or custom socket, start Guaita inside a pane on that server. Multiline drafts are pasted as a single block when the active agent enables bracketed paste.

To show the native transcript and embedded images, register the active session through agent hooks. Add these entries to your existing hook configuration and start or resume the agent in tmux. Use the installed path to `guaita` if the hook environment uses a separate PATH.

For Codex, add these groups to `~/.codex/config.toml` and review the hooks in Codex if prompted.

```toml
[[hooks.SessionStart]]
[[hooks.SessionStart.hooks]]
type = "command"
command = "guaita activity-tmux codex"

[[hooks.SessionEnd]]
[[hooks.SessionEnd.hooks]]
type = "command"
command = "guaita activity-tmux codex"
```

For Claude Code, merge these groups into the `hooks` field in `~/.claude/settings.json`.

```json
{
  "hooks": {
    "SessionStart": [
      { "hooks": [{ "type": "command", "command": "guaita activity-tmux claude" }] }
    ],
    "SessionEnd": [
      { "hooks": [{ "type": "command", "command": "guaita activity-tmux claude" }] }
    ]
  }
}
```

For Vibe, use `guaita activity-tmux vibe` for the `session_start` and `session_end` events in its hooks file.

### Vibe on Herdr

Vibe can register its session using local hooks. Add the blocks below to `~/.vibe/hooks.toml` and restart the Vibe session inside Herdr. Replace `guaita` with its installed path if the hook environment has a separate PATH.

```toml
[[hooks]]
name = "guaita-activity-start"
type = "session_start"
command = "guaita activity-vibe"

[[hooks]]
name = "guaita-activity-prompt"
type = "pre_agent"
command = "guaita activity-vibe"

[[hooks]]
name = "guaita-activity-notification"
type = "notification"
command = "guaita activity-vibe"

[[hooks]]
name = "guaita-activity-end"
type = "session_end"
command = "guaita activity-vibe"
```

---

### Voice messages

Open Guaita over trusted HTTPS on your phone or use localhost on the host. Tap the microphone, grant access, speak and tap the green arrow. Local recording stops automatically after five minutes. Guaita remembers approval for local transcription in this browser when site storage is available. Clear site data to reset this preference. While Guaita transcribes, tap **×** to cancel and keep your draft and selected files. Review the transcript and tap **Send** to submit it to the selected agent. Switching sessions or hiding the page cancels recording.

For local transcription, install `whisper.cpp` with `whisper-cli` on the server's PATH. Set `GUAITA_VOICE_MODEL` to a multilingual GGML model file or put `ggml-base.bin` in the `guaita` subdirectory of the user cache directory. Reload the page after setup. On supported browsers Guaita streams audio to the host over WebSocket while you speak. The host buffers it in memory and starts transcription when you finish. If streaming is unavailable or interrupted, the browser uploads its backup recording when you stop. The transcript stays in the draft until you send it.

If local transcription is unavailable, the microphone can offer browser dictation with separate consent. The browser may send audio to its own speech service.

## Publication checks

Run `make install-hooks` in your clone to enable the privacy checks. The pre-commit hook scans staged content. The pre-push hook covers each outgoing commit, including its message and files added and removed across different commits. Run `make test-privacy` to verify the checks in disposable repositories.

Keep project names, paths, or snippets specific to your machine in `.git/info/guaita-private-patterns`, one literal per line. This local list stays outside Git history. Diagnostics show the rule and location without printing the matching content. Screenshots still need a visual check, since the hook inspects PNG metadata without OCR.

---

## Mobile Push Notifications (iOS & Android)

Guaita supports three notification channels to alert you on **iOS**, **Android**, and smartwatches when an agent pauses for input:

### 1. `ntfy.sh` (Recommended — Instant & Zero-Friction)
* **How it works:** Uses the free, open-source **ntfy** app ([Android on Google Play](https://play.google.com/store/apps/details?id=io.heckel.ntfy) / [F-Droid](https://fdroid.org/packages/io.heckel.ntfy/) / [iOS App Store](https://apps.apple.com/app/ntfy/id1625396347)). Requires **no accounts**, **no registration**, and **no API keys**.
* **Lock Screen Support:** Delivers high-priority native banners with sound and vibration even when your phone is locked or in your pocket.
* **Zero-Leak Notifications:** Alerts include a clean link (`http(s)://<LAN_IP>:<PORT>/`) without embedding session tokens in URLs, and redact raw terminal output on the public `ntfy.sh` relay.
* **How to enable:**
  ```bash
  guaita -ntfy my-private-topic
  ```
  Or let Guaita auto-generate a private topic for you. The QR code to subscribe in the ntfy app appears inside the Settings tab of the Localhost Admin dashboard.

---

### 2. Native Web Push PWA (Android & iOS 16.4+)
* **How it works:** Uses standard Web Push APIs (FCM/Mozilla Push on Android Chrome/Firefox, and APNs on iOS 16.4+ Safari). On Android, the Mobile Gate also triggers native haptic vibration (`navigator.vibrate`) when an approval prompt appears.
* **Setup:**
  1. Open the Guaita URL in Chrome/Firefox (Android) or Safari (iOS).
  2. Install as an app (**Install app** on Android, or **Share → Add to Home Screen** on iOS).
  3. Launch Guaita from the Home Screen icon and allow notifications when prompted.
* **Network Requirement:** Browsers require HTTPS for Service Worker push subscriptions (use `-tls`, Cloudflare Tunnel, Tailscale HTTPS, or a reverse proxy).
* **Built-in Support:** Guaita serves a Web App Manifest (`/manifest.json`), Service Worker (`/sw.js`), and subscription endpoint (`/api/webpush/subscribe`).

---

### 3. Telegram Bot Integration
* **How it works:** Sends interactive alerts to your personal Telegram account or private group.
* **Features:**
  * Delivers instant notifications to **Android**, **iPhone**, **Wear OS / Apple Watch**, and desktop.
  * Messages include the prompt context and interactive inline buttons: `[ ✓ APPROVE (Y) ]` and `[ ✕ REJECT (N) ]`.
  * Guaita listens for inline button callbacks; tapping a button on your phone or watch immediately unlocks the agent.
  * Telegram also reports new Codex turn completions detected by Herdr.
* **How to enable:**
  Configure it directly in the **Settings** tab of the Localhost Admin dashboard, or via environment variables:
  ```bash
  export TELEGRAM_BOT_TOKEN="123456789:ABCdefGHIjklMNOpqrSTUvwxYZ"
  export TELEGRAM_CHAT_ID="987654321"
  guaita
  ```

---

## Event-based Requests inbox

The **Requests** link opens the same inbox on desktop and paired mobile devices. Each request stays associated with its originating session. Concurrent responses can claim a pending request only once, and the inbox waits for the source to close it. Notifications link to the inbox.

For native Codex questions and single-use command decisions, start a loopback app server, connect Guaita to it, and start the terminal client against that same server.

```bash
codex app-server --listen ws://127.0.0.1:4500
guaita -codex-app-server ws://127.0.0.1:4500
codex --remote ws://127.0.0.1:4500
```

Run each command in its own terminal. If the app server requires a capability token, supply it to Guaita in `GUAITA_CODEX_TOKEN` and to the terminal client with its remote authentication options.

For native OpenCode questions and single-use permission decisions, run its local server from the target workspace and attach the terminal client.

```bash
opencode serve --hostname 127.0.0.1 --port 4096
guaita -opencode-server http://127.0.0.1:4096 -opencode-directory "$PWD"
opencode attach http://127.0.0.1:4096
```

Use the same workspace directory for both connections. If the server requires authentication, export `OPENCODE_SERVER_PASSWORD` in the Guaita process with the same password. Both native sources can be enabled in the same Guaita command. Guaita recovers live requests from the agent server after a disconnect. If the agent server itself stops, the agent determines whether an outstanding turn can resume.

For Agy, Vibe, and Claude Code, register the shared `ask_user` MCP tool. Run these setup commands using the same installed `guaita` binary as the dashboard.

```bash
bridge_dir="$(mktemp -d)"
request_socket="$bridge_dir/requests.sock"
guaita -request-mcp-socket "$request_socket" &
agy mcp add guaita-requests guaita request-mcp Agy "$request_socket"
vibe mcp add --transport stdio --command guaita --arg request-mcp --arg Vibe --arg "$request_socket" guaita-requests
claude mcp add --scope user guaita-requests -- guaita request-mcp Claude "$request_socket"
```

Use a stable owner-only directory and socket path when keeping this configuration across logins. Start a fresh agent session and ask it to use the Guaita `ask_user` tool for decisions or clarifications. The tool can send several questions together and supports choices and write-in responses. Built-in permission dialogs for these agents are handled by their existing client or terminal flow.

---

## Configuration & CLI Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-config` | `~/.config/guaita/config.json` | Path to persistent local JSON config (`0600` permissions) |
| `-port` | `8085` | HTTP/HTTPS & WebSocket server port |
| `-days` | `7` | Persistent session validity in days |
| `-bind` | Automatic | Listener IP address. Defaults to loopback for a plaintext tunnel origin and all interfaces otherwise. |
| `-tls` | `true` | Enable HTTPS/WSS with an auto-generated ECDSA P-256 certificate |
| `-tls-cert` | `""` | Path to a custom TLS certificate PEM file (implies `-tls`) |
| `-tls-key` | `""` | Path to a custom TLS private key PEM file (implies `-tls`) |
| `-public-url` | `""` | External public URL (e.g., Cloudflare Tunnel or reverse proxy URL) |
| `-admin-auth` | `true` | Require an admin token on localhost dashboard (`admin_auth: false` in `config.json` to disable) |
| `-admin-token` | *(auto-generated)* | Custom localhost admin token (used when `-admin-auth=true`) |
| `-ntfy` | *(auto-generated)* | Private topic name on ntfy.sh |
| `-ntfy-server` | `https://ntfy.sh` | ntfy server URL (public or self-hosted) |
| `-ntfy-include-output` | `false` | Include terminal output when sending notifications to a private relay. Public ntfy.sh alerts contain only metadata. |
| `-telegram-token` | `""` or `$TELEGRAM_BOT_TOKEN` | Telegram Bot API token |
| `-telegram-chat-id` | `""` or `$TELEGRAM_CHAT_ID` | Telegram target Chat ID |

---

## Remote Access via Cloudflare Tunnel

You can expose Guaita securely outside your LAN using `cloudflared` (no port forwarding required, valid HTTPS certificate for iOS PWA & Safari).

### Option A: Plain HTTP locally (recommended when Cloudflare terminates TLS)

Guaita binds the plaintext origin to loopback and uses the public HTTPS URL in both pairing QR codes.

```bash
# Terminal 1: Start Guaita with TLS disabled locally and your public tunnel URL
guaita -tls=false -public-url https://guaita.yourdomain.com

# Terminal 2: Forward Cloudflare Tunnel to local Guaita
cloudflared tunnel --url http://127.0.0.1:8085
```

### Option B: Keep local self-signed TLS enabled
```bash
# Terminal 1: Start Guaita with default TLS
guaita -public-url https://guaita.yourdomain.com

# Terminal 2: Skip self-signed cert verification on loopback
cloudflared tunnel --url https://127.0.0.1:8085 --no-tls-verify
```

**Security notes for Cloudflare Tunnel:**
* Requests arriving through `cloudflared` (`127.0.0.1` with `CF-Connecting-IP` / `Cf-Ray` / `X-Forwarded-For` headers) are **never** treated as Localhost Admin — they still require the one-time pairing QR token and single-session `HttpOnly` cookie.
* Guaita uses `CF-Connecting-IP` for real client IP telemetry, per-IP rate limiting, IP banning (`/api/clients/ban`), and the Security Audit Log.

---

## Architecture & Project Structure

```text
guaita/
├── Makefile             # build, test, lint, clean, run
├── go.mod               # Go module definition
├── go.sum               # Checksums
├── main.go              # CLI flags, IP detection, ANSI QR, and startup
├── main_test.go         # Core tests
├── notify/              # Multi-channel notification engine
│   ├── dispatcher.go    # Event deduplication and multi-channel broadcast
│   ├── dispatcher_test.go
│   ├── ntfy.go          # ntfy.sh client with interactive action headers
│   ├── telegram.go      # Telegram bot client and callback query listener
│   └── webpush.go       # PWA manifest, service worker, and subscription store
├── server/
│   ├── handlers.go      # HTTP router, auth middleware, WebSockets, actions
│   ├── handlers_test.go # HTTP, auth, and WebSocket unit tests
│   ├── security_test.go # Intrusion & security regression tests
│   ├── hub.go           # Active client telemetry and connection registry
│   └── templates.go     # Embedded Web SPA (Admin Dashboard + Mobile Gate)
└── herdr/
    ├── client.go        # Herdr CLI integration, pane detection, and key injection
    └── client_test.go   # Subprocess mock tests
```

---

## Security

1. **One-Time Pairing & Single Remote Session:** The QR pairing token can only be claimed once. Upon pairing, Guaita issues a unique 256-bit `HttpOnly`, `SameSite=Lax` (`Secure` under TLS or HTTPS proxy) session cookie and strips the token from browser history. A second device cannot reuse the QR token or open a concurrent remote session.
2. **Encrypted Transport (TLS/WSS):** Running with `-tls` auto-generates an ECDSA P-256 certificate valid for `localhost`, `127.0.0.1`, `::1`, and your LAN IP. Guaita keeps it in the private profile across restarts and renews it when it expires or the address changes. You can also supply trusted certificates via `-tls-cert` and `-tls-key`.
3. **Localhost Isolation & DNS Rebinding Protection:** Admin endpoints require direct loopback (`127.0.0.1`, `::1`) without reverse-proxy headers, strict `Host` allowlist validation, and an ephemeral `-admin-auth` token by default.
4. **CSWSH, CSRF, Input & CSP Hardening:** WebSocket upgrades enforce same-origin `CheckOrigin`. State-changing endpoints require `POST`, validate `Origin`/`Referer`/`Sec-Fetch-Site`, apply route-specific request size limits, and sanitize action inputs (`<= 4096` bytes, control chars stripped). HTML responses use per-request CSP `nonce`s (`script-src 'self' 'nonce-...'`).
5. **Brute-Force & Bot Protection:** Per-IP rate limiting blocks repeated `401` attempts (`429 Too Many Requests`), token comparisons use constant-time `subtle.ConstantTimeCompare`, and Telegram callbacks verify `ChatID` and restrict actions to `approve`/`reject`.
6. **Zero-Leak Notifications:** Public `ntfy.sh` alerts redact raw terminal output, and neither `ntfy.sh` payloads nor browser `localStorage` ever store or transmit raw session tokens.

---

## License

MIT License. See [LICENSE](LICENSE) for details.
