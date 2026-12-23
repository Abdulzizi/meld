# Alpha usability fixes, UX polish, and repo hygiene

Status: active · Opened 2026-12-23 · Post-alpha.3 Core wave

## Goal

Fix the post-alpha.3 usability bugs reported in daily use (Track A), ship the Core wave of UX polish and engine/IPC capabilities (Track C), and bring the public GitHub repository, CI, releases, and docs up to date (Track B). Users get reliable WhatsApp/Telegram sync feedback, local pin/mute/archive overrides that persist, paginated FTS5 and in-chat search, Quick Switcher (`Cmd+K`), custom WhatsApp account labels, native file downloads, multi-file attachments, and complete community-health files.

## Decisions

| Decision | Choice |
| :--- | :--- |
| Wave scope | Execute the Core wave only: Track A (`#1`-`#6`), Track B (`#15`-`#18`), and Track C (`#7`-`#10`, `#12`-`#13`). Defer larger Phase 2 items outside this list. |
| Pin / mute / archive persistence | Store overrides locally in SQLite (`local_flags`) in `engine/internal/core/store.go` so flags survive restarts and syncs without writing upstream MTProto state. |
| Unlink cleanup | Keep the `da1ed4a` purge behavior: unlinking WhatsApp or Telegram deletes that account's stored chats, messages, and cached media locally. |
| CI clippy strictness | Add `cargo clippy` to `.github/workflows/ci.yml` without `-D warnings` until clippy is verified clean on a runner where `cargo-clippy` is installed. |
| Git operations | Work on isolated local branches with local commits only; coordinator merges and handles `git push`, `gh repo edit`, and `gh label`. |

## Non-goals

- Upstream Telegram MTProto writes for pin, mute, or archive flags (rejected in favor of local `local_flags` overrides to avoid unintended account-side mutations).
- Slide-over thread data (`F1`) and Telegram broadcast-channel opt-in (`F2`).
- Android builds or foreground-service work.
- Paid Apple Developer signing, notarization, or any server/relay component.

## Context

- Current state: `v0.1.0-alpha.3` tagged on 2026-12-17. Subsequent commits (`34b5341`, `661fb0f`, `3e6c2be`) hardened the send path, removed dead thread/channel/Discord stubs, and refreshed audit docs.
- Owning files:
  - Engine: `engine/internal/core/store.go`, `engine/internal/core/engine.go`, `engine/internal/core/whatsapp.go`, `engine/internal/core/telegram.go`.
  - Rust: `src-tauri/src/lib.rs`, `src-tauri/src/dto.rs`, `src-tauri/src/commands/mod.rs`, `src-tauri/src/commands/engine.rs`, `src-tauri/src/local/mod.rs`, `src-tauri/src/local/mapper.rs`, `src-tauri/tauri.conf.json`.
  - Frontend: `src/App.vue`, `src/stores/session.ts`, `src/lib/ipc.ts`, `src/components/RoomList.vue`, `src/components/ChatPane.vue`, `src/components/SearchModal.vue`, `src/components/SettingsModal.vue`, `src/components/AccountsModal.vue`.
  - Repo/CI/docs: `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.github/dependabot.yml`, `.github/release.yml`, `.github/ISSUE_TEMPLATE/`, `README.md`, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `CHANGELOG.md`, `BLUEPRINT.md`, `docs/ROADMAP.md`, `docs/ARCHITECTURE.md`, `docs/ENGINE.md`.
- Research: pinned versions unchanged from `docs/RESEARCH.md` (Go 1.27.3, Rust 1.100.1, Tauri 2.13.0, Vue 3.5.47, pnpm 11.9).

## Design

### Track A: Core bug fixes (`#1`-`#6`)

Fix alpha usability defects across message rendering, sync state reporting, attachment/upload handling (64 MB limit), and state persistence. Surface `degraded` as a `sync_state` value when one network is failing while the other remains connected.

### Track B: Repo polish & docs sync (`#15`-`#18`)

- Community health (`#15`): add `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `.github/dependabot.yml`; ignore `graphify-out/` in `.gitignore`.
- README (`#16`): add release/downloads badges, updated Features table, "Why Meld?" comparison table, Keyboard Shortcuts table, refreshed Install/Troubleshooting sections, and links to `CONTRIBUTING.md`, `CHANGELOG.md`, and `CODE_OF_CONDUCT.md`.
- Releases, changelog, CI, and bundle version (`#17`): add `CHANGELOG.md` and `.github/release.yml`, upload `SHA256SUMS.txt` in `.github/workflows/release.yml`, add `go vet`, `rust-cache`, `cargo clippy`, `pnpm build`, and a `hygiene` job to `.github/workflows/ci.yml`, and bump `bundleVersion` to `"3"` in `src-tauri/tauri.conf.json`.
- Templates & owning docs (`#18`): refresh issue templates, `docs/ROADMAP.md`, `BLUEPRINT.md`, `docs/ARCHITECTURE.md`, and `docs/ENGINE.md`.

### Track C: UX & new IPC/engine surfaces (`#7`-`#10`, `#12`-`#13`)

