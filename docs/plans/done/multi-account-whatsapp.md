# WhatsApp multi-account

Status: done · Opened 2026-12-14 · Closed 2026-12-15 · Phase 2 (maintainer override 2026-12-14) · W1-W5 landed, manual verification passed
Roadmap: [Phase 2 power tools](../../ROADMAP.md); override granted while R1 (macOS alpha) stays open.

## Goal

Let Meld hold two (or more) WhatsApp numbers at once, each as an independent linked device, in one merged inbox. A second number links through its own QR flow in the accounts UI; sends from a room always use that room's account. Telegram stays single-account.

## Decisions

| Decision | Choice |
| :--- | :--- |
| Chat list | One merged list, per-number filter pills (All / number 1 / number 2), account badge on every room |
| Unlink | Keep local history; account row and slug survive so a re-link resumes the same rooms |
| Sequencing | After the macOS alpha; does not block the remaining Phase 1 gaps |
| Labels | Auto label `WhatsApp · <phone>` for the first cut; editable labels deferred |
| Account key | Local slug (`wa1`, `wa2`, …), not the phone number, so ids survive a number change |
| Send identity | Derived from the chat id; no global "active account" |
| Storage | One `whatsapp.db` container, one client per device; one `meld.db` with account-scoped ids |

## Non-goals

- Telegram multi-account.
- WhatsApp account switching inside Meld (WhatsApp itself does not support it on linked devices).
- More than the four linked-device slots WhatsApp allows per number.
- Moving folders, labels, or pins between accounts.

## What WhatsApp allows

Checked against the WhatsApp blog (2026-06-01) and Help Center pages read 2026-12-04/09.

| Fact | Detail |
| :--- | :--- |
| Accounts per phone | Two, via Settings → Add account. Each needs its own number. |
| Account switcher on linked devices | Not available. WhatsApp Web/Desktop show the account they were linked to. |
| Linked devices per account | Up to four. Meld is one. |
| Primary phone requirement | Open WhatsApp periodically or linked devices are disconnected (Help Center currently states 14 days). |
| Secondary account + linked device | Allowed; the companion device is linked to that account like any other. |
| Business app | Cannot switch accounts; the same number cannot run in Messenger and Business at once. |
| Unofficial clients | Linking an account to an unofficial app can get it temporarily or permanently banned. Applies to the second number too. |

Consequence: one QR scan cannot enroll two numbers. The user adds the second number in the official app, then links Meld to it separately.

## Current state (before W2)

- `engine/internal/core/whatsapp.go`: one `sqlstore.Container`, `GetFirstDevice()`, one `whatsmeow.Client`, one QR channel, one state/jid.
- `engine/internal/core/store.go`: `accounts` is `network TEXT PRIMARY KEY`, so WhatsApp has one row. Chats, messages, reactions, and FTS are keyed by `wa:<jid>` with no account dimension.
- The `accounts` query returns one WhatsApp entry; Rust `EngineAccount` and the UI treat WhatsApp as one connection (`wa_state`, one QR in `AccountsModal.vue`).
- Media and avatar caches hash the chat id, so account-scoped ids isolate them for free.
- Search is one FTS table over all chats; merging accounts needs no query change.
- Custom folders store room ids in `folders.json`, so the id migration must remap them.

## Feasibility in whatsmeow

Confirmed against the pinned `v0.0.0-20261209130540-c9d56b97bb4c` docs:

- `Container.GetAllDevices(ctx)` returns every paired device; the documented multi-account pattern is one `whatsmeow.NewClient(device)` per device, each connected independently.
- `Container.NewDevice()` returns an unpersisted device for a new QR pairing. `GetQRChannel` rejects a device that already has an ID, so a second pairing must use a fresh device.
- Each device carries its own session, keys, push name, and history-sync state in the shared DB. No global client state prevents two clients in one process.
- `Client.Logout(ctx)` deletes that device server-side and marks the local device deleted; other devices in the container are untouched.
- Event handlers attach per client, so every event can be tagged with its account.

No schema fork, no second process, no second `whatsapp.db`.

## Design

### Identity

