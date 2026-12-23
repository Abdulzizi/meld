# Meld on-device engine contract

The app talks to WhatsApp and Telegram directly through a Go engine (`engine/`) built as a C static library and linked into the Tauri Rust core. There is no server. Scope for now: macOS only.

Layers:

```
Vue UI  ──(existing IPC commands + events, unchanged names/DTOs)──►  Rust (src-tauri)
Rust    ──(C ABI below, JSON strings)──►  Go engine (whatsmeow + gotd/td + modernc sqlite)
```

The Vue UI keeps its IPC contract (`src/lib/ipc.ts`, `src-tauri/src/dto.rs`). Rust implements that contract on top of the engine; there is no Matrix or other server SDK in the tree.

## C ABI

```c
typedef void (*meld_event_cb)(const char* json);
int   meld_engine_start(const char* config_json, meld_event_cb cb);
char* meld_engine_command(const char* command_json);
char* meld_engine_query(const char* query_json);
char* meld_engine_last_error(void);
void  meld_engine_free(char* p);
void  meld_engine_stop(void);
```

- `meld_engine_start`: `{"data_dir": "...", "tg_api_id": 0, "tg_api_hash": ""}`. Returns 0 on success. On failure the reason is available from `meld_engine_last_error` (heap string, free with `meld_engine_free`) so the app can show the real message instead of a numeric code.
- `meld_engine_command`: fire-and-forget, returns NULL if accepted, otherwise a heap error string the caller must release with `meld_engine_free`. Results arrive as events.
- `meld_engine_query`: synchronous, reads the local store (some queries may hit the network, noted below). Always returns a heap string `{"ok":true,"data":...}` or `{"ok":false,"error":"..."}`. The caller must release it with `meld_engine_free`. Safe to call from any thread, concurrently.
- Events: JSON objects passed to the callback from any thread. The string is only valid during the call.

## Identifiers

- `chat_id`: network-prefixed and stable across restarts.
  - WhatsApp: `wa:<account>:<jid>`, where `account` is the local slug (`wa1`, `wa2`, …) and the JID is `123@s.whatsapp.net`, `123@g.us`, or `123@lid`. LID and phone-number JIDs of the same person map to one chat. Prefer the phone-number JID when known. The slug, not the phone number, is the account identity, so it survives a number change and a re-link.
  - Telegram: `tg:user:<id>`, `tg:chat:<id>`, `tg:channel:<id>`. Access hashes live in the engine store, never in ids.
- `id` (message): the network message id as a string (WA message id, TG message id). It is unique within a chat only.
- `client_id`: random id chosen by the caller for a send, echoed back on the pending/sent/failed message.
- Timestamps: Unix milliseconds.

## Data shapes

Chat:

```json
{"id":"wa:wa1:...","network":"whatsapp","account":"wa1","account_label":"WhatsApp · 1234567890",
 "name":"...","is_group":false,
 "has_avatar":true,"is_pinned":false,"is_archived":false,"is_muted":false,
 "unread_count":0,"mention_count":0,"last_preview":"...","last_ts":0,"last_message_id":"..."}
```

Message:

```json
{"id":"...","chat_id":"...","sender_id":"...","sender_name":"...","from_me":false,"ts":0,
 "kind":"text|image|video|audio|voice|file|sticker|location|deleted|unsupported",
 "text":"...",
 "media":{"mime":"...","filename":"...","size":0,"width":0,"height":0,"duration_ms":0,"has_thumbnail":false},
 "reply_to":{"id":"...","sender_name":"...","preview":"..."},
 "reactions":[{"key":"👍","count":1,"mine":false}],
 "edited":false,
 "status":"pending|sent|delivered|read|failed","error":"...","client_id":"..."}
```

Optional fields are omitted when empty. `text` is the caption for media.

## Mentions

- Incoming Telegram `MessageEntityMentionName` entities, and `MessageEntityTextURL` entities with a `tg://user?id=` URL, are resolved to `@username` or the member display name before the message is stored. WhatsApp `MentionedJID` phone tokens are resolved through the whatsmeow contact store.
- Outgoing Telegram mentions are sent as `MessageEntityMentionName` entities. The `mentions` array on `send` carries the Telegram user id plus the UTF-16 offset and length of the `@Name` token in the message text.
- Outgoing WhatsApp mentions replace each `@Name` token with `@<phone>` in the network payload and list the JIDs in `ContextInfo.MentionedJID`; the local pending message keeps the display name until the network echo resolves it.
- WhatsApp has no `@username`; names come from the contact store, the message push name, or a sender name cached in message history. Placeholder names such as `-` and raw JIDs are ignored, and when no name is known the phone number stays in the text.

