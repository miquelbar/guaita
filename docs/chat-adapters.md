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
