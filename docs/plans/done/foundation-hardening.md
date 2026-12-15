# Foundation hardening

Status: done · Opened 2026-12-14 · Closed 2026-12-14 · all seven phases landed
Roadmap: [Current status](../../ROADMAP.md); P1, P2, and P5 were the minimum before the R1 alpha tag.

Outcome: `meld.db` upgrades are versioned and backed up, media is capped at 2 GiB with a working Clear cache, sends survive offline with a stable network id, logs rotate and diagnostics export in one action, a failed engine start blocks the app instead of showing the login screen, search hits open in an anchored window, and the dead thread/channel entry points are hidden.

## Goal

Make Meld safe to run on real chat history before adding more features: versioned schema upgrades with automatic backups, bounded media storage, a real offline send queue, local diagnostics, a search result that always opens, and no clickable dead features.

## Decisions

| Decision | Choice |
| :--- | :--- |
| Schema upgrades | `PRAGMA user_version`, baseline 1, additive `ALTER TABLE`, refuse a database newer than the binary |
| Backup | `VACUUM INTO <data>/backups/meld-v<from>-<utc>.db` before an upgrade, keep 3, abort the upgrade if the backup fails |
| Integrity | `PRAGMA quick_check` at open; show a blocking error instead of migrating a corrupt database |
| Media cap | 2 GiB on-disk LRU by message age; 64 MiB maximum inline fetch; Settings "Clear cache" |
| Offline sends | Retry transient errors with backoff (2s → 30s cap), keep `pending` until success or cancel, resume at startup within 7 days |
| Retry identity | Stable per-`client_id` network id: WhatsApp `SendRequestExtra.ID`, Telegram `RandomID` |
| Diagnostics | Rotating local `slog` file plus a text export; no message text, media names, or session keys |
| Search jump | New `open_room_around`; anchored window with "Jump to latest"; removes the silent 240-message limit |
| Dead UI | Hide thread and channel entry points until F1/F2 |
| Bundle id | `org.meld.app`, changed before R1 so the app data path is final |

Rejected: keep growing the newest-message window until a search hit appears. It is slow, can request hours of history, and still fails silently. Rejected: retrying sends without stable network ids, because a crash after send can duplicate the message.

## Non-goals

- Forwarding, mark as unread, chat export, search pagination (F3), thread data (F1), broadcast channels (F2).
- Bidirectional pagination around a search hit; the anchored view offers "Jump to latest" instead.
- App lock and database encryption (Phase 2).
- Backing up `whatsapp.db` or `telegram.session`; only `meld.db` migrates here.
- Android and any new messaging surface.

## Context

- `engine/internal/core/store.go:74-112` opens `meld.db` with WAL and creates tables with `CREATE TABLE IF NOT EXISTS`. There is no `PRAGMA user_version`; `ensureAccountsSchema` (`:227`) is the only repair path. Adding a column to `chats` or `messages` later will not reach an existing database.
- `src-tauri/src/commands/mod.rs:136-170` (`open_room`) and `:255-268` (`paginate_back`) grow a window from the newest message. `src/stores/session.ts:422-468` loops at most six pages (~240 messages) to find a search hit and then stops silently.
- `engine/internal/core/queries.go:116-127` writes every downloaded media file under `media/`; nothing evicts. `src-tauri/src/commands/mod.rs:452-510` reads a whole media file into memory before returning it to the webview.
- `engine/internal/core/engine.go:455-490` launches each send immediately; `engine/internal/core/store.go:1335` marks it failed on any error, including offline. Pending rows persist but nothing resumes them at startup.
- `engine/internal/core/whatsapp.go:356` uses `waLog.Noop`; gotd defaults to `log.Nop` (`telegram/options.go:292`). An engine start failure in `src-tauri/src/lib.rs:19` is only printed to stderr.
- `src-tauri/src/lib.rs` registers the IPC surface in `docs/ARCHITECTURE.md:133-172`.
- Release state (2026-12-14): `src-tauri/tauri.conf.json` still has `identifier: "org.meld.android"`; `engine/waspike` is a 26 MB untracked binary; CI runs `go test`, `cargo check`, and `vue-tsc` but not `cargo test`; no `v*` tag exists for R1.
- Verified 2026-12-14: `cd engine && go test ./...` passes. whatsmeow `v0.0.0-20261209130540-c9d56b97bb4c` accepts a caller-supplied message id in `SendRequestExtra` (`send.go:146-148`). gotd `v0.179.0` accepts `RandomID` on `MessagesSendMessageRequest` and `MessagesSendMediaRequest`. SQLite `VACUUM INTO` requires 3.27+, satisfied by `modernc.org/sqlite v1.64.0`.

