# Quiet chat peek

Status: done · Opened 2026-12-14 · Closed 2026-12-15 · Phase 2 (maintainer override granted 2026-12-14) · P1-P2 landed, manual receipt checks passed
Roadmap: [Phase 2 power tools](../../ROADMAP.md); override granted while R1 (macOS alpha) stays open.

## Goal

Option+click a chat in the room list to read its recent messages in a floating, read-only preview without sending a read receipt, clearing the unread badge, or changing `last_read_*`. It mirrors Telegram Desktop's Alt+click chat preview on both WhatsApp and Telegram.

## Decisions

| Decision | Choice |
| :--- | :--- |
| Trigger | Option+click (Alt+click) on a room row; a "Preview without reading" context-menu item gives a non-modifier path |
| Placement | Floating card on the right edge of the room list; the current chat stays visible; click outside or Escape closes |
| Data | New read-only `peek_room(room_id, limit)` IPC command; it never calls `mark_read` and never touches `OpenRoomState` |
| Scope | Last 20 stored messages, snapshot on open; no pagination, send, typing, reactions, or lightbox |
| Media | Static thumbnails only; no playback, no full-resolution download in the first cut |
| Interaction | Read-only; an explicit "Open chat" button is the only path that clears unread and sends receipts |

Rejected: reusing `open_room` with a `peek` flag. `open_room` replaces `OpenRoomState`, which `paginate_back` and `mark_read` depend on; a browser-side flag cannot guarantee no read. Also rejected: embedding the full `ChatPane` in a modal; it exposes compose, typing, and every read path.

## Non-goals

- Mobile long-press preview (no Option key on touch; separate gesture design).
- Live updates, pagination, search, reactions, or link clicks inside the card.
- Marking a chat unread after a normal open.
- View-once and self-destructing media (not supported in Meld today; must be excluded if added).
- Suppressing receipts sent by the user's phone or other linked devices.

## Context

- Current read paths:
  - `src/stores/session.ts:402-406` opens a room then calls `markRead`.
  - `src/components/ChatPane.vue:300-324` emits `mark-read` when the open room is pinned to the bottom, visible, and a remote message arrives; `src/App.vue:292` routes it to `markRoomRead`.
  - `src-tauri/src/commands/mod.rs:724-757` sends `mark_read` for the latest id from `OpenRoomState` or the chat row.
- `src-tauri/src/commands/mod.rs:136-170` (`open_room`) mutates `OpenRoomState`; `:255-268` (`paginate_back`) requires that state to match the open room. A preview must not call `open_room`.
- Engine sends receipts in exactly two places: `engine/internal/core/whatsapp.go:752-810` (`cli.MarkRead`) and `engine/internal/core/telegram.go:1036-1073` (`MessagesReadHistory` / `ChannelsReadHistory`). No other call sites exist.
- Research (pinned versions from `docs/RESEARCH.md`, checked 2026-12-14):
  - whatsmeow `v0.0.0-20261209130540-c9d56b97bb4c`: `Client.MarkRead` builds and sends the `receipt` node; read receipts are opt-in. `Download` is a CDN fetch with no stanza. `ReceiptTypePlayed` is only sent when explicitly passed; Meld only reads it (`whatsapp.go:1723`).
  - gotd/td `v0.179.0`: Telegram marks history read only through `messages.readHistory` / `channels.readHistory`; `messages.getHistory` and file downloads do not. `messages.readMessageContents` is the separate "voice/video watched" receipt; Meld never calls it.
  - Telegram Desktop shipped Alt+click chat preview in 5.0.5 beta (2024-05-28) and stable 5.1 (2024-05-31); its shortcut sheet still lists "Quick preview of a chat — Click a chat in the list with Alt held" (checked 2026-10-06).
- Consequence: no engine, schema, or migration change. Feasibility is confirmed on both networks.

## Design

### Backend

`src-tauri/src/commands/mod.rs` adds:

```rust
#[tauri::command]
pub async fn peek_room(room_id: String, limit: Option<u16>) -> Result<Vec<TimelineItem>, String> {
    let limit = usize::from(limit.unwrap_or(20)).max(1);
    let msgs = query_room_messages(&room_id, None, limit).await?;
    Ok(msgs.into_iter().map(map_message).collect())
}
```

Register it in `src-tauri/src/lib.rs`; add `peekRoom(roomId, limit?)` to `src/lib/ipc.ts` and `peek_room` to the IPC list in `docs/ARCHITECTURE.md`.

### UI

