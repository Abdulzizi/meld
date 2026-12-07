# Meld — Phase 1 Blueprint

Unified personal chat client (`macOS` + `Android`) built on self-hosted Matrix + `mautrix` bridges.

## Competitive Landscape (2026)

| App | Model | Platforms | Pricing | Catch |
| :--- | :--- | :--- | :--- | :--- |
| **Beeper** (merged **Texts.com**) | True unified inbox (`mautrix` + on-device bridges) | Desktop + Mobile | Free (5 accts), Plus 9.99 USD/mo, Plus Plus 49.99 USD/mo | Rare call/sync glitches; relay trust questions |
| **Ferdium** (fork of **Franz**) | Webview tab container (Apache-2.0) | Desktop | Free | No merged feed; high Electron RAM |
| **Rambox** | Webview workspaces + Focus Mode | Desktop | Free + Pro | No merged feed; Pro paywall for workspaces |
| **Shift** | Heavy browser workspace + extensions | Desktop | Paid | Pricier; resource-heavy |
| **Element + Matrix** | Self-hosted server + `mautrix` bridges | Desktop + Mobile | Free (self-host) | High setup and maintenance cost |
| **Tailwind Inbox** | Unified inbox + AI triage/drafts | Desktop/Web | Early access | Email + WA + TG only; skips Discord/Signal |
| **Vivaldi / Arc + PWAs** | Browser sidebar panels + profiles | Desktop | Free | Separate tabs; zero custom tooling |

## Locked Decisions

| Area | Decision |
| :--- | :--- |
| **Phase 1 Platforms** | macOS + Android |
| **Core Model** | Two-way chat, merged message feed across apps |
| **Backend** | Self-hosted Matrix + `mautrix` bridges (Docker Compose) |
| **Release / ToS Model** | Hosted SaaS (phased) — Phase 1 personal-only on 1 VPS (build in public on GitHub); Phase 2 consumer SaaS (client repo separate from bridge deployment configs) |
| **Phase 1 Networks** | WhatsApp, Telegram, Discord (1 account each) |
| **Noisy Channels** | DMs + mentions auto-synced; server/broadcast channels opt-in |
| **UI Direction** | Minimal native-feeling 2-pane chat (Telegram / Apple Messages feel) |
| **Chat Parity (Phase 1)** | Text, quote-replies, slide-over threads, images/video/files, voice notes, reactions, edit/delete, read receipts, typing |
| **Deferred (Phase 2)** | Multi-account, calls, stickers, polls, WA Status, Megolm E2EE |
| **Power Tools (Phase 1)** | Universal search + network/unread filter pills + custom folders |
| **Power Tools (Phase 2 / Pro)** | Incognito read, snooze/archive/send-later, merged contacts, AI summaries/transcription, Obsidian/task capture |
| **Encryption (Phase 1)** | TLS + encrypted VPS disk in Phase 1 (personal only, enables server-side `/search`); Megolm E2EE + local SQLite search required in Phase 2 before onboarding public users |
| **Client Stack** | Tauri v2 + Vue 3 / TypeScript UI + Rust `matrix-rust-sdk` core |
| **Android Push** | FCM + Sygnal from day one |
| **History & Offline** | 30–90 day backfill, lazy media loading, offline read + `send_queue` |
| **Account Linking** | Custom in-app setup wizard via `mautrix` provisioning APIs |
| **Hosting** | Phase 1: 1 Linux VPS (~2 GB RAM, 4–6 USD/mo) + domain + Caddy auto-TLS. Phase 1.5 beta (1–10 friends): ~12–20 USD/mo. Phase 2: multi-tenant VPS + Cloudflare R2 media |
| **Future Pricing** | Recurring subscription in Phase 2 (covers 24/7 per-user RAM, media, and bandwidth); no billing code in Phase 1 |
| **Distribution & Landing Page** | Static landing page on Cloudflare Pages/Vercel/Netlify; installers (`.dmg`, `.exe`, `.AppImage`, `.apk`) via GitHub Releases / Cloudflare R2 + Google Play (25 USD one-time); future iOS via App Store (99 USD/yr) |

