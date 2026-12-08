# Meld — Phase 1 Blueprint

Free, 0 USD-budget personal unified chat client (`macOS` + `Android`) built on self-hosted Matrix + `mautrix` bridges. Public on GitHub so anyone can fork and run their own instance.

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
| **Model & Budget** | Personal open-source tool, 0 USD/mo forever — public on GitHub; anyone can fork and run their own stack (personal self-hosted only, no multi-tenant cloud or billing) |
| **Phase 1 Platforms** | macOS + Android |
| **Core Model** | Two-way chat, merged message feed across apps |
| **Backend** | Self-hosted Matrix + `mautrix` bridges via portable Docker Compose |
| **Phase 1 Networks** | WhatsApp, Telegram, Discord (multiple logins per network allowed via `bridgev2` v3 in a merged feed; Discord on hold) |
| **Noisy Channels** | DMs + mentions auto-synced; server/broadcast channels opt-in |
| **UI Direction** | Minimal native-feeling 2-pane chat (Telegram / Apple Messages feel) |
| **Chat Parity (Phase 1)** | Text, quote-replies, slide-over threads, images/video/files, voice notes, reactions, edit/delete, read receipts, typing |
| **Deferred (Phase 2)** | Per-number room badges/filters, calls, sticker packs, polls, WA Status, Megolm E2EE |
| **Power Tools (Phase 1)** | Universal search + network/unread filter pills + custom folders |
| **Power Tools (Phase 2)** | Incognito read, snooze/archive/send-later, merged contacts, local/free AI summaries & voice transcription, Obsidian/task capture |
| **Encryption (Phase 1)** | TLS / Tailscale WireGuard + private host disk (single-user, enables instant server-side `/search`); Megolm E2EE strictly optional in Phase 2 |
| **Client Stack** | Tauri v2 + Vue 3 / TypeScript UI + Rust `matrix-rust-sdk` core |
| **Android Push** | FCM (Firebase Spark free tier, 0 USD) + Sygnal in Docker Compose (each forker uses their own free Firebase project); optional UnifiedPush / `ntfy` in Phase 2 |
| **History & Offline** | 30–90 day backfill, lazy media loading, offline read + `send_queue` |
| **Account Linking** | Custom in-app setup wizard via `mautrix` provisioning APIs |
| **Hosting (0 USD)** | Portable `docker-compose.yml`. Default (no credit card): Mac (Docker / OrbStack) + Tailscale free tier (MagicDNS + auto-HTTPS via `tailscale serve`, 0 USD domain). Always-on 0 USD upgrade: spare old laptop / Raspberry Pi + Tailscale, or Oracle Cloud Always Free VM + DuckDNS/Tailscale |
| **Distribution (0 USD)** | GitHub Releases via free GitHub Actions (unsigned/ad-hoc macOS `.dmg` + sideloaded Android `.apk`); optional GitHub Pages for download links. No paid Play Store or Apple Developer accounts |

## System Architecture

```text
[ macOS / Android App (Tauri v2) ]
   Vue 3 + TS (2-pane UI, virtual list, setup wizard)
     ↕ Tauri IPC (normalized DTOs & events)
   Rust core (matrix-rust-sdk: MSC4186 Sliding Sync, SQLite cache, send_queue)
     │
     ├── HTTPS + Sliding Sync ──► [ Caddy / Tailscale Serve (auto-HTTPS) ] — 0 USD host (Mac / Pi / Free VM)
     │                               ├─► Matrix Homeserver (Tuwunel / Continuwuity)
     │                               ├─► Sygnal ──► FCM ──► Android Kotlin push service
     │                               ├─► /_provision/wa/ ──► mautrix-whatsapp (bridgev2, Go)
     │                               ├─► /_provision/tg/ ──► mautrix-telegram (bridgev2, Go)
     │                               └─► /_provision/dc/ ──► mautrix-discord (Go)
```

- **Homeserver choice:** Pick **Tuwunel** or **Continuwuity** (Rust, low idle RAM, native **MSC4186 Simplified Sliding Sync**). Keep tuned **Synapse** as fallback if double-puppeting or backfill hits any edge case.
- **Bridge badge detection:** Read room bridge state (`m.bridge` / bridge bot tags) to render subtle WhatsApp/Telegram/Discord badges without hardcoding room names.
- **Custom folders:** Store user folders in Matrix account data (`m.tag` or custom event type) so folders sync automatically between macOS and Android with no extra backend database.
- **Provisioning auth:** Enable `allow_matrix_auth: true` on each bridge behind Caddy / Tailscale Serve. Never embed bridge `shared_secret` inside the client binary.