```sql
CREATE TABLE IF NOT EXISTS wa_accounts (
  slug TEXT PRIMARY KEY,          -- wa1, wa2, ...
  jid TEXT NOT NULL DEFAULT '',   -- 1555...@s.whatsapp.net, empty until paired
  label TEXT NOT NULL DEFAULT '',
  push_name TEXT NOT NULL DEFAULT '',
  created_ts INTEGER NOT NULL DEFAULT 0
);
```

- `wa1` is created by migration from the existing `accounts` row. Its current `id` (when present) becomes `jid`. Logout keeps the row, so history and slug survive a re-link.
- Adding an account reserves the next slug before pairing, then fills `jid` when the QR flow completes.
- WhatsApp chat ids become `wa:<slug>:<jid>` for every account, including `wa1`. Telegram keeps `tg:user|chat|channel:<id>`.
- `ParseChatID` returns `WAAccount`; `FormatWAChatID(slug, jid)` builds ids. The router picks the client from `WAAccount`, so send/react/edit/media/members/typing follow the chat automatically.
- `accounts` becomes `PRIMARY KEY (network, account)` with Telegram using `account = ''`.
- `Chat` DTO gains `account` and `account_label`.

Rejected: keep unscoped `wa:<jid>` for the first account and scope only additional ones. No migration, but history splits whenever the first account is unlinked and re-linked as a secondary slot, and two id formats leak into every layer.

### Migration

- Add `wa_accounts`; move the existing WhatsApp account to `wa1`.
- In one transaction with foreign keys deferred: update `chats.id`, `messages.chat_id`, `reactions.chat_id`, and `messages_fts.chat_id`.
- Remap WhatsApp room ids in `folders.json` on load; accept legacy ids in `NormalizeLegacyChatID` so stale UI state cannot crash a query.
- Update `SetAccount`/`ListAccounts` for `(network, account)`.
- Pending sends hold chat ids in `send_payload`; drop or rewrite stale pending rows as part of the migration.

### Engine surface

| Kind | Value |
| :--- | :--- |
| Command | `wa_login{account?}`: absent adds a new device and starts QR; a slug re-links that account |
| Command | `wa_logout{account}`: logs out and deletes that device only |
| Event | `wa_qr{account, code}` |
| Event | `wa_state{account, state, jid}` |
| Query | `accounts` returns `[{network, account, state, id, name}]` |
| Routing | `ParsedChatID.WAAccount` selects the client; unknown slug returns a clear error |

### UI

- `AccountsModal.vue`: WhatsApp section lists each number with state, label, and unlink; "Add account" starts a second QR flow; one QR panel per pairing.
- `RoomList.vue`: per-account filter pill and badge; counts per filter.
- `session.ts`: replace the single `wa_state` with a per-account map; notifications include the account label.
- Composer shows the account label so a merged inbox cannot silently send from the wrong number.

## Phases

- [x] **W1 Spike, two real numbers** — `GetAllDevices` + one client each on a scratch branch; tag events with the account.
  - Verify: simultaneous receive on both, history sync on the second link, send from each, media download, restart reconnects both, logout of one leaves the other connected.
  - Exit: written note of whatsmeow surprises (per-account LID mapping, push names, rate limits) before touching the store.
  - Surprises: no whatsmeow surprises were recorded during the spike.
  - Note: harness at `engine/cmd/waspike` (`-pair`, then the plain run; `logout <jid>` on stdin). The two-number manual run passed (maintainer, 2026-12-15).
- [x] **W2 Store and ids** — `wa_accounts`, id migration, folder remap, legacy normalization, account-aware store APIs.
  - Verify: `cd engine && go test ./...`; a copy of a current alpha DB opens with chats and history intact.
  - Note: automated checks pass; the alpha-DB copy check is still manual. `folders.json` is owned by Rust, not the engine, so its remap moved to W4. Chat account fields are filled in `ListChats`/`GetChat`; the rooms query is `chats`.
- [x] **W3 Multi-client manager** — `waManager` holds a client per slug; per-account startup, login/logout, QR, caches; account-tagged ingest.
  - Verify: Go tests for routing and scoping; manual two-number run in the CLI.
  - Note: routing, startup matching/adoption, re-link and state isolation are covered by Go tests; the two-number CLI run is still manual. Startup prefers `GetAllDevices` over `GetDevice` because the latter matches the AD JID while `wa_accounts.jid` is non-AD.