## Design

### 1 Schema and backups

- `const schemaVersion = 1` in `store.go`.
- `OpenStore` order: open, `PRAGMA quick_check` (expect one `ok` row), read `user_version`, backup if the file existed before this run and `user_version < schemaVersion`, run `init`, set `user_version = schemaVersion`.
- `ensureColumns` compares `PRAGMA table_info` with the expected `chats` and `messages` columns and runs additive `ALTER TABLE ... ADD COLUMN` for any missing one. It never edits or drops data. `ensureAccountsSchema` and `migrateLegacyWA` stay.
- Refuse to open when `user_version > schemaVersion` with "database was created by a newer Meld".
- Backup uses `VACUUM INTO ?` into `<dataDir>/backups/`, then prunes to the three newest files. A backup error aborts startup; the UI shows the error from P5.
- Tests: legacy schema gains missing columns; `user_version` becomes 1; one backup exists; five backups prune to three; a newer version is refused.

### 2 Media cache

- `mediaCacheCapBytes = 2 << 30`, overridable with `MELD_MEDIA_CACHE_MB`.
- `Store.PruneMediaCache(capBytes)` reads messages with `media_path` or `thumb_path`, stats the files, deletes the oldest cached media by message `ts` until the total fits, and clears the corresponding path and mime columns. Missing files get their columns cleared. Run at engine start and on a 24-hour ticker.
- `q:"cache_info"` returns `{media_bytes, avatar_bytes, files}`. `cmd:"clear_media_cache"` deletes `media/` and `avatars/` files and clears cached path columns. Both are wired through Rust and a Settings → General "Clear cache" row with a confirmation and freed-space toast.
- Rust `fetch_media` refuses `mode: "file"` above 64 MiB with `media_too_large: <size>`, while thumbnails still load. The media UI shows "Too large to preview — X MB" for that prefix.
- Tests: cap eviction order, path clearing, clear-cache, missing-file cleanup.

### 3 Offline queue

- Add `ErrNotConnected` in `engine.go`; both `connectedClient` implementations wrap it. `isRetryableSendError` retries `ErrNotConnected`, timeouts, `net.Error`, and Telegram `FloodWait`; every other error is permanent.
- `launchSend` becomes a loop: reload the pending row, send, promote on success, write a retry note on transient failure, sleep the backoff, and stop on cancel, shutdown, or permanent failure.
- `sendPayload` gains `net_id`, derived at insert from `client_id`:
  - WhatsApp: `3EB0` + the first 16 hex characters of `sha256(client_id)`.
  - Telegram: the first 8 bytes of `sha256(client_id)` as a positive `int64`.
  - Retries reuse the persisted id; `SendText`/`SendMedia` take it and pass `SendRequestExtra{ID}` or `RandomID`.
- `Store.ListPending()` and a startup resume after both managers start. Resume only messages younger than seven days; older pending rows become failed with "expired while offline".
- UI: pending keeps "Queued until back online"; a transient retry stores `send_error` so the title can say "Reconnecting…". Failed stays manual retry. Cancel still removes the row and stops the loop.
- Tests: retry classification; a fake sender failing twice with `ErrNotConnected` then succeeding promotes once; same `net_id` across attempts; cancel stops the loop; resume selects only recent pending rows.

### 4 Diagnostics and startup errors

- Rotating file logger at `<dataDir>/logs/meld.log` (5 MB × 3), `slog` text format, default Info; `MELD_LOG_LEVEL=debug` enables verbose. No message text, media names, JIDs, or keys.
- Wire whatsmeow's `waLog.Logger` through a small adapter and gotd's `logslog` adapter; library logs stay at Warn unless verbose.
- `export_diagnostics()` writes `~/Downloads/Meld Diagnostics <timestamp>.txt` via Tauri's download path: app version, OS/arch, data dir, database and log sizes, schema version, room/message counts, sync and account states, and the log tail. Settings → General gets the action and shows the path.
- `LocalState` gains `startup_error`. A failed `meld_engine_start` stores it; a new `startup_error()` IPC command returns it before session restore. `App.vue` shows a blocking "Meld couldn't start" screen with the error and data path instead of the normal offline state.
- Tests: rotation rollover; diagnostics redaction/format; startup error round-trip.