## System Architecture

```text
[ macOS / Android App (Tauri v2) ]
   Vue 3 + TS (2-pane UI, virtual list, setup wizard)
     ↕ Tauri IPC (normalized DTOs & events)
   Rust core (matrix-rust-sdk: MSC4186 Sliding Sync, SQLite cache, send_queue)
     │
     ├── HTTPS + Sliding Sync ──► [ Caddy (auto-TLS) ] on ~2 GB VPS
     │                               ├─► Matrix Homeserver (Tuwunel / Continuwuity)
     │                               ├─► Sygnal ──► FCM ──► Android Kotlin push service
     │                               ├─► /_provision/wa/ ──► mautrix-whatsapp (bridgev2, Go)
     │                               ├─► /_provision/tg/ ──► mautrix-telegram (bridgev2, Go)
     │                               └─► /_provision/dc/ ──► mautrix-discord (Go)
```

- **Homeserver choice:** Pick **Tuwunel** or **Continuwuity** (Rust, low idle RAM, native **MSC4186 Simplified Sliding Sync**). Keep tuned **Synapse** as fallback if double-puppeting or backfill hits any edge case.
- **Bridge badge detection:** Read room bridge state (`m.bridge` / bridge bot tags) to render subtle WhatsApp/Telegram/Discord badges without hardcoding room names.
- **Custom folders:** Store user folders in Matrix account data (`m.tag` or custom event type) so folders sync automatically between macOS and Android with no extra backend database.
- **Provisioning auth:** Enable `allow_matrix_auth: true` on each bridge behind Caddy. Never embed bridge `shared_secret` inside the client binary.

## Phase 1 Build Milestones

- [ ] **1. Docker self-host stack** — `docker-compose.yml` with Caddy, Tuwunel/Continuwuity, Postgres/SQLite, Sygnal, and the 3 `mautrix` bridges (backfill capped at 30–90 days; Discord guilds manual opt-in).
  - *Verify:* Link WhatsApp, Telegram, and Discord and send messages via an existing Matrix client (Element X / FluffyChat) first to isolate server bugs from client bugs.
- [ ] **2. Tauri v2 + `matrix-rust-sdk` skeleton (macOS + Android)** — Sliding Sync room list, SQLite store, thin IPC DTOs, Android cross-compile (`aarch64-linux-android` via `cargo-ndk`).
  - *Verify:* Log in and render a live merged room list on macOS and a physical Android phone.
- [ ] **3. In-app bridge setup wizard** — Wrap Provisioning API v3 (`GET /v3/whoami`, `GET /v3/login/flows`, `POST /v3/login/start/{flow}`, `POST /v3/login/step/{process}/{step}/{type}`, `POST /v3/logout/{login_id}`) behind a per-network adapter (including fallback adapter for `mautrix-discord`).
  - *Verify:* Pair WhatsApp QR, Telegram phone+OTP (+2FA), and Discord login inside the Vue UI without touching bridge bot DMs.
- [ ] **4. Minimal 2-pane UI + filters + search** — Room list with network badges, filter pills (`All`, `Unread`, `WA`, `TG`, `Discord`, custom folders), virtualized timeline, slide-over thread drawer, server `/search`, and Discord/TG channel opt-in modal.
  - *Verify:* Smooth scrolling, working unified cross-app search, and silent/unpinned Discord channels remain hidden from the main feed.
- [ ] **5. Rich chat & media parity** — Quote-replies, image/video/file upload + lazy download, voice note record/play, emoji reactions, edit/delete, read receipts, typing indicators, and offline retry queue.
  - *Verify:* Round-trip every message type across WhatsApp, Telegram, and Discord; queue a message offline and confirm auto-flush on reconnect.
