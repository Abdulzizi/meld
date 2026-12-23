# Meld: Roadmap & Batched Execution Plan

Work is organized into packages sized for **one clean commit / one session**. Check boxes as packages land; this file is the single source of execution status. After every milestone gate: **STOP, report results, wait for go-ahead.** The plan → execution workflow, status vocabulary, and plan template live in [plans/README.md](./plans/README.md).

Rules for every package: minimal surgical diff · no code comments · Conventional Commits, no AI attribution · secret/path grep before commit (AGENTS.md) · verify exit check before checking the box. Multi-session work needs a plan in `plans/ongoing/` before the first commit.

## Current status (verified 2026-12-23)

- **On-device engine shipped** (Batch 7, E0-E4): WhatsApp QR + Telegram QR/phone/code/2FA linking, merged chat list, history, text/replies/reactions/edits/deletes, mentions, media, voice notes, FTS5 search, categories, and session restore. **Gate E passed 2026-12-11.**
- **Alpha usability & repo polish:** active; plan: [alpha-usability-and-repo-polish.md](./plans/ongoing/alpha-usability-and-repo-polish.md).
- **UI/UX polish & ChatPane refactor:** active; plan: [ui-ux-polish-and-refactor.md](./plans/ongoing/ui-ux-polish-and-refactor.md).
- **Security hardening, UX polish & chat features:** active; plan: [security-ux-and-chat-features.md](./plans/ongoing/security-ux-and-chat-features.md).
- **Remaining Phase 1 gaps:**
  - Slide-over threads: not implemented; the dead stubs and drawer were removed.
  - Telegram broadcast-channel opt-in: not implemented; broadcast channels are always skipped and the dead stubs and Channels tab were removed.
- **macOS alpha release:** shipped. `v0.1.0-alpha.1` (2026-12-14), `v0.1.0-alpha.2` (2026-12-15), and `v0.1.0-alpha.3` (2026-12-17) are tagged. `v0.1.0-alpha.3` added local chat/message/media purge on account unlink (`da1ed4a`).
- **Android:** deferred past the macOS alpha (needs a foreground service for background receive). The generated scaffold was removed from the repo and is regenerable with `tauri android init`.
- **Multi-account WhatsApp:** done (2026-12-15); implemented in the engine, Rust, and UI (W1-W5); two-number and alpha-DB copy manual checks passed; plan: [multi-account-whatsapp.md](./plans/done/multi-account-whatsapp.md).
- **Foundation hardening:** done (2026-12-14); versioned schema with backups, 2 GiB media cap with Clear cache, offline send queue with stable network ids, rotating logs + diagnostics export, blocking startup-error screen, anchored search jump, hidden dead thread/channel UI; manual alpha-DB, data-path, oversized-media, offline, diagnostics-export, forced bad-database start, search-jump, and visual checks passed 2026-12-15; plan: [foundation-hardening.md](./plans/done/foundation-hardening.md).
- **Menu-bar lifecycle:** done (2026-12-15); tray icon, close-to-tray, and launch at login landed; manual tray/login-item checks passed; plan: [menu-bar-lifecycle.md](./plans/done/menu-bar-lifecycle.md).
- **Quiet chat peek (incognito read):** done (2026-12-15) under the Phase 2 override granted 2026-12-14; `peek_room` and the Option+click card landed, live receipt checks passed; plan: [chat-peek.md](./plans/done/chat-peek.md).
- **Audit fixes:** done (2026-12-14); WhatsApp reconnects after an offline start, links open in the browser, history scrolls past 500 messages, queued sends keep their files and state, Telegram text links kept, view-once media and the home folder hidden, failed reactions roll back, dead `formatted_body`/`queued` code removed; manual offline, link, scroll, queued-media, Discard-on-sent, relaunch `getHistory`, hidden-link, view-once and diagnostics checks passed 2026-12-15; plan: [audit-fixes.md](./plans/done/audit-fixes.md).
- **Phase 2** stays deferred except for approved plans (see the end of this file).

## Batch 4: 2-pane UI + power tools

- [x] **4.1 Shell: 2-pane + badges + filter pills**
  - Files: `src/App.vue`, `src/components/RoomList.vue`, badge logic.
  - Done when: Telegram/Apple-Messages-feel 2-pane layout; correct network badges; All/Unread/WA/TG pills filter correctly.
