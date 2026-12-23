# Plan: Security Hardening, UX Polish, and Chat Features

Status: `ongoing`

Scope: Implement Wave 3 audit items across three disjoint parallel tracks after a shared IPC prep commit on `main`, followed by a full stale-docs tidy-up.

## Phases

### P0: Shared prep
- Switch `engineCommand` in `src/lib/ipc.ts` to the allowlisted `engine_command` IPC name.
- Add `ChatMediaFilter`, `chatMedia`, and `forwardMessage` bindings in `src/lib/ipc.ts`.

### P1: Security hardening and backend APIs (Track 1)
- Enable strict webview CSP in `src-tauri/tauri.conf.json` (`devCsp: null`).
- Remove `#[tauri::command]` from `src-tauri/src/engine.rs::command_async` and expose allowlisted `commands::engine_command`.
- Enforce canonical `upload_tmp` containment for Go `send_media` and canonical `media`/`avatars` root containment for Rust `query_media_file`.
- Strip leading dots in `sanitize_filename`, fix stale `24 MB` upload error strings to `64 MB`.
- Enforce `0700` dirs and `0600` files for local app data, databases, sessions, folders, and staged uploads.
- Harden `open_external` (case-insensitive scheme, control char rejection, `spawn_blocking`) and redact emails/`@usernames` in `diagnostics.rs`.
- Add `chat_media` query (Go + Rust) and `forward_message` command (Rust).

### P2: Frontend UX fixes and quick wins (Track 2)
- Make `drafts` reactive in `src/stores/session.ts` and clear drafts plus recent emojis on Sign Out.
- Add sidebar `Draft:` preview and `Mark as read` menu action in `src/components/RoomList.vue`.
- Anchor selection formatting toolbar to the input pill and support toggle-off in `src/components/chat/MessageComposer.vue`.
- Add Enter-to-insert first match in `src/components/chat/EmojiPickerPopover.vue`.

### P3: Chat Info drawer, forwarding, and ChatPane polish (Track 3)
- Fix double-click reply on text messages and `Retry now` hover contrast in `src/components/chat/MessageRow.vue`.
- Add `ChatInfoDrawer.vue` (Media, Files, Links, Members tabs) and wire header triggers in `src/components/chat/ChatHeader.vue`.
- Add `ForwardModal.vue` (cross-network forwarding) and menu triggers in `src/components/chat/MessageRow.vue`.
- Hide duplicate search banner while `InChatSearchBar` is open and wire bottom FAB to `jump-to-latest` when `searchActive`.
- Lazy-load `SettingsModal`, `SearchModal`, `RoomPeek`, `MediaLightbox`, `ChatInfoDrawer`, and `ForwardModal` via `defineAsyncComponent`.

### P4: Stale docs tidy-up
- Sync `docs/ARCHITECTURE.md`, `docs/ENGINE.md`, `docs/RESEARCH.md`, `docs/RELEASING.md`, `DESIGN.md`, `README.md`, `SECURITY.md`, `BLUEPRINT.md`, `CHANGELOG.md`, `AGENTS.md`, and `docs/ROADMAP.md` with the current codebase.

## Automated exit checks (passed 2026-12-23)
- [x] `pnpm test` (4 files, 19 tests passed)
- [x] `pnpm exec vue-tsc --noEmit && pnpm build` (lazy-loaded modal and drawer chunks split)
- [x] `cd engine && go test -race ./... && go vet ./... && test -z "$(gofmt -l .)"`
- [x] `cargo check --manifest-path src-tauri/Cargo.toml && cargo test --manifest-path src-tauri/Cargo.toml`
- [x] Secret/path grep, em-dash grep, and code comment check across all modified/added files

## Manual GUI checks remaining
- Verify production build loads cleanly under the strict CSP in `pnpm tauri build` (images, avatars, video, audio, IPC, inline styles).
- Verify `Draft:` indicator updates live and clears on Sign Out.
- Verify `Mark as read` clears unread counts from the sidebar row menu without switching chats.
- Verify `ChatInfoDrawer` Media/Files/Links/Members tabs and `ForwardModal` cross-network forwarding on live WhatsApp and Telegram chats.
- Verify double-click reply on text bubbles, `Retry now` hover contrast, and formatting bar positioning with banners visible.