- Local chat flag overrides: persist `pin`/`mute`/`archive` in SQLite `local_flags` so incoming syncs do not overwrite user choices.
- Custom WhatsApp account labels: add engine command `set_wa_account_label` and IPC command `set_wa_label` (`account`, `label`).
- Paginated & scoped search (`F3`): extend engine `search` query with optional `chat_id` and `offset`, return `account` and `account_label` per hit, and wire `next_batch` in `search_messages` plus in-chat search (`Cmd+F`).
- Quick Switcher (`Cmd+K`): fast keyboard navigation across chats and unread rooms.
- Rich text formatting & multi-file attachments: composer formatting support, multi-file upload handling up to 64 MB, native save via `save_media`, and `reveal_in_finder`.
- Dock & tray unread badge: reflect total unread count on the macOS Dock icon and menu-bar tray indicator.

## Phases

- [x] **P1 Track A bug fixes (`#1`-`#6`)** - Resolve alpha usability bugs and add `degraded` sync state handling.
  - Files: `engine/internal/core/`, `src-tauri/src/`, `src/`.
  - Verify: `cd engine && go test ./... && cargo check --manifest-path src-tauri/Cargo.toml && pnpm exec vue-tsc --noEmit`.
  - Exit: Track A tests pass and all 6 bug fixes are verified locally.
  - Note: merged (`25517c5`); automated checks passed; live GUI checks (Quiet Peek, Clear cache, Telegram restart flag persistence, partial disconnect banner, notifications) remain manual.

- [x] **P2 Track C engine, IPC, and UX (`#7`-`#10`, `#12`-`#13`)** - Ship `local_flags`, `set_wa_label`/`set_wa_account_label`, paginated/scoped search, Quick Switcher (`Cmd+K`), in-chat search (`Cmd+F`), rich text formatting, multi-file attachments (64 MB), `save_media`, `reveal_in_finder`, and Dock/tray unread badge.
  - Files: `engine/internal/core/store.go`, `engine/internal/core/engine.go`, `src-tauri/src/`, `src/`.
  - Verify: `cd engine && go test ./... && cargo test --manifest-path src-tauri/Cargo.toml && pnpm build`.
  - Exit: Engine, Rust, and frontend checks pass; new commands and UI paths work as specified.
  - Note: merged (`ad4e76a`); automated checks passed; live GUI checks (Dock/tray badge, `save_media` + Reveal in Finder, copy image, multi-file upload, editable WA label, keyboard shortcuts) remain manual.

- [x] **P3 Track B repo polish & docs sync (`#15`-`#18`)** - Add community health files, Dependabot, Changelog, release notes config, CI hardening, `bundleVersion: "3"`, README overhaul, and doc/template sync.
  - Files: `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `CHANGELOG.md`, `README.md`, `BLUEPRINT.md`, `.gitignore`, `.github/`, `src-tauri/tauri.conf.json`, `docs/ROADMAP.md`, `docs/ARCHITECTURE.md`, `docs/ENGINE.md`.
  - Verify: YAML validation for `.github/**/*.yml`, local markdown link check, secret/path grep.
  - Exit: All checks pass and branch commit is clean with no comments or AI attribution.
  - Note: merged (`34ec399`); live GitHub settings applied (Wiki/Projects disabled, Discussions enabled, 5 domain labels created).

## Acceptance criteria

- Local pin, mute, and archive flags persist across app restarts and incoming WhatsApp/Telegram syncs without issuing upstream MTProto flag writes.
- Search supports pagination via `next_batch`/`offset`, scoping by `chat_id` (`Cmd+F`), and displays `account`/`account_label` on hits.
- WhatsApp account labels can be customized via `set_wa_label` / `set_wa_account_label` and appear consistently in the UI.
- Users can attach multiple files up to 64 MB, save received media via `save_media`, and reveal saved files via `reveal_in_finder`.
- Quick Switcher (`Cmd+K`) navigates rooms by keyboard, and Dock/tray badges reflect unread counts.
- `degraded` sync state distinguishes single-network failure from full `offline`.
- GitHub community health files (`CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `.github/dependabot.yml`, `.github/release.yml`, `CHANGELOG.md`), hardened CI/release workflows, and updated docs/templates are committed cleanly.

## Test matrix

| Case | Expected |
| :--- | :--- |
| Pin/mute/archive chat, then restart and resync | `local_flags` preserves all three flags locally; no upstream MTProto write sent |
| Unlink WhatsApp or Telegram account | Account's local chats, messages, and cached media are purged |
| Search across >50 matching messages | `next_batch` / `offset` loads subsequent pages without duplicates |
| In-chat search (`Cmd+F`) | Only hits from the active `chat_id` appear |
| One network disconnects while the other stays online | `sync_state` emits `degraded` |
| Attach file >64 MB | Rejected cleanly with size error before sending |
| Save received media and reveal | `save_media` writes to Downloads and `reveal_in_finder` highlights it |

## Risks

1. **Docs ahead of merge.** Track B documents Track A and Track C surfaces while parallel branches land. Mitigation: coordinator merges all tracks and verifies every command name/signature before pushing or closing this plan.
2. **CI clippy failures on first run.** `cargo-clippy` was not installed locally during Track B verification. Mitigation: CI runs `cargo clippy` without `-D warnings` first; tighten after confirming zero warnings.
3. **Local flag divergence from mobile apps.** `local_flags` overrides do not sync pin/mute/archive back to Telegram servers. Mitigation: document clearly that overrides are local to this Mac.
4. **Release artifact checksum timing.** `SHA256SUMS.txt` upload runs after `tauri-apps/tauri-action@v1` creates the release; if the glob misses the output directory, the release still publishes the `.dmg` but the checksum step fails. Mitigation: match Tauri's `src-tauri/target/aarch64-apple-darwin/release/bundle/dmg/` and `macos/` paths explicitly and verify on the next tag push.