- [x] **4.2 Virtualized timeline + thread drawer shell**
  - Files: `src/components/ChatPane.vue`, `ThreadDrawer.vue`, `@tanstack/vue-virtual` timeline, `paginate_back` wiring.
  - Done when: smooth scroll on a 90-day room; backfill pagination loads older pages; thread drawer opens.
  - Note: thread *data* is not wired yet (see Current status).
- [x] **4.3 Custom folders**
  - Files: folder pills + management UI, `get_folders`/`save_folders`, `folders.json`.
  - Done when: folders created/edited persist locally and filter chats.
- [x] **4.4 Universal search**
  - Files: `src/components/SearchModal.vue`, `search_messages` command (SQLite FTS5).
  - Done when: one query returns hits across WA/TG rooms; selecting a hit opens the message context.
- [x] **4.5 Mute / archive / categories**
  - Files: `SettingsModal.vue`, per-room pin/mute/archive controls.
  - Done when: muting stops notifications, archived chats leave the main list, categories persist.
  - Note: TG broadcast channels stay hidden with no opt-in yet.

**GATE M4:** covered by Gate E (2026-12-11).

## Batch 5: rich chat & media parity

- [x] **5.1 Quote-replies, edit/delete, reactions** (done 2026-12-11)
  - Files: composer + timeline item actions, `send_reaction`, `edit_message`, `delete_message`.
  - Done when: each action round-trips across WA/TG and renders correctly.
- [x] **5.2 Media: upload + lazy download** (done 2026-12-11)
  - Files: `MediaMessage.vue`, `MediaLightbox.vue`, `fetch_media`/`send_media`, on-demand media cache.
  - Done when: send and view images/videos/files; received media downloads only when viewed.
- [x] **5.3 Voice notes** (done 2026-12-11)
  - Files: `tauri-plugin-audio-recorder` wiring, `Info.plist` + macOS entitlement, Rust WAV → OGG/Opus transcode, playback UI.
  - Done when: record → send → play a voice note on macOS; received WA/TG voice notes play.
- [x] **5.4 Receipts, typing, offline queue UX** (done 2026-12-11)
  - Files: receipt/typing indicators, queued/sending/failed chips, `retry_send`/`cancel_send`.
  - Done when: read receipts + typing visible; failed/queued sends offer retry.
- [x] **5.5 Mentions** (done 2026-12-14)
  - Files: engine mention resolution, Telegram/WhatsApp member query, `send_text` mention metadata, `ChatPane.vue` `@` suggestions.
  - Done when: incoming numeric and phone mentions render as names; typing `@` in a group lists members and sends a real mention on Telegram and WhatsApp.

**GATE M5:** covered by Gate E (2026-12-11).

## Batch 7: On-device engine (macOS first, replaces the server stack)

Decided 2026-12-11: no server, the app embeds the Go engine (`engine/`, contract in [ENGINE.md](./ENGINE.md)). macOS only until the app is ready; Android comes after the macOS alpha (requires a foreground service). The existing Vue IPC contract stays; Rust implements the commands on the engine.

- [x] **E0 Spike:** Go engine (whatsmeow + gotd/td) linked into Tauri; WA QR pairing and live messages in a settings panel.
- [x] **E1 Engine store + query ABI** (∥ E2)
  - Files: `engine/` only.
  - Done when: `meld_engine_query`/`meld_engine_free` and every query, command and event in ENGINE.md work. WA history sync and TG dialogs are stored in `meld.db`. TG messages received while closed are recovered on restart. Go tests cover the store and the queries.
- [x] **E2 Rust commands on the engine** (∥ E1)
  - Files: `src-tauri/src/` (engine-backed command implementations, `dto.rs` mapping), `src-tauri/build.rs`.
  - Done when: `rooms_snapshot`, `open_room`, `paginate_back`, send/reply/react/edit/delete, media fetch/send, voice notes, `mark_read`, typing, pin/archive/mute, search and folders all run on the engine, with unchanged names and DTOs. `cargo build` links.
