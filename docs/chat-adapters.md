# Conversation adapters

A provider owns its session identifiers, durable message log, author roles, model catalog and reply semantics. Guaita shares an explicitly linked session under a random, temporary handle. The same session ID from two providers denotes two different conversations. The monitor continues to work for clients hosted in Herdr or tmux even without a chat integration.

## Built-in adapters

| Source | History and identity | Input and acknowledgement |
| --- | --- | --- |
| Local Codex daemon | Loaded top-level threads with saved history, paginated turns, provider item IDs and event-triggered updates | Turn start or steer with the expected active turn, provider turn ID, native questions and supported command decisions |
| OpenCode server | Configured directory, session and message IDs, visible text parts, periodic refresh | Asynchronous prompt, connected provider models, HTTP acceptance, existing question and permission stream |
| Private bridge | Client-defined sessions, revisions, message IDs and optional pagination | Read-only by default. Optional sends and steering require a matching receipt. |
| MCP | A process-specific question session | The shared ask_user tool accepts structured questions and returns answers over stdio. |
| Terminal | Current visible output, with native history when explicitly identified | Available terminal controls and local submission feedback depend on the client. |

In-process integrations implement ChatProvider and Conversation in request/chat.go. Events invalidate a snapshot. Providers without events return a nil channel for periodic refresh. The service publishes a changed suffix only when the viewer supplies the matching base revision. Other viewers get a complete current window. Removing the link closes its connection. It does not terminate the underlying agent.

## Automatic attachment

Manual linking is the default. On a trusted host, `-attach-live codex,opencode` authorizes sharing eligible current and future sessions of both adapters with **all paired devices**, including history and input. Specify just one name to limit the scope. Each named adapter must be configured and available at startup. Use manual links if any of those conversations must stay private.

A local Herdr pane must report the native session ID. A tmux pane needs a session marker matching the foreground process group. Only trust markers from a trusted local environment. Guaita requires a unique observed pane, a terminal identity and the same provider session after connection. Titles, text matches, history files and Core terminals cannot grant access. Up to eight conversations can be linked at once.

Once linked, the conversation can outlive its terminal. Unlink on the host to revoke it. Automatic attachment skips that conversation for the remaining lifetime of the server. Restart without the flag to disable discovery.

On a transport interruption Guaita keeps the last visible messages and retries the same loaded local daemon thread or idle ACP profile after 1, 3 and 9 seconds. It never replays input. An explicit close or an interrupted active ACP worker ends the link. If recovery fails, link again on the host.

## Selection and delivery

Each dashboard window has its own terminal selection. An initial visit with one standalone linked conversation opens its chat. Choosing a terminal overrides this default. If a selected link disappears, the composer waits for a new selection or the same provider and session to be explicitly linked again. This does not create another remote pairing.

The built-in send paths reserve a nonce and base revision before dispatch. With a profile, Guaita keeps the last 4,096 reservations in a private file adjacent to the configuration, with the suffix `.deliveries`. Each reservation contains digests of the provider and session, revision and nonce. A pending question or another send on the same latest revision blocks dispatch. When delivery is uncertain, check history before retrying. The provider remains responsible for durable idempotency.

## Private bridge for another client

Run a trusted local adapter in a private directory owned by the account running Guaita, with directory permissions 0700. Pass its absolute Unix socket path to Guaita with the option below. The adapter implements HTTP over the socket. Browser input cannot select a socket or upstream host.

```sh
guaita -chat-bridge-socket "$HOME/.local/run/example/chat.sock"
```

All successful responses use HTTP 200 and JSON, up to 8 MiB per response. Non-success or missing acknowledgements after a write leave delivery uncertain. Do not retry automatically.

**GET /v1/sessions** returns the selectable sessions. Omit send for read-only access. Include steer only if the adapter can atomically check the active turn before accepting input.

```json
[{"id":"demo","name":"Example","models":["fast"],"features":["history","send","steer"]}]
```

**GET /v1/history?session=demo&cursor=** returns messages in chronological order. Each row has a unique, stable ID within the session. Repeating the same text must preserve distinct IDs. Use user, agent or terminal as the role. Change the revision on any relevant state change. Use an empty turn for idle sessions and an empty cursor when no older page exists. Scope every cursor to its session.