## Queries

| Query | Result |
| :--- | :--- |
| `{"q":"accounts"}` | `[{"network","account","state","id","name","label"}]`, one row per linked WhatsApp number plus one Telegram row (`account` is `""` for Telegram; states as in the `wa_state`/`tg_state` events) |
| `{"q":"chats"}` | `[Chat]`, sorted pinned first, then `last_ts` desc |
| `{"q":"chat","chat_id"}` | `Chat` |
| `{"q":"members","chat_id","limit"?}` | `[{"id","name","username"}]` for a chat: participants are fetched from the network on first call and cached for 5 minutes. Telegram groups, channels, and DMs plus WhatsApp groups and DMs are supported |
| `{"q":"messages","chat_id","before_id"?,"limit"}` | `[Message]` oldest to newest, the `limit` messages before `before_id` (or the latest when absent), local store only |
| `{"q":"message","chat_id","id"}` | `Message` |
| `{"q":"messages_by_ids","chat_id","ids":[...]}` | `[Message]` oldest to newest for the ids that still exist; unknown ids are skipped |
| `{"q":"around","chat_id","id","limit"}` | `[Message]` oldest to newest: the target plus about half of `limit` before and after it. Unknown ids fail; used for search jumps instead of growing the newest-message window |
| `{"q":"search","text","network"?,"chat_id"?,"offset"?,"limit"}` | `[{"chat_id","chat_name","network","account","account_label","message":Message}]`, SQLite FTS5 over message text, newest first. `network` and `chat_id` narrow hits before `offset`/`limit` pagination applies |
| `{"q":"media","chat_id","id","thumbnail"?}` | `{"path","mime"}`: downloads on first call (network, may block), then cached under `data_dir/media/` |
| `{"q":"avatar","chat_id"}` | `{"path","mime"}` or `{"path":""}` when there is none: downloads on first call, cached under `data_dir/avatars/` |
| `{"q":"chat_media","chat_id","filter","limit"?}` | `[Message]` newest first filtered to `media` (image/video), `files` (file/audio/voice), or `links` (text containing `http://`/`https://`), excluding deleted and failed rows |
| `{"q":"cache_info"}` | `{"media_bytes","avatar_bytes","files"}` for the media and avatar directories |
| `{"q":"diagnostics"}` | `{"schema_version","chats","messages","pending"}` for the diagnostics export |

## Commands

| Command | Effect |
| :--- | :--- |
| `wa_login{account?}`, `wa_logout{account?}`, `set_wa_label{account,label}`, `tg_qr_login`, `tg_login{phone}`, `tg_code{code}`, `tg_password{password}`, `tg_logout`, `status` | WhatsApp QR pairing (code arrives as `wa_qr`). An absent `wa_login` account reuses an unlinked number or reserves the next slug; a slug re-links that number. `set_wa_label` updates the custom display label for that slug. `wa_logout` with an account unlinks only it; without an account unlinks every number. Unlinking WhatsApp or Telegram purges that account's local chats, messages, and cached media. Telegram linking by QR (URL arrives as `tg_qr`) or by phone/code/2FA; `status` re-emits every state |
| `send{chat_id,text,reply_to?,client_id,mentions?}` | stores a pending message (with `client_id`) at once, then sends it. The status moves to sent or failed. Transient failures (not connected, timeouts, `net.Error`, Telegram `FLOOD_WAIT`) keep the row pending and retry with a 2s → 30s backoff under a stable network id; older pending rows resume at startup and expire after seven days. `mentions` is `[{id,offset,length}]`: Telegram user ids or WhatsApp JIDs with UTF-16 offsets into `text` |
| `send_media{chat_id,path,filename?,mime,caption?,voice?,duration_ms?,client_id}` | same, for a regular file validated inside `<parent(data_dir)>/upload_tmp/` (symlink-safe containment, 64 MiB upload limit). `voice:true` sends a voice note (ogg/opus). Staged files are deleted once sent, canceled, or when their account is unlinked |
| `react{chat_id,id,key}` | an empty `key` removes own reaction |
| `edit{chat_id,id,text}` | own messages only |
| `delete{chat_id,id}` | delete for everyone where allowed |
| `mark_read{chat_id,id}` | sends read receipts, sets unread to 0 |
| `typing{chat_id,active}` | chat presence/typing |
| `set_chat{chat_id,pinned?,archived?,muted?}` | persists local overrides in `local_flags` in the engine store; never writes upstream MTProto flags |
| `load_history{chat_id,before_id?}` | fetches older messages from the network (TG `messages.getHistory`; WA on-demand history sync request), stores them, then emits `messages_changed` |
| `retry{chat_id,client_id}` / `cancel{chat_id,client_id}` | resend a failed message or drop any pending one; cancel also stops its retry loop |
| `clear_media_cache` | deletes cached media and avatars, clears their store columns; the Rust command reports the freed bytes |