### 5 Search anchor

- `Store.GetMessagesAround(chatID, msgID, limit)` returns the target plus `limit/2` before and after it, ordered oldest first. New engine query `q:"around"`.
- `open_room_around(room_id, event_id, limit?)` maps that window and sets `OpenRoomState{anchored: true, oldest_raw_id, latest_raw_id: None}`. Leaving `latest_raw_id` empty makes the existing `mark_read` fall back to the chat's `last_message_id`, preserving today's "open marks the chat read" behavior.
- `paginate_back` for an anchored room returns `true` without querying; auto-pagination and the load-older button stop. A small ChatPane banner says "Showing a search result" with "Jump to latest", which calls the normal `selectRoom(roomId)` and clears the anchor and highlight.
- `session.selectRoom` uses `openRoomAround` when `targetEventId` is present, sets `searchAnchor` and `highlightEventId`, and deletes the six-page `focusRoomEvent` loop.
- Tests: around window for first, middle, and last message; unknown id; Rust state bounds; manual search jump and jump-to-latest.

### 6 Dead UI

- `src/lib/features.ts` exports `threadsEnabled = false` and `telegramChannelsEnabled = false`.
- `ChatPane.vue` hides "Reply in thread", thread summaries, and the thread drawer entry when disabled; `SettingsModal.vue` hides the Channels section. The stubs and drawer code stay for F1/F2.
- Verify no clickable empty drawer or inert Channels tab remains.

## Phases

- [x] **P1 Release hygiene** — bundle id, artifact hygiene, CI.
  - Files: `src-tauri/tauri.conf.json`, `.gitignore`, `.github/workflows/ci.yml`.
  - Verify: `pnpm exec vue-tsc --noEmit`; launch the app and confirm `~/Library/Application Support/org.meld.app`.
  - Exit: bundle id is `org.meld.app`; `engine/waspike` is deleted and ignored; CI runs `cargo test`.
  - Note: existing dev data under `org.meld.android` must be moved manually; no released users exist yet.
  - Note: the stray binary was already gone; `/engine/waspike` is now ignored so a rebuild cannot commit it. `vue-tsc` and `cargo test` pass; the app-launch data-path check stays manual. Data paths in `docs/ARCHITECTURE.md` and `README.md` were updated with the id.

- [x] **P2 Schema versioning and backups** — `user_version`, additive columns, backup, integrity, tests.
  - Files: `engine/internal/core/store.go`, `engine/internal/core/store_test.go`.
  - Verify: `cd engine && go test ./...`.
  - Exit: a version-0 database opens as version 1 with a backup; a newer version and a corrupt database fail loudly.
  - Note: `quick_check` runs before any schema work, the backup is `VACUUM INTO backups/meld-v<from>-<utc>.db` pruned to three, and `ensureColumns` adds only missing columns for `chats` and `messages`. Tests cover fresh, legacy upgrade with data preserved, newer version refused, corrupt file refused, and backup pruning. Opening a real alpha `meld.db` copy stays manual.

- [x] **P3 Media cache cap** — prune, clear, size info, fetch cap.
  - Files: `engine/internal/core/store.go`, `engine/internal/core/engine.go`, `src-tauri/src/commands/mod.rs`, `src-tauri/src/lib.rs`, `src/lib/ipc.ts`, `src/components/SettingsModal.vue`, `src/components/MediaMessage.vue`, `src/components/MediaLightbox.vue`, `docs/ARCHITECTURE.md`.
  - Verify: `cd engine && go test ./...`; `cargo check --manifest-path src-tauri/Cargo.toml`; `pnpm exec vue-tsc --noEmit`.
  - Exit: pruning holds the 2 GiB cap, Clear cache frees disk, and a 100 MB file shows the size error instead of loading.
  - Note: cap is 2 GiB (`MELD_MEDIA_CACHE_MB` override), pruned at start and on a 24-hour ticker; `cache_info`/`clear_media_cache` are live in Settings → General → Storage with a confirm step and a freed-space toast. `fetch_media` refuses `mode: "file"` above 64 MiB with `media_too_large: <bytes>`; the bubble and lightbox render "Too large to preview — X MB". Store tests cover eviction order, missing files, clear-cache, and size info. The 100 MB end-to-end check needs a real oversized message and stays manual.

