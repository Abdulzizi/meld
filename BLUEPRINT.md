# Meld: Phase 1 Blueprint

Free, 0 USD-budget personal unified chat app for macOS (`WhatsApp` + `Telegram` in one merged feed) running completely on-device with no server. Public on GitHub so anyone can download releases or build from source.

## Competitive Landscape (2026)

| App | Model | Platforms | Pricing | Catch |
| :--- | :--- | :--- | :--- | :--- |
| **Beeper** (merged **Texts.com**) | Unified inbox (cloud + on-device bridges) | Desktop + Mobile | Free (5 accts), Plus 9.99 USD/mo, Plus Plus 49.99 USD/mo | Rare call/sync glitches; cloud relay trust questions |
| **Ferdium** (fork of **Franz**) | Webview tab container (Apache-2.0) | Desktop | Free | No merged feed; high Electron RAM |
| **Rambox** | Webview workspaces + Focus Mode | Desktop | Free + Pro | No merged feed; Pro paywall for workspaces |
| **Shift** | Heavy browser workspace + extensions | Desktop | Paid | Pricier; resource-heavy |
| **Tailwind Inbox** | Unified inbox + AI triage/drafts | Desktop/Web | Early access | Paid/closed; skips open self-build model |
| **Vivaldi / Arc + PWAs** | Browser sidebar panels + profiles | Desktop | Free | Separate tabs; zero custom tooling |

## Locked Decisions

| Area | Decision |
| :--- | :--- |
| **Model & Budget** | Personal open-source tool, 0 USD/mo forever: install the app, link WhatsApp (QR) and Telegram (QR or phone/code/2FA), done; no server, no multi-tenant cloud, no billing |
| **Phase 1 Platforms** | macOS now; Android later (needs a foreground service for background receive; not built yet) |
| **Core Model** | Two-way chat, merged message feed across apps stored locally on-device |
| **Backend** | Embedded Go engine (`engine/`) linked into the Rust core as a C static library (`whatsmeow` + `gotd/td` + `modernc.org/sqlite`); no external server |
| **Phase 1 Networks** | WhatsApp and Telegram (direct on-device clients in a merged feed). Discord is on hold (no engine support in Phase 1) |
| **Noisy Channels** | DMs and groups auto-synced; Telegram broadcast channels skipped in Phase 1 (per-channel opt-in deferred, see `docs/ROADMAP.md` F2); per-chat mute and hide/archive controls |
| **UI Direction** | Minimal native-feeling 2-pane chat (Telegram / Apple Messages feel) |
| **Chat Parity (Phase 1)** | Text, rich text formatting with selection toolbar, emoji picker, quote-replies, double-click reply, mentions with member suggestions, cross-network forwarding, images/video/files (multi-file uploads up to 64 MB), voice notes, reactions, edit/delete, read receipts, typing. Thread data is not implemented yet (`docs/ROADMAP.md` F1) |
| **Deferred (Phase 2)** | Multi-account per network (WhatsApp done under the 2026-12-14 override, [plan](./docs/plans/done/multi-account-whatsapp.md)), calls, sticker packs, polls, WA Status, local app-lock / DB encryption |
| **Power Tools (Phase 1)** | Local SQLite FTS5 universal search, inline in-chat search with highlighting, Chat Info drawer (Media/Files/Links/Members), resizable sidebar, `Draft:` indicators, row `Mark as read`, network/unread filter pills, custom categories/folders |
| **Power Tools (Phase 2)** | Incognito read, snooze/archive/send-later, merged contacts, local/free AI summaries & voice transcription, Obsidian/task capture |
| **Encryption & Security (Phase 1)** | Direct protocol transport encryption (WhatsApp Signal/Noise via `whatsmeow`, Telegram MTProto via `gotd/td`), strict production CSP, allowlisted IPC, canonical upload/media path containment, and `0700`/`0600` local disk permissions |
| **Client Stack** | Tauri v2 + Vue 3 / TypeScript UI + Rust (`src-tauri`) + embedded Go engine (`engine/`) |
| **Android Push** | Deferred with Android; it requires an Android foreground service for background receive (not built yet), and there is no server push gateway |
| **History & Offline** | 90-day WhatsApp initial history sync, up to 300 Telegram dialogs + update-state recovery across restarts, lazy on-demand media cache, local pending send queue + retry |
| **Account Linking** | Direct in-app onboarding (`LinkWhatsApp` QR pairing, `LinkTelegram` QR or phone/code/2FA) and Settings → Accounts |
| **Hosting (0 USD)** | None. Everything runs on the user's machine; 0 USD/mo forever |
| **Distribution (0 USD)** | GitHub Releases via free GitHub Actions (ad-hoc signed macOS `.dmg` with Gatekeeper bypass; Android later). No paid Apple Developer or Play Store accounts |

## System Architecture