- [x] **E3 Onboarding + accounts UI** (needs E2)
  - Files: `src/components/LoginView.vue`, `LinkWhatsApp.vue`, `LinkTelegram.vue`, `AccountsModal.vue`, `src/stores/session.ts`.
  - Done when: first launch shows "Link WhatsApp" (QR) and "Link Telegram" (QR, phone, code, 2FA) instead of a server login. Accounts can be added and removed from settings.
  - Note: Telegram QR linking added 2026-12-14 (`tg_qr_login` + `tg_qr`, shared `QrCode.vue`); the phone/code/2FA path is unchanged.
- [x] **E4 Remove server stack + rewrite docs** (needs E3)
  - Files: `src-tauri/src/core/`, `provision/`, legacy deps in `Cargo.toml`, `server/`, `BLUEPRINT.md`, `docs/ARCHITECTURE.md`, `docs/RESEARCH.md`, `docs/ROADMAP.md`, `AGENTS.md`, `README.md`, `DESIGN.md`.
  - Done when: `cargo build` passes without old server SDKs; the docs describe the on-device design.

**GATE E (PASSED 2026-12-11):** on macOS, WhatsApp and Telegram link from a fresh install and run end-to-end against the embedded Go engine with merged chats, history, media, voice, search, and session restore on relaunch.

- [x] **R1 macOS alpha release** (needs Gate E)
  - Files: `.github/workflows/release.yml`, `src-tauri/tauri.conf.json` (`0.1.0-alpha.1`, `bundleVersion: "1"`, ad-hoc `signingIdentity: "-"`, `dmg` target), `package.json`, `src/components/LoginView.vue`, `src/components/SettingsModal.vue`, `README.md`.
  - Details: GitHub Actions workflow on `macos-latest` triggered by `v*` tag pushes and `workflow_dispatch`; injects `MELD_TG_API_ID` and `MELD_TG_API_HASH` from repository secrets; builds and publishes a non-draft GitHub prerelease named `Meld v__VERSION__ (alpha)` with the ad-hoc signed `.dmg`, Gatekeeper bypass notes, and unofficial-client/alpha warnings.
  - Status 2026-12-14: `v0.1.0-alpha.1` tagged and the prerelease published with `Meld_0.1.0-alpha.1_aarch64.dmg`; the maintainer install check is the only step not recorded here. The next tag is `v0.1.0-alpha.2`, which carries foundation hardening and quiet peek.
  - Done when: workflow YAML validates, `v*` tag build succeeds on `macos-latest`, and the published `.dmg` launches on Apple Silicon after Gatekeeper bypass.

## Remaining Phase 1 gaps

- [ ] **F1 Thread data:** build thread commands and UI on top of engine thread storage (Telegram forum topics / reply chains where available).
- [ ] **F2 Telegram broadcast-channel opt-in:** add real per-channel opt-in (commands and Settings tab).
- [x] **F3 Search pagination:** honor `next_batch` in `search_messages` (scoped `chat_id` and `offset` pagination via `alpha-usability-and-repo-polish.md`).

## Superseded history (kept for reference, details in git history)

- **Batch 1: self-hosted Docker stack (Matrix/Tuwunel + mautrix bridges + Sygnal).** Built and gated on 2026-12-11, then replaced by the on-device engine. Discord was always on hold.
- **Batch 2: Tauri + matrix-rust-sdk skeleton (macOS + Android prototype).** Replaced in E1-E4; the generated Android scaffold was removed 2026-12-14.
- **Batch 3: in-app bridge provisioning wizard.** Replaced by direct linking in `LinkWhatsApp.vue`, `LinkTelegram.vue`, and `AccountsModal.vue`.
- **Batch 6: Android push / release workflow.** FCM + Sygnal items superseded by the on-device architecture; the macOS `.dmg` workflow moved to R1; the Android `.apk` workflow stays deferred with Android.

## Dependency summary

```text
E0 → {E1 ∥ E2} → E3 → E4 → GATE E (PASSED 2026-12-11) → R1 (macOS alpha release)
F1 ∥ F2 ∥ F3 → post-alpha polish
```

Phase 2 (deferred unless an approved plan exists; do not build otherwise): multi-account WhatsApp ([plan](./plans/done/multi-account-whatsapp.md), done under the 2026-12-14 override), Telegram multi-account, calls, stickers, polls, WA Status, local DB encryption/app lock, incognito read ([plan](./plans/done/chat-peek.md), done under the override granted 2026-12-14), snooze/send-later, merged contacts, AI summaries/transcription, Obsidian capture, UnifiedPush/ntfy.