## Events

| Event | Payload |
| :--- | :--- |
| `wa_qr` | `{"type":"wa_qr","account":"wa2","code":"..."}`: WhatsApp pairing code for that number to render |
| `tg_qr` | `{"type":"tg_qr","url":"tg://login?token=..."}`: Telegram login URL to render as a QR code; a new token arrives roughly every 30 seconds until it is scanned or the 3-minute window expires |
| `wa_state`, `tg_state`, `error` | `{"account","state","jid"}` / `{"state","user"}` connection state and `{"network","account"?,"message"}` errors. The WhatsApp account is the slug, so one number's state never overwrites another's |
| `chats_changed` | `{"chat_ids":[...]}`: chat rows changed (new message, unread, name, flags). Rust re-queries them and emits `rooms_updated` |
| `messages_changed` | `{"chat_id","ids":[...]}`: messages inserted or updated (new, edit, delete, reaction, status, history). Rust fetches only those ids (`messages_by_ids`) for the open chat and emits `timeline_items` with the changed items plus the ids that no longer exist; the UI merges them into its list |
| `message` | a new incoming live message (full `Message` plus `chat_name`), used for notifications only |
| `typing` | `{"chat_id","users":[{"id","name"}]}` |

## Logging

- `data_dir/logs/meld.log`, `slog` text format, 5 MB per file with two rotated backups (`meld.log.1`, `meld.log.2`). Default level Info; `MELD_LOG_LEVEL=debug` enables verbose app and library logs.
- whatsmeow and gotd write through adapters at Warn by default. Meld never logs message text, media file names, JIDs, or keys; the whatsmeow adapter masks runs of six or more digits.
- Engine start failures stay fatal: the caller surfaces the error and the app shows a blocking startup screen.

## Sync and storage rules

- One SQLite database (`data_dir/meld.db`, modernc driver, WAL) holds chats, messages, reactions, Telegram peers (access hashes), Telegram update state, and FTS5. whatsmeow keeps its own device store in `data_dir/whatsapp.db`.
- WhatsApp accounts: `wa_accounts` maps a slug (`wa1`, `wa2`, …) to its JID, label, and push name. `accounts` is keyed by `(network, account)` with Telegram on `account = ''`. One `sqlstore.Container` holds every paired device; the engine runs one client per device and routes each chat command by the slug in the chat id. Unlinking WhatsApp or Telegram purges that account's local chats, messages, and cached media from disk. A pre-multi-account `meld.db` migrates its `accounts` table and rewrites `wa:<jid>` ids to `wa:wa1:<jid>` in chats, messages, reactions, FTS, and send payloads in one transaction.
- Local flag overrides: `local_flags` stores per-chat `pinned`, `archived`, and `muted` values locally so incoming syncs do not overwrite user choices.
- WhatsApp: ingest `HistorySync` on linking, capped to 90 days. Ingest live messages, receipts, reactions, edits, revokes, and push names. Skip status broadcasts and newsletters.
- Telegram: on connect, fetch dialogs (up to 300) and store the last 30 messages of each. Persist update state so messages received while the app was closed are recovered on the next start. Skip broadcast channels; keep groups and supergroups.
- Unread: Telegram uses the server dialog count, kept current through read updates. WhatsApp counts incoming messages after the chat's last read marker.
- Mentions: on startup, stored Telegram `@<id>` and WhatsApp `@<phone>` tokens are rewritten from cached peer and sender names, so older messages render mentions after an upgrade.