```text
[ macOS App (Tauri v2) ]
   Vue 3 + TS (2-pane UI, virtual list, onboarding & settings)
     ↕ Tauri IPC (commands & events)
   Rust core (src-tauri: engine FFI, local state + mapper, voice encoding)
     ↕ C ABI (meld_engine_start / command / query / free / stop)
   Go engine (engine/: whatsmeow, gotd/td, modernc.org/sqlite, media/avatar caches)
     ├──► WhatsApp Web multidevice protocol
     └──► Telegram MTProto (api_id / api_hash injected at build time)
```

- **Zero server:** No reverse proxy, tunnel, container host, or external database. Linking state, message history, FTS5 search index, and downloaded media live under the app's local data directory.
- **Network badge detection:** Each chat ID is prefixed by network (`wa:...` or `tg:...`), and `RoomSummary.network` drives the subtle `WA` / `TG` badges and filter pills.
- **Custom categories/folders:** Stored locally in `<app data dir>/folders.json` via `get_folders` and `save_folders`.
- **Telegram build credentials:** `MELD_TG_API_ID` and `MELD_TG_API_HASH` are compiled into the Rust binary via environment variables at build time and never committed to the repository.

## Phase 1 Build Milestones

- [x] **On-device engine & macOS app (Batch 7: E0-E4):** Embedded Go engine (`whatsmeow` + `gotd/td` + SQLite), Rust FFI + local state mapper, direct WhatsApp QR + Telegram QR or phone/code/2FA onboarding, 2-pane UI with virtualized timeline, replies, reactions, edits/deletes, media, voice notes, FTS5 search, categories, and session restore.
  - *Verify:* Link WhatsApp and Telegram from a fresh install on macOS and confirm merged chat list, history, round-trip messaging, search, and restart recovery.
- [ ] **Remaining Phase 1 parity:** Slide-over thread data (`F1`) and Telegram broadcast-channel opt-in (`F2`). Tracked in `docs/ROADMAP.md`.
- [x] **macOS alpha release (Batch 7: R1):** Automated `.github/workflows/release.yml` building an ad-hoc signed Apple Silicon `.dmg` prerelease on tag push (`v*`) or manual dispatch, with clear alpha, Gatekeeper, and unofficial-client warnings in the app and README. `v0.1.0-alpha.1` through `v0.1.0-alpha.3` tagged.
- [ ] **Android app (post-alpha):** Add an Android foreground service so the embedded Go engine can maintain WhatsApp/Telegram connections reliably in the background, then re-enable Android builds.

## Phase 2: Optional Personal Power Tools

- [x] Per-number room labeling, switcher, and sidebar filters for multi-account logins. Plan: [multi-account-whatsapp.md](./docs/plans/done/multi-account-whatsapp.md). Done 2026-12-15; two-number verification passed.
- [x] Incognito read (read messages without sending read receipts). Plan: [chat-peek.md](./docs/plans/done/chat-peek.md).
- [ ] Inbox tools: archive, snooze, reminders, and send-later scheduling.
- [ ] Merged contacts (group one person's WA and TG chats into one view).
- [ ] Local/free AI summaries and voice note transcription.
- [ ] Obsidian / task quick capture from any message.
- [ ] UnifiedPush / `ntfy` zero-Google push option (if mobile backgrounding ever splits out).
- [ ] Local database encryption / app lock.
- [ ] Calls, sticker packs, polls, and WhatsApp Status.

## Key Pitfalls & Risks

> [!WARNING]
> **Platform Terms of Service & Ban Risk**
> - **WhatsApp (Critical risk):** Meta bans unauthorized third-party clients and unofficial QR-synced wrappers, often permanently. EU DMA third-party chat interoperability (1:1 and group) is EEA-only and does not grant global unified inbox access.
> - **Telegram (Low to Moderate risk):** Official MTProto third-party clients are allowed with an `api_id` / `api_hash`, though fresh accounts, scraping, spam, or bypassing `FloodWait` still trigger restrictions or bans.
> - **Mitigation:** Personal single-user execution keeps traffic on your own residential/local IP (avoiding shared datacenter mass-ban patterns). Clear disclaimers live in `README.md`, `LoginView.vue`, and GitHub Release notes.

- **Fragile alpha state:** Database schemas and engine behavior may change between alpha builds; users may need to reset local app data and re-link accounts when upgrading.
- **Never ship or commit secrets:** Inject `MELD_TG_API_ID` and `MELD_TG_API_HASH` only at build time (local shell env or GitHub Actions secrets). Never commit `.env` files, API credentials, or local engine databases.
- **Unsigned macOS installs:** Without a paid Apple Developer account (99 USD/yr), ad-hoc signed `.dmg` releases (`signingIdentity: "-"`) trigger Gatekeeper; users open via right-click → Open or `xattr -cr /Applications/Meld.app` (or build from source).
- **Android backgrounding:** Android kills background network sockets aggressively; Android support requires a dedicated foreground service and is intentionally deferred past the macOS alpha.