- [x] **P4 Offline queue and idempotent retries** — sentinel errors, retry loop, stable ids, resume.
  - Files: `engine/internal/core/engine.go`, `engine/internal/core/store.go`, `engine/internal/core/whatsapp.go`, `engine/internal/core/telegram.go`, `engine/internal/core/engine_test.go`.
  - Verify: `cd engine && go test ./...`; `cargo check --manifest-path src-tauri/Cargo.toml`.
  - Exit: a message sent offline stays pending and sends once after reconnect; a restart resumes it; a retry does not duplicate it.
  - Note: `ErrNotConnected` is wrapped by both `connectedClient`s; retryable errors are that sentinel, deadlines, `net.Error`, and `FLOOD_WAIT`, with a 2s → 30s backoff. `send_payload.net_id` is derived once from `client_id` (`3EB0…` for WhatsApp, positive int64 for Telegram) and reused on every attempt. Startup resumes pending rows under seven days and fails older ones with "expired while offline"; the pending chip reads "Reconnecting…" while a retry note is stored. Tests cover classification, two failures then one send, stable ids across attempts, cancel stopping the loop, and resume expiry. Real reconnect behavior stays manual.

- [x] **P5 Diagnostics and startup error screen** — file logger, export, startup state.
  - Files: `engine/internal/core/logging.go` (new), `engine/internal/core/engine.go`, `engine/internal/core/whatsapp.go`, `engine/internal/core/telegram.go`, `src-tauri/src/lib.rs`, `src-tauri/src/local/mod.rs`, `src-tauri/src/commands/mod.rs`, `src/lib/ipc.ts`, `src/App.vue`, `src/components/SettingsModal.vue`, `docs/ARCHITECTURE.md`.
  - Verify: `cargo check --manifest-path src-tauri/Cargo.toml`; `pnpm exec vue-tsc --noEmit`; manual export and forced start failure.
  - Exit: logs exist and rotate; diagnostics export contains no message content; a bad database shows the blocking error screen.
  - Note: `meld.log` rotates at 5 MB with two backups; app logs run at Info, library logs (whatsmeow adapter + gotd `logslog`) at Warn, `MELD_LOG_LEVEL=debug` lifts both; the whatsmeow adapter masks digit runs. `q:"diagnostics"` feeds the Rust report, which writes `~/Downloads/Meld Diagnostics <UTC>.txt` and is reachable from Settings → General. A failed engine start stores `StartupFailure { message, data_dir }`; `App.vue` renders the blocking screen before session restore. Tests cover rotation, redaction, report formatting, log tail, and the startup-error round-trip. Manual export and a forced bad-database start remain manual.

- [x] **P6 Search anchor** — around query, anchored open, banner, remove the six-page loop.
  - Files: `engine/internal/core/store.go`, `engine/internal/core/queries.go`, `engine/internal/core/types.go`, `src-tauri/src/commands/mod.rs`, `src-tauri/src/local/mod.rs`, `src-tauri/src/lib.rs`, `src/lib/ipc.ts`, `src/stores/session.ts`, `src/components/ChatPane.vue`, `src/App.vue`, `docs/ARCHITECTURE.md`.
  - Verify: `cd engine && go test ./...`; `cargo check --manifest-path src-tauri/Cargo.toml`; `pnpm exec vue-tsc --noEmit`.
  - Exit: a hit older than 240 messages opens with a highlight and "Jump to latest"; no silent failure.
  - Note: `q:"around"` returns half the window on each side of the hit; `open_room_around` marks `OpenRoomState.anchored` and leaves `latest_raw_id` empty so `mark_read` still falls back to the chat's last message. `paginate_back` returns `true` for anchored rooms, and the timeline hides load-older, stops auto-pagination, and shows the "Showing a search result" banner with "Jump to latest". `focusRoomEvent` is gone. Go tests cover first/middle/last and unknown ids; `extract_id_bounds` tests the pending-edge bounds. The visual jump stays manual.

- [x] **P7 Hide dead thread and channel UI** — feature flags, remove entry points.
  - Files: `src/lib/features.ts` (new), `src/components/ChatPane.vue`, `src/components/SettingsModal.vue`, `src/App.vue`.
  - Verify: `pnpm exec vue-tsc --noEmit`; manual UI pass.
  - Exit: no clickable empty thread drawer or inert Channels tab remains.
  - Note: `threadsEnabled = false` removes the three "Reply in thread" menu items, the thread summary chip (and its virtual-row height), and the `ThreadDrawer` mount; `telegramChannelsEnabled = false` removes the Channels nav item and section. Stubs and drawer code stay for F1/F2. `vue-tsc` passes; the visual pass stays manual.