```json
{"session":"demo","revision":"r4","turn":"","cursor":"","rows":[{"id":"m1","role":"user","text":"Check totals"},{"id":"m2","role":"agent","text":"Totals match."}]}
```

For a question, include `question_state` on its original row. Use `answered` for a recorded response, `closed` for a closed question without confirmation or `unconfirmed` for an uncertain outcome. Use `question_count` and `answered_count` for grouped questions. A `pending` row requires a `request_id` matching an actionable inbox request for that source and session before the UI offers a reply. Returning a historical row alone cannot authorize an action.

**POST /v1/send** receives the exact destination, base revision, expected turn, model, text and nonce. The adapter must reject stale state and enforce idempotency per session and nonce across restarts. An empty model preserves the current choice.

```json
{"session":"demo","revision":"r4","turn":"","nonce":"n1","model":"fast","text":"Review the next report"}
```

Return an opaque receipt only after the provider accepts the input.

```json
{"session":"demo","nonce":"n1","receipt":"turn-5"}
```

## Boundaries

Linking a conversation grants read and send access to Guaita's paired device until unlink or server restart. History stays with its provider. Guaita keeps active links, local claims and cached windows in memory. A browser reconnect can recover history. A lost provider connection may require relinking. A transport receipt alone cannot establish that the agent processed a message. The terminal and an independent native client cannot share atomic claims without a provider-level identity and conditional send operation.

## ACP over standard input and output

Use `guaita -acp-config "$HOME/.config/guaita/acp.json"` to offer existing sessions from trusted local programs. The file must be private (mode 0600). Keep it outside the checkout. For example, replace the sample executable, directory and session ID with values from the same agent installation.

```json
[
  {
    "name": "example",
    "command": "/opt/bin/opencode",
    "args": ["acp", "--pure"],
    "cwd": "/work/example",
    "sessionId": "example-session"
  }
]
```

Each entry is a separate provider instance. Keep names unique and stable. The command runs directly with the server user's privileges and environment. Only use trusted binaries and directories. No agent starts during discovery. On the host, open **Sessions → Manage shared conversations**, select the profile, then **Link**. Linking launches a dedicated worker and grants the paired device access to that session. Unlinking stops the worker and can interrupt its turn. Manual grants expire on server restart.

The agent must already be authenticated and support [ACP v1 session loading](https://agentclientprotocol.com/protocol/session-setup). Loading replays text updates with explicit user and agent roles. It does not attach to an arbitrary running terminal. Keep one writer for a session. The adapter sends text and answers live permission choices through the existing inbox. It does not expose reasoning, tool contents, file APIs, model switching or a generic terminal. Limits are 8 MiB per protocol line, 16 MiB of text and 100,000 rows. An unsupported or inconsistent replay fails the link.

After an idle disconnect Guaita tries to reload the same session three times. It never resends a prompt or a permission. If the worker exits during a turn, check the original client before linking again. A transport write alone cannot confirm a prompt. An uncertain reply should be checked against the agent.

## Herdr Core terminals

Install the [Core CLI](https://herdr.dev/core) as `hc` on the host. The default monitor stays unchanged. Choose which machines the paired device may see and control.

- `guaita -backend core` monitors local Core terminals only.
- `guaita -core-machines local,lab` adds local Core and a previously configured Core machine named `lab` to normal terminal discovery.
- `guaita -backend tmux -core-machines lab` combines tmux with that machine alone.

These options share **all live terminals** on each selected Core machine, including ordinary shells. Use only with a trusted paired device. No machine is added to Core by Guaita. A machine prefix, terminal address, creation time and process ID distinguish terminals. Replacing a process invalidates its old controls. The CLI must report the complete machine-qualified address for remote terminals.

Core events trigger inventory refreshes. Polling reconciles missed events. OSC 7501 supplies status. A blocked terminal opens for manual key review. A normal terminal accepts text via `hc send`. The output stays in Terminal, separate from chat history. Core does not provide a provider receipt, author roles or a native conversation ID. Use the original Core client to start or close terminals. Local attachment commands and TUI permission menus are unavailable on Core panes.
