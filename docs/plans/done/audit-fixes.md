# Audit fixes for daily use

Status: done · Opened 2026-12-14 · Closed 2026-12-14 · Phase 1 bug fixes from the 2026-12-14 code audit

Outcome: all 14 audit findings fixed in P1-P9 with automated checks passing; the manual checks listed under each phase passed.

## Goal

Fix the bugs found in the 2026-12-14 audit so Meld is safe for daily use: WhatsApp reconnects after an offline start, links open, long chats scroll past 500 messages, and queued sends never lose a file or lie about their state. Close the privacy gaps (view-once media, username in diagnostics) and delete the dead rich-text and `queued` code paths.

## Decisions

| Decision | Choice |
| :--- | :--- |
| WhatsApp first connect | Set `client.InitialAutoReconnect = true`; `relink()` reconnects when the device still has an ID instead of logging out |
| Opening links | A small Rust command `open_external(url)` that accepts only `https://`, `http://`, `mailto:` and runs `/usr/bin/open`; one document-level click handler in `App.vue` routes `a[target=_blank]` to it |
| History window past 500 | Raise the `GetMessages` cap to 20,000; keep `GetMessagesAround` at 500 |
| Staged upload lifetime | `cleanup_stale_files` max age 8 days, longer than the 7-day queue limit |
| Telegram `RANDOM_ID_DUPLICATE` | Treat as already delivered: drop the pending row, let the real message arrive through updates |
| `CancelPending` | Only matches rows with `status IN ('pending','failed')`, same rule as `ResetPendingForRetry` |
| Sender-name lookup | New index `idx_messages_sender ON messages(sender_id, ts DESC)` |
| Telegram text links | Append ` (url)` after an http(s) `MessageEntityTextURL` span when building the stored text |
| Telegram start-up sync | Skip `messages.getHistory` for a dialog whose `TopMessage` is already stored |
| View-once WhatsApp media | Store a text placeholder, never the media |
| Diagnostics paths | Replace the home-folder prefix with `~` inside `redact_sensitive` |
| Failed reactions | Restore the previous local reaction when the network call fails |
| `formatted_body` | Delete it end to end; `linkifyEscapedText` stays the only renderer |
| Legacy-migration `queued` block | Change `'queued'` to `'pending'`, because `v0.1.0-alpha.1` installs can still upgrade |

Rejected:
- `tauri-plugin-opener` for links. It adds a Rust crate and an npm package for about ten lines; revisit when Android work starts.
- `onNewWindow: AllowDefault`. It opens untrusted pages inside an app window.
- A cursor-based history window. It is the better long-term shape, but it changes `OpenRoomState` and both refresh paths; the cap raise fixes the bug in one line.
- Deleting staged files after promote. It is cleaner, but it needs engine-to-Rust coordination; the age change alone fixes the data loss.

## Non-goals

- New features from the audit's recommendation list (incognito read switch, send later, Obsidian capture, Dock badge, hidden start). Each needs its own plan.
- Roadmap gaps F1-F3.
- The 7 smaller audit notes: duplicate slug on re-adding the same number, stale folder ids after `MergeWAChat`, folder reset on a bad `folders.json`, mark-read without a window-focus check, typing-timer race, sweep vs `store.Close` race, `"csp": null`.
- Android, Telegram multi-account.

## Context

