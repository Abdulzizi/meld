# Changelog

All notable changes to Meld are documented in this file. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `CHANGELOG.md`, `.github/dependabot.yml`, and `.github/release.yml`.
- SHA-256 checksum (`SHA256SUMS.txt`) generation and upload in the macOS release workflow.
- CI checks for `go vet ./...`, Rust build caching, `cargo clippy`, `pnpm build`, and a `hygiene` job checking version parity and secret/path patterns.
- Ongoing plan for post-alpha.3 usability fixes, UX polish, and repo hygiene in `docs/plans/ongoing/alpha-usability-and-repo-polish.md`.

### Changed
- Bumped macOS `bundleVersion` to `3` in `src-tauri/tauri.conf.json`.
- Overhauled `README.md` with release/downloads badges, expanded Features table, "Why Meld?" comparison, and Keyboard Shortcuts table.
- Refreshed issue templates, `BLUEPRINT.md`, `docs/ROADMAP.md`, `docs/ARCHITECTURE.md`, and `docs/ENGINE.md`.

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
