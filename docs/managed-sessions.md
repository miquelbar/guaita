# Managed sessions

From the desktop or paired mobile dashboard, use **Sessions → New session**. With profile storage enabled, Guaita starts the selected agent in a managed PTY inside the new Herdr pane and shares it for the life of that launch. This records terminal output in the private SQLite history. Existing sessions keep their original launch mode. A verified native transcript or a pending terminal question takes priority over the managed stream. If the pane or terminal changes, the previous link cannot send to its replacement.

For a standalone launch, run a trusted interactive command on the Guaita host. The launcher owns a separate pseudoterminal (PTY) in the current directory and passes the argument vector directly to the program. It works independently of Herdr and tmux.

```sh
guaita run -- example-client
guaita run -share -- example-client
guaita run -config ./example.json -events -share -- example-client
```

Use the same profile as the dashboard. The default is the standard Guaita profile. Put launcher flags before the command. The first example records a private local session. Use **Sessions → Manage shared conversations** on the host to link it. The second explicitly grants automatic sharing to the dashboard and its paired device while the launcher is alive. This includes history and the ability to type into the program. Only share a program and output you trust with the paired device. Never enter credentials into a recorded terminal.

An administrative unlink removes automatic sharing for that run and invalidates queued input. A write already claimed by the terminal may still complete. There are eight concurrent link slots. Restarting the web server creates a new temporary handle for each live automatic grant. Manual links expire on restart. Closing the launcher ends the live connection. Ended sessions can be linked again as read-only history.

## Conversation identity

Each launch creates a random session ID and process generation. A fresh launch never inherits another process's delivery queue, even with the same executable, PID or directory. The web server can reconnect to the launcher. It cannot recover an exited process. For terminal-only clients, the identity describes the running program. Internal thread switches are opaque. Use separate launches for independent chats or a native provider for thread-specific delivery.

The default mode records the terminal output stream as **Terminal** with ANSI formatting removed. The local terminal receives the original bytes. Screen redraws and echoes may appear in the stream. Accepted remote input is recorded as **You**. Local keystrokes are never logged separately. The PTY receipt confirms a write, not acceptance by an agent. Multiline input and messages of 1,024 bytes or more require the program to enable bracketed paste. Message limits are 120 KiB per send and 1 MiB per structured event.

## Structured events and migration

With `-events`, the client or its lifecycle hook supplies all conversation rows, including user turns. Terminal output remains local. Run `guaita event` from the client hook with a single JSON record on standard input. The child inherits the profile, session ID and generation. Keep these environment variables scoped to the session. Use a unique, stable ID for each message. Identical repetitions are idempotent and conflicting repetitions fail.

```sh
printf '%s\n' '{"id":"turn-1","role":"agent","text":"Ready."}' | guaita event
```

For an existing conversation, export its structured messages in chronological order as JSON Lines with fields `id`, `role` and `text`, plus an optional RFC 3339 `timestamp`. Roles are `user`, `agent` or `terminal`. Import into a new launch with the client's own resume arguments.

```sh
guaita run -history example.jsonl -- example-client resume example-thread
```

The import is atomic and copies history only. Duplicate IDs in an export are rejected. Export only the prefix preceding the first live event. Existing native providers, external bridges, hooks and terminal sessions remain independent. No live PTY is taken over and no older history is imported automatically.

## Storage and delivery

The private directory beside the configuration file has the suffix `.sessions`. SQLite stores unencrypted message text, process metadata and send reservations locally. Treat the database and its journal files as sensitive. History persists until removed. Stop launchers and the server before backing up or removing the directory. Removing it deletes all managed histories and deduplication records for that profile.

Each send reserves the generation, current revision and a client nonce before dispatch. The owner checks the latest revision and a three-second deadline before claiming a write. Duplicate or stale sends are rejected. A crash or partial write after the claim leaves delivery uncertain. Guaita never automatically replays it. Inspect the terminal before deciding whether to submit another message.