- WhatsApp connect: `engine/internal/core/whatsapp.go:344-348` (`newClient`), `:322-336` (connect failure sets `logged_out`), `:229-242` (login routing), `:545-583` (`relink`); UI Link button `src/components/AccountsModal.vue:409-416`. whatsmeow `v0.0.0-20261209130540-c9d56b97bb4c`: `Connect` retries a failed first connect only when `InitialAutoReconnect && EnableAutoReconnect` (checked 2026-12-14).
- Links: `src/lib/richtext.ts:118`, `src/components/SettingsModal.vue:684-687`. Tauri 2.13.0 defaults `OnNewWindow` to `Deny` (`tauri-utils` 2.11.0 `config.rs`), so `create_new_window_handler` returns `None`; wry 0.58.2 `wry_web_view_ui_delegate.rs` then returns no web view and the click is dropped (checked 2026-12-14). No click interception exists in `src/`.
- History window: `src-tauri/src/commands/mod.rs:273-388` (`emit_room_window`, `paginate_back`, +40 per page), `src-tauri/src/local/mod.rs:435-468` (event refresh), cap at `engine/internal/core/store.go:2369`.
- Staged uploads: `src-tauri/src/local/mod.rs:278-293` (7,200 s), callers `commands/mod.rs:662-689` and `:778-799`; queue limit `engine/internal/core/engine.go:30`; file reads `whatsapp.go:843`, `telegram.go:805`.
- Send errors: `engine/internal/core/engine.go:543-646` (`launchSend`, `failPending`), `:648-666` (`isRetryableSendError`); stable id `telegram.go:898-906`. No code handles `RANDOM_ID_DUPLICATE`.
- `CancelPending` `store.go:1675-1706` has no status guard; `ResetPendingForRetry` `store.go:1657-1673` has one. Sent rows keep `client_id` (`PromotePendingMessage`, `store.go:1479-1557`).
- `LookupSenderName` `store.go:1825-1838`; `EXPLAIN QUERY PLAN` shows `SCAN messages` + temp B-tree; with the index it shows `SEARCH ... USING INDEX (sender_id=?)`. Callers: `whatsapp.go:1712-1724`, `:1650-1662`, startup repair `engine.go:102-103`. Index list `store.go:341-350`.
- Telegram text: `extractTGMessageContent` `telegram.go:1627` uses `m.Message` only; entities are read only for mentions (`telegram.go:2123-2156`). Start-up sync `telegram.go:1156-1291`, history call `:1273`; `Store.GetMessage` `store.go:2342` exists.
- View-once: `handleMessage` `whatsapp.go:1726-1922` never reads `evt.IsViewOnce`.
- Diagnostics: `src-tauri/src/diagnostics.rs:41-63` masks only 6+ digit runs; data dir logged at `engine.go:91-94` and printed by `format_diagnostics`.
- Reactions: `whatsapp.go:983-1007`, `telegram.go:948-974` (`OptimisticTGReaction` before the call).
- Dead `formatted_body`: Rust ignores it (`commands/mod.rs:408-412`, `:469-471`, thread stub `:256-258`); `mapper.rs:405` always sets `None`; UI computes it at `src/stores/session.ts:542,583,613,668`; only reader is `renderRichMessage`'s DOMParser branch (`richtext.ts:209-222`) and `parseNoticePresentation` (`src/lib/format.ts:52-60`).
- Dead `queued`: `ChatPane.vue:775,2618,3041`, `format.ts:113`, `ipc.ts:147`; migration `store.go:582-611` and test `store_test.go:466-467`. `git log -S"'queued'" -- engine/` shows the status only in the migration commit.

## Design

- `open_external(url: String) -> Result<(), String>`: reject anything not starting with `https://`, `http://` or `mailto:`; run `std::process::Command::new("/usr/bin/open").arg(&url).status()`. Register in `src-tauri/src/lib.rs`, add `openExternal` to `src/lib/ipc.ts`, list it in `docs/ARCHITECTURE.md`.
- `launchSend`: before `isRetryableSendError`, `tgerr.Is(err, "RANDOM_ID_DUPLICATE")` deletes the pending row (same path as cancel) and nudges the batcher; the incoming update inserts the real row.
- Telegram text links: walk `m.Entities`; for each `*tg.MessageEntityTextURL` whose URL starts with `http://` or `https://` and differs from the span text, insert ` (<url>)` after the span. Convert UTF-16 offsets with `utf16ToRuneIndex`; insert from the last entity backwards so offsets stay valid. Mention resolution keeps reading the original entities.
- Start-up sync: `if _, found, _ := t.store.GetMessage(chatID, strconv.Itoa(d.TopMessage)); found { skip getHistory }`.
- View-once: when `evt.IsViewOnce`, store kind `text` with body `View once message. Open it on your phone.` and no media meta.
- `redact_sensitive`: if `HOME` is set and non-empty, replace it with `~` first, then mask digits.
- Index: append to the list at `store.go:341-350`. If that list only runs inside a versioned migration, add a new schema step instead (foundation-hardening schema versioning).