- [x] **W4 Rust and UI** — account fields through DTOs and events; accounts modal, filter pills, badges, notification labels.
  - Verify: both numbers linked, merged list correct, filters correct, each room sends with its own identity, unlink works per account.
  - Note: code landed; `cargo check`, `cargo test`, and `vue-tsc --noEmit` pass. Every two-number check in Verify passed manually (maintainer, 2026-12-15). Folders remap now lives in Rust `load_folders`. The engine's account-less `wa_login` reserves a new slug; the per-account Link button re-links an existing one.
- [x] **W5 Docs and hand-off** — `ENGINE.md`, `ARCHITECTURE.md`, `BLUEPRINT.md` Phase 2 checkbox, `ROADMAP.md` status; move this file to `docs/plans/done/` once every criterion passes.
  - Verify: full `AGENTS.md` set: `go test ./...`, `cargo check`, `vue-tsc --noEmit`, `git status`/`git diff`, secret grep.
  - Note: docs updated and the full set passes. W1 and W4 manual checks passed on 2026-12-15, so the plan moved to `done/`.

Sizing: roughly 5-6 focused days; W1 is the go/no-go checkpoint.

## Acceptance criteria

- Second number links from the accounts modal with its own QR, without touching the first session.
- Both numbers show in one list; the WhatsApp filter offers All / each number, and every room is identifiable by its account badge.
- Sending, replying, reacting, editing, deleting, and media from a room use that room's account.
- The same contact or group on both numbers appears twice, with separate history.
- Restart reconnects every linked account; unlink of one account leaves the others running.
- Unlinking keeps history; re-linking the same number resumes its rooms.
- Search returns hits across accounts with the account label.
- Migration from a current alpha DB preserves chats, messages, and custom folders.

## Verification status (2026-12-14)

Automated and passing: `cd engine && go test ./...`, `go vet ./...`, `go test -race ./internal/core/`, `cargo check`, `cargo test --manifest-path src-tauri/Cargo.toml`, `pnpm exec vue-tsc --noEmit`, secret/path grep.

Covered by tests: legacy id migration across chats, messages, reactions, FTS and send payloads, including reopen idempotency; id round-trip and legacy normalization; per-slug routing with a clear unknown-account error; account state isolation in memory and in the store; account-less `wa_login` reserving a new slug; Telegram routing unchanged.

Manual checks passed (maintainer, 2026-12-15), needing two real numbers:
- W1 spike checks: simultaneous receive, history sync on the second link, send and media from each, restart reconnect, logout of one leaving the other connected.
- W4 UI checks: second number links without touching the first session, merged list and per-number filters, badges and composer label, per-account send identity, unlink isolation, re-link resume, search labels with both accounts.
- Opening a copy of a current alpha `meld.db`.

## Test matrix

| Case | Expected |
| :--- | :--- |
| Same contact on both numbers | Two rooms, separate history, correct sender identity |
| Same group on both numbers | Two rooms, no message bleed |
| Search across accounts | Hits from both, account label visible |
| Pin/mute/archive | Per room, survives restart |
| Media/avatar caches | No collisions, correct file per account |
| Restart with both linked | Both reconnect without re-pairing |
| Unlink account 2 | Account 1 unaffected; account 2 history remains readable |
| Re-link the same number | Reuses its slug and history |
| Migration from current alpha DB | All chats, messages, folders preserved |
| QR for second number | Only the new slot changes state |

## Risks

1. **Doubled ban exposure.** Two numbers run through an unofficial linked device; the alpha disclaimer must say so.
2. **Primary phone dependency.** Past the linked-device window the account drops until the phone reconnects; show which account is stale, not a generic error.
3. **Wrong-identity sends.** Badges and the composer label are safety features, not decoration.
4. **One-way migration.** Older alpha builds cannot read the scoped DB; release notes must say so.
5. **Folder remap.** A missed remap silently empties custom folders.
6. **Scope.** This is a Phase 2 override; do not let it ride along with alpha release work.