- `src/components/RoomPeek.vue` (new): props `room: RoomSummary`; loads `peekRoom` on mount and room change; header (avatar, name, network badge, unread count); scrollable message list; footer with "This preview won't mark the chat read", "Open chat", and "Esc". Use `reka-ui` `DialogRoot`/`DialogContent` with a transparent overlay, matching `MediaLightbox.vue`, so Escape, outside click, and focus restore come from the primitive.
- Message rendering: own/remote rows, sender name for groups, time from `formatTime`; images/stickers use `thumbnail_source` with `loadMediaUrl(..., { mode: "file" })`; video/audio/file/voice show an icon, filename, and size/duration label; no `<video>`/`<audio>` elements, no lightbox.
- `src/components/RoomList.vue`: row gets `@click.exact` → `select-room` and `@click.alt` → `peek-room`; context menu gains "Preview without reading"; emit types updated; `peekedRoomId` prop for a subtle peek ring.
- `src/App.vue`: `peekedRoom` ref; `openPeek(roomId)` ignores the already-selected room; render `<RoomPeek>`; `@open` calls `selectRoom` then closes; no other read path changes.
- No change to `timelineCache`, `selectedRoomId`, `open_room`, `load_history`, or `mark_read`.

## Phases

- [x] **P1 Read-only peek command**
  - Files: `src-tauri/src/commands/mod.rs`, `src-tauri/src/lib.rs`, `src/lib/ipc.ts`, `docs/ARCHITECTURE.md`.
  - Verify: `cargo check --manifest-path src-tauri/Cargo.toml`; `pnpm exec vue-tsc --noEmit`.
  - Exit: `peek_room` returns the same `TimelineItem` shape as `open_room`, compiles, and adds no `open_room` or `mark_read` call.
  - Note: `peek_room` calls `query_room_messages(room_id, None, limit)` and `map_message` only; it never touches `OpenRoomState`, `open_room`, or `mark_read`. `cargo check` and `vue-tsc` pass.

- [x] **P2 Room peek UI and Option+click**
  - Files: `src/components/RoomPeek.vue` (new), `src/components/RoomList.vue`, `src/App.vue`, `src/lib/format.ts` only if a shared helper is needed.
  - Verify: `pnpm exec vue-tsc --noEmit`; `pnpm tauri dev` manual matrix below.
  - Exit: Option+click previews WA and TG rooms; Escape/outside click closes; "Open chat" performs a normal open.
  - Note: `RoomPeek.vue` uses `reka-ui` `DialogRoot` with a transparent overlay (Escape, outside click, focus restore), shows the last 20 stored messages newest-last, thumbnails only, and a fixed footer with "Open chat". Room rows use `@click.exact` and `@click.alt`, the context menu has "Preview without reading", and `peekedRoomId` draws a subtle ring. `openPeek` is a no-op on the selected room. `vue-tsc` passes; the network receipt matrix below is manual.

## Acceptance criteria

- Option+click a WA DM with unread messages: the preview appears, the sidebar badge is unchanged, and the sender's phone still shows the message unread (no blue ticks for it).
- Same for a WA group and a TG DM/group: no read receipt is sent; TG keeps its single check.
- The preview never changes `chats.unread_count`, `chats.last_read_id`, or `chats.last_read_ts` (compare rows before/after in `meld.db`).
- A normal click still marks the chat read on both networks, and `Open chat` from the card does the same.
- Option+click on the already-selected room does nothing.
- Media rows show placeholder/thumbnail content only; no voice/video playback or lightbox opens from the card.
- After peeking room B, scrolling up in the still-open room A continues to paginate (no `OpenRoomState` clobber).

## Verification status (2026-12-14)

Automated and passing: `cargo check --manifest-path src-tauri/Cargo.toml`, `cargo test --manifest-path src-tauri/Cargo.toml`, `pnpm exec vue-tsc --noEmit`, secret/path grep.

Manual checks passed (maintainer, 2026-12-15), needing two live networks:
- WA DM and group: badge and sender read state unchanged after Option+click.
- TG DM/group: single check remains and unread count unchanged.
- Compare `chats.unread_count`, `chats.last_read_id`, and `chats.last_read_ts` in `meld.db` before/after a peek.
- Media rows show thumbnails/placeholders only; peek B while paginating A still loads older messages.
- Offline peek renders stored messages.

## Test matrix

| Case | Expected |
| :--- | :--- |
| WA DM, unread | Badge and sender state unchanged |
| WA group, unread | Badge unchanged, no per-sender read |
| TG DM, unread | Single check remains, unread count unchanged |
| TG group/channel | Unread count unchanged |
| Room with only media | Rows with thumbnails/placeholders, no playback |
| Empty room | Empty state, no error |
| Archived room | Peek works from the archived filter |
| Selected room | Option+click is a no-op |
| Peek B, paginate A | Older messages still load |
| Offline | Peek renders stored messages; no network error |

## Risks

1. **Other devices send receipts.** Meld can only suppress its own; the phone or another linked device may read the same messages. State this in the card footer as "Meld won't mark this chat read", not as an absolute promise.
2. **WhatsApp delivery receipts.** Receiving a message already sends delivery ticks; peek cannot remove them. Expected and distinct from blue read ticks.
3. **Future view-once/TTL media.** If support lands, the peek must exclude or block it; record this in the engine work that adds it.
4. **Missing thumbnails.** Show a typed placeholder; never auto-download full video/voice just to fill the card.
5. **Pagination regression.** Peeking must use `query_room_messages` directly; calling `open_room` would break `paginate_back` for the chat behind it.