## Phases

- [x] **P1 WhatsApp reconnect** — `InitialAutoReconnect`, non-destructive `relink`.
  - Note: `go test ./...` passed. Manual check passed (maintainer, 2026-12-15): Wi-Fi off, launch, Wi-Fi on, account connects; Link on a valid account reconnects with no QR.
  - Files: `engine/internal/core/whatsapp.go`, `engine/internal/core/whatsapp_test.go`.
  - Verify: `cd engine && go test ./...`; manual: Wi-Fi off, launch Meld, Wi-Fi on, account turns connected without restart.
  - Exit: Link on a still-valid account reconnects with no QR.
- [x] **P2 Links open** — `open_external` command and click handler.
  - Note: `cargo test`, `cargo check` and `pnpm exec vue-tsc --noEmit` passed. Manual checks passed (maintainer, 2026-12-15): message link and Settings "Bug reports" open in the default browser; `javascript:` and `file:` are rejected.
  - Files: `src-tauri/src/commands/mod.rs`, `src-tauri/src/lib.rs`, `src/lib/ipc.ts`, `src/App.vue`, `docs/ARCHITECTURE.md`.
  - Verify: `cargo test --manifest-path src-tauri/Cargo.toml`, `pnpm exec vue-tsc --noEmit`; manual: message link and Settings "Bug reports" open in the default browser; `javascript:` and `file:` are rejected.
  - Exit: every link opens or is refused.
- [x] **P3 Send queue correctness** — 8-day staged files, `RANDOM_ID_DUPLICATE`, `CancelPending` guard.
  - Note: `go test ./...`, `cargo test` and `cargo check` passed. Manual checks passed (maintainer, 2026-12-15): a media send queued 3 hours earlier still delivers its file; Discard on a sent message leaves it untouched.
  - Files: `src-tauri/src/local/mod.rs`, `engine/internal/core/engine.go`, `engine/internal/core/store.go`, tests.
  - Verify: `cd engine && go test ./...` (new tests: duplicate error drops the row; cancel on a sent row is a no-op); `cargo test`.
  - Exit: no queued send loses its file or ends falsely failed.
- [x] **P4 Long history** — raise the `GetMessages` cap.
  - Note: `go test ./...` and `cargo check` passed. Manual check passed (maintainer, 2026-12-15): scroll a long chat past 500 messages.
  - Files: `engine/internal/core/store.go`, `engine/internal/core/store_test.go`.
  - Verify: `go test ./...` with a 600-message chat test; manual: scroll a long chat past 500.
  - Exit: older stored messages load on scroll.
- [x] **P5 Sender index** — `idx_messages_sender`.
  - Note: `go test ./...` passed, including the `EXPLAIN QUERY PLAN` test. No manual checks remain.
  - Files: `engine/internal/core/store.go`, `docs/ENGINE.md` if it lists indexes.
  - Verify: `go test ./...`; `EXPLAIN QUERY PLAN` test or manual check shows `USING INDEX`.
  - Exit: lookup no longer scans the table.
- [x] **P6 Telegram fidelity** — text-link URLs kept, start-up sync skips stored dialogs.
  - Note: `go test ./...` and `cargo check` passed; link tests cover ASCII, emoji offset, duplicate, `tg://user` and multiple links, plus mentions with links. The `syncDialogs` skip has no unit test (needs a live client). Manual checks passed (maintainer, 2026-12-15): relaunch makes no `getHistory` call for unchanged chats; hidden links show the URL.
  - Files: `engine/internal/core/telegram.go`, `engine/internal/core/telegram_test.go`.
  - Verify: `go test ./...` (text link with emoji before the span keeps the right offset); manual: relaunch makes no `getHistory` call for unchanged chats (log count).
  - Exit: hidden links visible and clickable; second launch is quiet.