## Phase 1 Build Milestones

- [ ] **1. 0 USD local/portable Docker stack** — `docker-compose.yml` + `.env.example` template for forkers (`docker compose up -d`) with Caddy / Tailscale Serve, Tuwunel/Continuwuity, Postgres/SQLite, Sygnal, and the 3 `mautrix` bridges (backfill capped at 30–90 days; Discord guilds manual opt-in).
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

## Phase 2: Optional Personal Power Tools

- [ ] Per-number room labeling, switcher, and sidebar filters for multi-account logins.
- [ ] Incognito read (read messages without sending read receipts).
- [ ] Inbox tools: archive, snooze, reminders, and send-later scheduling.
- [ ] Merged contacts (group one person's WA, TG, and Discord chats into one view).
- [ ] Local/free AI summaries and voice note transcription.
- [ ] Obsidian / task quick capture from any message.
- [ ] UnifiedPush / `ntfy` zero-Google push option.
- [ ] Optional Megolm E2EE + local on-device SQLite search index.
- [ ] Calls, sticker packs, polls, and WhatsApp Status.

## Key Pitfalls & Risks

> [!WARNING]
> **Platform Terms of Service & Ban Risk**
> - **WhatsApp (Critical risk):** Meta bans unauthorized third-party clients and unofficial QR-synced wrappers, often permanently. EU DMA third-party chat interoperability (1:1 and group) is EEA-only and does not grant global unified inbox access.
> - **Discord (High to Critical risk):** Discord prohibits unauthorized third-party clients and user-token logins ("self-bots"); custom client auth frequently triggers automated account termination.
> - **Telegram (Low to Moderate risk):** Official MTProto / `TDLib` third-party clients are allowed, though fresh accounts, scraping, spam, or bypassing `FloodWait` still trigger bans.
> - **Mitigation:** Single-user personal self-hosting keeps traffic on your own IP (avoiding shared datacenter mass bans); include a clear in-wizard and README disclaimer for anyone who forks and runs Meld.

- **`mautrix-discord` provisioning gap:** `mautrix-whatsapp` and the Go rewrite of `mautrix-telegram` use `bridgev2` with `/_matrix/provision/v3/`, while legacy `mautrix-discord` differs (`megadiscord` `bridgev2` rewrite ongoing). Keep a thin network adapter so Discord supports `bridgev2` or legacy provisioning cleanly.
- **Double-puppeting & backfill on Rust homeservers:** Validate `mautrix` double-puppeting and 30–90 day backfill compatibility on the chosen Tuwunel/Continuwuity tag in Milestone 1 before locking the compose setup (Synapse is the fallback).
- **Never ship or commit secrets:** Rely on Matrix user access tokens (`allow_matrix_auth: true`) behind Caddy / Tailscale Serve, and never commit `.env`, `shared_secret`, `registration*.yaml`, or Firebase `google-services.json`.
- **Android cross-compile & WebView feel:** `matrix-rust-sdk` + SQLite has slow clean Android builds; keep Rust crates minimal, avoid heavy per-frame IPC chatter, and test voice recording plus keyboard-inset animations early on physical hardware.
- **Mac sleep downtime (if hosted on laptop):** Android stops syncing while your Mac sleeps; move the same `docker-compose.yml` to a spare old laptop, Raspberry Pi, or free-tier cloud VM (such as Oracle Cloud Always Free) for 24/7 sync.
- **Unsigned desktop installs:** Without a paid Apple Developer account (99 USD/yr), macOS `.dmg` releases trigger Gatekeeper ("unverified developer"); users open via right-click → Open or `xattr -cr` (or build from source).

## Open Items Before Milestone 1

- Verify exact current Docker image tags for Tuwunel/Continuwuity, Sygnal, `mautrix-whatsapp`, `mautrix-telegram`, and `mautrix-discord`.
- Check `megadiscord` `bridgev2` merge status to pick the right Discord bridge image and provisioning flow.
- Confirm initial 0 USD host choice (Mac + Tailscale vs spare Linux machine / Oracle Always Free VM).
- Pick an open-source license (`MIT`, `Apache-2.0`, or `AGPL-3.0`).