## Acceptance criteria

- A version-0 `meld.db` upgrades to version 1, creates one backup, keeps every chat/message, and a newer or corrupt database fails with a readable error.
- The media directory stays at or below 2 GiB after pruning; "Clear cache" frees space; a file over 64 MiB shows a clear "too large" state instead of loading into the webview.
- A text and a media message sent while offline stay pending, send exactly once when the connection returns, survive an app restart, and can be cancelled while waiting.
- Engine logs exist and rotate; the diagnostics export opens and contains version, state, and log tail but no message text, media names, or session keys.
- A forced engine start failure shows a blocking error screen, not the normal offline app.
- A search hit older than 240 messages opens in an anchored window with a highlight and a working "Jump to latest".
- No clickable empty thread drawer or inert Channels tab remains.
- `cd engine && go test ./...`, `cargo check --manifest-path src-tauri/Cargo.toml`, and `pnpm exec vue-tsc --noEmit` pass.

## Verification status (2026-12-14)

Automated and passing: `cd engine && go test ./...`, `go vet ./...`, `cargo check --manifest-path src-tauri/Cargo.toml`, `cargo test --manifest-path src-tauri/Cargo.toml` (11 tests), `pnpm exec vue-tsc --noEmit`, secret/path grep.

Covered by tests: legacy schema upgrade with backup and preserved data, newer/corrupt database refusal, backup pruning, cache eviction order, missing-file cleanup, clear-cache, cache size info, retry classification, two failed attempts then one send with a stable net id, cancel stopping the loop, resume with seven-day expiry, log rotation and number redaction, diagnostics formatting and log tail, startup-error round-trip, anchored window first/middle/last/unknown, and the anchored bounds ignoring pending edges.

Manual checks passed (maintainer, 2026-12-15):
- P2: open a copy of a real alpha `meld.db` and confirm chats/history survive with one backup.
- P3: a real >64 MiB message shows "Too large to preview", and Settings → Clear cache frees disk without breaking an open media bubble.
- P4: send while actually offline, reconnect, and confirm exactly one delivery; restart mid-retry.
- P5: export diagnostics from Settings.

Manual checks passed (maintainer, 2026-12-15) for the remaining items:
- P1: launch the app and confirm the data path is `~/Library/Application Support/org.meld.app`; move any dev data from `org.meld.android` once.
- P5: force a bad-database start.
- P6: click a search hit older than 240 messages; confirm the highlight, banner, and Jump to latest.
- P7: visual pass that no thread/channel entry point remains.

## Test matrix

| Case | Expected |
| :--- | :--- |
| Fresh database | Version 1, no backup, normal start |
| Version-0 database with missing columns | Columns added, version 1, one backup, no data loss |
| Newer `user_version` | Startup refused, data untouched |
| Corrupt database | `quick_check` fails, blocking error, no migration |
| Media below/above cap | Nothing pruned / oldest files deleted and paths cleared |
| Missing cached media file | Path columns cleared, no error |
| 100 MB media fetch | `media_too_large`, no webview load |
| Offline text/media send | Pending, then sent once on reconnect |
| Offline send + restart | Resumed from the persisted payload |
| Cancel while retrying | Loop stops, row removed |
| Permanent send error | Failed immediately, manual retry intact |
| Search hit first/middle/last | Anchored window, highlight, jump to latest works |
| Thread/channel flags off | No entry points; drawer/tab unreachable |

## Risks

1. **Migration still breaks a database.** Back up before every upgrade, run additive-only changes, abort on backup or integrity failure, and test a version-0 fixture.
2. **Auto-retry duplicates a message.** Reuse the persisted network id on every attempt; if a server does not dedupe, the message stays at-least-once and the retry note makes it visible. Do not auto-retry permanent errors.
3. **Pruning deletes a file that is open.** POSIX unlink is safe on macOS; the database path is cleared and the media re-downloads on demand.
4. **The 64 MiB cap blocks a legitimate video.** The UI states the size; a later media plan can add streamed save/playback without changing this safety default.
5. **The bundle id change orphans dev data.** Move `org.meld.android` to `org.meld.app` manually once; no release has shipped under the old id.
6. **Hiding threads/channels looks like lost work.** The code and stubs remain; the flags are the only switch, and F1/F2 can re-enable them.