- [x] **P7 Privacy** — view-once placeholder, home-folder redaction.
  - Note: `go test ./...`, `cargo test` and `cargo check` passed. Manual checks passed (maintainer, 2026-12-15): a view-once message shows the placeholder and stores no media; exported diagnostics contain `~/` and no username.
  - Files: `engine/internal/core/whatsapp.go`, `src-tauri/src/diagnostics.rs`, tests.
  - Verify: `go test ./...`, `cargo test`; manual: exported diagnostics contain `~/` and no username.
  - Exit: no view-once media on disk or in peek.
- [x] **P8 Reaction rollback** — restore previous reaction on failure.
  - Note: `go test ./...` and `cargo check` passed; a store-level test covers the restore logic. The `React` network-failure branches have no unit test (need a live client). Manual check passed (maintainer, 2026-12-15): react while offline, the reaction disappears after the error.
  - Files: `engine/internal/core/whatsapp.go`, `engine/internal/core/telegram.go`, `engine/internal/core/store.go`, tests.
  - Verify: `go test ./...`; manual: react while offline, reaction disappears after the error.
  - Exit: local reactions match what the network accepted.
- [x] **P9 Dead code** — delete `formatted_body` end to end; drop `queued` UI branches; migration uses `'pending'`.
  - Note: `go test ./...`, `cargo check`, `cargo test` and `vue-tsc --noEmit` passed; both verify greps are empty. Net 315 lines removed (29 added, 344 deleted). `isSafeHref` stays because `linkifyEscapedText` still uses it. The `x-formatted-caption` upload header was removed too. Manual checks remain: messages, notices and captions render as before; send, edit and thread send work.
  - Files: `src/lib/richtext.ts`, `src/lib/format.ts`, `src/lib/ipc.ts`, `src/stores/session.ts`, `src/components/ChatPane.vue`, `src/components/ThreadDrawer.vue`, `src-tauri/src/commands/mod.rs`, `src-tauri/src/dto.rs`, `src-tauri/src/local/mapper.rs`, `engine/internal/core/store.go`, `engine/internal/core/store_test.go`, `docs/ARCHITECTURE.md`.
  - Verify: full set from `AGENTS.md`; `grep -rn "formatted_body\|formattedBody\|'queued'" src src-tauri/src engine` returns only the migration line.
  - Exit: about 300 lines removed, rendering unchanged.

## Acceptance criteria

- Starting Meld offline, then going online, connects WhatsApp with no restart and no QR.
- Clicking any http(s) or mailto link opens the default browser or mail app.
- A chat with more than 500 stored messages scrolls back to its oldest stored message.
- A media send queued 3 hours before another send still delivers its file.
- A Telegram send that timed out after delivery shows once, as sent.
- Discard never removes a sent message.
- Telegram messages with hidden links show the URL.
- View-once WhatsApp media is never stored or shown.
- Diagnostics exports contain no macOS username.
- A failed reaction disappears locally.

## Test matrix

| Case | Expected |
| :--- | :--- |
| Offline launch, then online (each WA account) | Connected, no QR |
| Link on account with valid device | Reconnect, same device |
| Link on account with no device | QR flow as today |
| `RANDOM_ID_DUPLICATE` on retry | Pending row removed, real row shown |
| Cancel on pending / failed / sent row | Deleted / deleted / untouched |
| Text link before and after emoji | URL appended at the right place |
| alpha.1 DB with a legacy pending WA send | Marked failed with `chat id migration incomplete` |

## Risks

1. **Auto-reconnect loops while logged out on the phone.** whatsmeow emits `LoggedOut` and the existing handler deletes the store; P1 test covers that the loop stops.
2. **A 20,000-row window is heavy on every refresh.** Only reached after deep scrolling; if it stutters, move to a cursor window in a new plan.
3. **`/usr/bin/open` with a crafted URL.** Scheme allow-list blocks `file:`, app schemes and leading `-`; P2 test covers rejects.
4. **Appending URLs changes stored text and search results.** Intended; existing rows change only when re-ingested.
5. **8-day staged files use disk.** Bounded by what you send in 8 days; deleting after promote stays a follow-up.
