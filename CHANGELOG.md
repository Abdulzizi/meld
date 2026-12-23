# Changelog

All notable changes to Meld are documented in this file. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `CHANGELOG.md`, `.github/dependabot.yml` (grouped weekly updates), and `.github/release.yml`.
- SHA-256 checksum (`SHA256SUMS.txt`) generation and upload in the macOS release workflow.
- CI checks for `go vet ./...`, Rust build caching, `cargo clippy`, `cargo test`, Vitest unit tests (`pnpm test`), `pnpm build`, and a `hygiene` job checking version parity and secret/path patterns.
- Resizable sidebar (`240` to `420` px, persisted) with drag handle, keyboard resize, and double-click reset.
- Inline in-chat search bar (`Cmd+F`) with match stepper, pagination, and `.rich-body mark` highlighting.
- `ChatInfoDrawer` with shared **Media**, **Files**, **Links**, and group **Members** tabs backed by `chat_media`.
- Cross-network `ForwardModal` and `forward_message` command.
- Lightweight `EmojiPickerPopover` (search, categories, recent history, Enter-to-insert) and composer selection formatting mini-bar with toggle-off.
- Sidebar `Draft:` previews, row `Mark as read` action, audio/voice downloads, Lightbox zoom-pan/`Cmd+C`/counter, and `Cmd+K` pill inside the sidebar filter input.
- Ongoing plans in `docs/plans/ongoing/` for usability polish, UI/UX refactor, and security/feature hardening.

### Changed
- Decomposed `ChatPane.vue` into focused components under `src/components/chat/` and lazy-loaded modals, lightbox, peek card, and drawers via `defineAsyncComponent`.
- Bumped macOS `bundleVersion` to `3` in `src-tauri/tauri.conf.json`.
- Overhauled `README.md`, `DESIGN.md`, `BLUEPRINT.md`, `SECURITY.md`, `AGENTS.md`, `docs/ARCHITECTURE.md`, `docs/ENGINE.md`, `docs/RESEARCH.md`, `docs/RELEASING.md`, and `docs/ROADMAP.md`.

### Fixed
- Quick Switcher stale-query leak, keyboard scroll-into-view, and archived chat searchability.
- Quiet Chat Peek avatar cutout, `shadow-float` elevation, dynamic sidebar offset, rich rendering, and thumbnail layout shift.
- Toast positioning above the composer and dismissal on action click; notification permission recovery after System Settings change.
- Incoming image `Copy image` menu action, double-click reply on text messages, `Retry now` hover contrast, anchored search banner/FAB behavior, and `AccountsModal`/`SettingsModal` Escape guards and delete-folder confirmation.
- `--status-warn` contrast in light mode, `destructive` button surface styling, macOS drag spacer on `LoginView` and narrow windows, and stale `24 MB` upload error strings.

### Security
- Enabled strict production webview CSP (`devCsp: null`) in `src-tauri/tauri.conf.json`.
- Closed raw `command_async` IPC exposure and added allowlisted `engine_command` (auth/status commands only).
- Enforced symlink-safe `upload_tmp/` containment in Go `send_media` and canonical `engine/{media,avatars}/` containment in Rust `query_media_file`.
- Stripped leading dots in `sanitize_filename`, hardened `open_external` (case-insensitive scheme, control char rejection, `spawn_blocking`), and extended diagnostics redaction to emails and `@username` handles.
- Enforced `0700`/`0600` Unix permissions on local app data, databases, session files, `folders.json`, and staged uploads; cleared drafts and recent emojis on Sign Out.

## [v0.1.0-alpha.3] - 2026-12-17

### Fixed
- Unlinking a WhatsApp or Telegram account now purges that account's local chats, messages, and cached media from storage and clears matching session state.

## [v0.1.0-alpha.2] - 2026-12-15

### Added
- Multi-account WhatsApp linking, routing, and per-number labels.
- Telegram QR code login alongside phone/code/2FA linking.
- Quiet chat peek (Option+click preview without sending read receipts).
- Menu-bar tray icon, close-to-tray lifecycle, and launch at login.
- `@` member suggestions and mention resolution for WhatsApp and Telegram.
- Versioned SQLite schema (`user_version = 1`) with automatic backups under `engine/backups/`.
- Rotating engine logs (`engine/logs/meld.log`), redacted diagnostics export, and blocking startup-error screen.
- 2 GiB media cache cap with Clear cache control and early rejection of files over 64 MiB.
- Offline send queue with exponential retry backoff and stable network IDs.
- Anchored search hit jump window.

### Fixed
- Reconnect WhatsApp automatically after an offline start.
- Load chat history past 500 messages.
- Open message links in the default browser and preserve Telegram text links.
- Roll back reactions that fail to send.
- Hide view-once media and redact the home folder path in diagnostics exports.
- Migrate pre-alpha data from `org.meld.android` to `org.meld.app` automatically on first launch.

## [v0.1.0-alpha.1] - 2026-12-14

### Added
- First macOS Apple Silicon alpha release (`Meld_0.1.0-alpha.1_aarch64.dmg`).
- Embedded Go engine (`whatsmeow` + `gotd/td` + `modernc.org/sqlite`) linked into Tauri v2 and Vue 3.
- Unified two-pane inbox with WhatsApp QR and Telegram phone/code/2FA linking.
- Text, quote-replies, reactions, edits, deletes, media attachments, lazy download, voice notes, read receipts, typing indicators, custom folders, pin/mute/archive, and local SQLite FTS5 search.
- Automated GitHub Actions macOS prerelease workflow with ad-hoc signing and baked-in Telegram API credentials.