- [ ] **6. Android FCM + Sygnal push** — Small Kotlin `FirebaseMessagingService` in `src-tauri/gen/android`, register Matrix pusher via `/_matrix/client/v3/pushers/set`, and deep-link tap into the exact room.
  - *Verify:* Instant notification with sender/network label arrives while the app is swiped closed in Android Doze mode.

## Phase 2: Public Hosted SaaS Requirements

- [ ] Enable Matrix Megolm E2EE (`matrix-rust-sdk`) + local on-device SQLite search (never store public users' plaintext DMs).
- [ ] Add user signup/auth, abuse/rate limits, and in-app account deletion (required for Google Play).
- [ ] Add recurring subscription billing (one-time pricing loses money on 24/7 bridge infrastructure).
- [ ] Move media to Cloudflare R2 (10 GB free, 0 USD egress) with per-user storage quotas and retention rules.
- [ ] Address datacenter IP blocks before scaling past tiny beta (move bridges on-device so traffic uses each user's residential/mobile IP, or isolate IPs).
- [ ] Launch static landing page + binary release pipeline (GitHub Releases / R2) with macOS Apple Developer ID notarization (99 USD/yr) and Windows code signing.
- [ ] Publish Privacy Policy and Terms of Service with explicit third-party bridge warnings.

## Key Pitfalls & Risks

> [!WARNING]
> **Platform Terms of Service & Ban Risk**
> - **WhatsApp (Critical risk):** Meta bans unauthorized third-party clients and unofficial QR-synced wrappers, often permanently. EU DMA third-party chat interoperability (1:1 and group) is EEA-only and does not grant global unified inbox access.
> - **Discord (High to Critical risk):** Discord prohibits unauthorized third-party clients and user-token logins ("self-bots"); custom client auth frequently triggers automated account termination.
> - **Telegram (Low to Moderate risk):** Official MTProto / `TDLib` third-party clients are allowed, though fresh accounts, scraping, spam, or bypassing `FloodWait` still trigger bans.
> - **Mitigation:** Keep Phase 1 single-user on a private VPS while building the client in public on GitHub; before opening public SaaS, show explicit in-wizard ToS/ban warnings and address datacenter IP isolation / on-device bridging.

- **Shared-IP bans on Hosted SaaS:** Hundreds of users sharing datacenter IPs trigger Meta/Discord flags, captchas, disconnects, or mass account bans; migrate bridges on-device or isolate IPs before public scale.
- **Public repo secret hygiene:** Never commit `.env`, bridge `shared_secret`, `registration*.yaml`, VPS keys, or Firebase `google-services.json` to `Abdulzizi/meld`.

- **`mautrix-discord` provisioning gap:** `mautrix-whatsapp` and the Go rewrite of `mautrix-telegram` use `bridgev2` with `/_matrix/provision/v3/`, while legacy `mautrix-discord` differs (`megadiscord` `bridgev2` rewrite ongoing). Keep a thin network adapter so Discord supports `bridgev2` or legacy provisioning cleanly.
- **Double-puppeting & backfill on Rust homeservers:** Validate `mautrix` double-puppeting and 30–90 day backfill compatibility on the chosen Tuwunel/Continuwuity tag in Milestone 1 before locking the compose setup (Synapse is the fallback).
- **Never ship `shared_secret` in client:** Always rely on Matrix user access tokens (`allow_matrix_auth: true`) behind Caddy.
- **Android cross-compile & WebView feel:** `matrix-rust-sdk` + SQLite has slow clean Android builds; keep Rust crates minimal, avoid heavy per-frame IPC chatter, and test voice recording plus keyboard-inset animations early on physical hardware.

## Open Items Before Milestone 1

- Verify exact current Docker image tags for Tuwunel/Continuwuity, Sygnal, `mautrix-whatsapp`, `mautrix-telegram`, and `mautrix-discord`.
- Check `megadiscord` `bridgev2` merge status to pick the right Discord bridge image and provisioning flow.
- Provision the ~2 GB RAM Linux VPS and point a domain for Caddy auto-TLS.
