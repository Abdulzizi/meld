# Meld — Roadmap & Batched Execution Plan

Work is organized into packages sized for **one clean commit / one session**. Check boxes as packages land; this file is the single source of execution status. After every milestone gate: **STOP, report results, wait for go-ahead.**

Rules for every package: minimal surgical diff · no code comments · Conventional Commits, no AI attribution · secret/path grep before commit (AGENTS.md) · verify exit check before checking the box.

## Batch 1 — Milestone 1: portable 0-USD Docker stack *(Superseded by Batch 7)*

> [!NOTE]
> **Superseded by Batch 7 (2026-12-11):** Meld moved from the self-hosted Matrix/Docker backend to an embedded on-device Go engine (`engine/`). Historical package status below is preserved for reference only; the `server/` stack is removed in E4.

Goal: WA/TG round-trip through Element X/FluffyChat before any custom UI (Discord held off for now). Host: Mac + OrbStack + Tailscale (decided).

- [x] **1.1 Stack scaffold: homeserver + proxy** *(superseded)* ∥ start here
  - Files: `server/docker-compose.yml` (tuwunel + caddy services first), `server/.env.example`, `server/caddy/Caddyfile`, `server/tuwunel/tuwunel.toml.example`, `server/README.md`, `.gitignore` (add `server/data/`).
  - Details: single serve mount → Caddy 8080; `/_matrix/*` → tuwunel:6167; first user created via Tuwunel admin or tailnet-restricted registration.
  - Done when: `docker compose config` passes; `tailscale serve` up; `curl https://<host>.<tailnet>.ts.net/_matrix/client/versions` returns versions from a second tailnet device; account created and logged in via Element X.
- [x] **1.2 WhatsApp bridge** *(superseded)* (needs 1.1)
  - Files: `server/bridges/whatsapp/config.yaml.example`, compose service + registration generation steps in `server/README.md`, `.env.example` additions.
  - Details: `dock.mau.dev/mautrix/whatsapp:v26.11`; `allow_matrix_auth: true`; generated ≥16-char `shared_secret` in `.env`; Caddy `/_provision/wa/` route.
  - Done when: QR-paired via bridge bot or provisioning curl with a Matrix token; WA message received in Element X and reply delivered back to WhatsApp; double-puppeting shows own sends as self.
- [x] **1.3 Telegram bridge** *(superseded)* (needs 1.1; ∥ with 1.2)
  - Files: `server/bridges/telegram/config.yaml.example`, compose service, `.env.example`, Caddy `/_provision/tg/` route.
  - Details: `dock.mau.dev/mautrix/telegram:v0.2611.0` (Go bridgev2); same auth/backfill pattern; phone+OTP(+2FA) login.
  - Done when: TG logged in; round-trip TG ↔ Element X; large channels stay out until opted in.
- [ ] **1.4 Discord bridge (legacy)** *(superseded / ON HOLD)* (needs 1.1; ∥ with 1.2/1.3)
  - Files: `server/bridges/discord/config.yaml.example`, compose service, `.env.example`.
  - Details: `dock.mau.dev/mautrix/discord:v0.7.7`; pairing via bridge bot; guild bridging opt-in only.
  - Done when: Discord logged in via bot command; one opted-in guild channel round-trips; unopted guilds absent.
- [ ] **1.5 Discord provision-adapter** *(superseded / ON HOLD)* (needs 1.4)
  - Files: `server/provision-adapter/{Cargo.toml,Dockerfile,src/main.rs}`, compose service, Caddy `/_provision/dc/` route, `.env.example`.
  - Details: axum; whoami/logins/flows/start/step/cancel/logout/guilds + WS QR relay; Matrix-token validation via tuwunel whoami; secret stays server-side.
  - Done when: QR login completes through the adapter using only a Matrix access token; `GET /v3/whoami` facade responds; guild list/set works through adapter.
- [x] **1.6 Sygnal service + Firebase template** *(superseded)* (needs 1.1; ∥ with bridges)
  - Files: `server/sygnal/sygnal.yaml.example`, compose service, `server/README.md` Firebase section, `.gitignore` check for service-account JSON.
  - Details: `matrixdotorg/sygnal:v0.17.0`; `gcm` app `org.meld.android` with `api_version: v1`, `project_id`, `service_account_file`.
  - Done when: sygnal container healthy; config validates; pusher round-trip deferred.

**GATE M1 (STOP):** send + receive on WA and TG via Element X or FluffyChat (Discord 1.4/1.5 on hold); double-puppeting and 30–90-day backfill confirmed on Tuwunel v2.1.0.

## Batch 2 — Milestone 2: Tauri + matrix-rust-sdk skeleton *(Superseded by Batch 7)*

> [!NOTE]
> **Superseded by Batch 7 (2026-12-11):** The `matrix-rust-sdk` core and Android prototype from Batch 2 were replaced by the on-device Go engine (`engine/`) and `src-tauri/src/local/` in E1–E4. Android will return after a foreground service is added.

- [x] **2.1 App scaffold (macOS)** *(superseded)* (needs M1 gate)
  - Files: `package.json`, `vite.config.ts`, `index.html`, `src/main.ts`, `src/App.vue`, `src-tauri/{Cargo.toml,tauri.conf.json,capabilities/,src/main.rs}`, `.gitignore` additions.
  - Details: create-tauri-app Vue-TS template; tauri 2.13.0; matrix-sdk 0.20.0 (+ui, +sqlite) deps compile; pnpm.
  - Done when: `pnpm tauri dev` opens a window on macOS; `cargo check` clean.
- [x] **2.2 Core: login + live room list** *(superseded)* (needs 2.1)
  - Files: `src-tauri/src/core/`, `src-tauri/src/commands/`, `src-tauri/src/dto.rs`, `src/lib/ipc.ts`, minimal room-list view in `src/`.
  - Details: Client builder + SQLite store; `SyncService` (MSC4186); `login`/`restore_session`/`rooms_snapshot` commands; `rooms_updated`/`sync_state` events.
  - Done when: log in against the M1 stack from the dev app; merged room list updates live; restart restores session from SQLite.
- [x] **2.3 Android build** *(superseded)* (needs 2.2; ∥ polish on macOS)
  - Files: `src-tauri/gen/android/` (generated), manifest placeholders/permissions, `src-tauri/Cargo.toml`, README build notes.
  - Details: `tauri android init/build --apk`.
  - Done when: APK installs on a physical phone; login + live merged room list works there too.

**GATE M2 (STOP):** login + live merged room list on macOS AND physical Android.

## Batch 3 — Milestone 3: in-app bridge setup wizard *(Superseded by Batch 7)*

> [!NOTE]
> **Superseded by Batch 7 (2026-12-11):** Bridge v3 HTTP provisioning was replaced by direct on-device linking (`LinkWhatsApp.vue`, `LinkTelegram.vue`, `LoginView.vue`, `AccountsModal.vue`) in E3.

- [ ] **3.1 Rust provisioning client (WA/TG v3)** *(superseded)* (needs M2 gate)
  - Files: `src-tauri/src/provision/`, `commands/provision.rs`, DTO additions, `src/lib/ipc.ts`.
  - Details: v3 endpoint map; token stays in Rust; `provision_step` events incl. optional WS tunnel.
  - Done when: whoami/flows/start/step/logout callable via IPC against live bridges; QR step data reaches an event.
- [ ] **3.2 Wizard UI: WA QR + TG phone/OTP/2FA** *(superseded)* (needs 3.1)
  - Files: `src/components/SetupWizard*`, wizard store/composable.
  - Details: network picker, QR render + refresh, phone → code → 2FA steps, login state list, logout; ToS/ban-risk disclaimer inline.
  - Done when: fresh WA QR pairing and TG phone+OTP(+2FA) complete entirely inside the Vue UI.
- [ ] **3.3 Discord via adapter in wizard** *(superseded / ON HOLD)* (needs 3.2 + 1.5)
  - Files: wizard discord flow, adapter WS relay wiring in `provision/`.
  - Details: same v3 code path; QR recommended, token flow behind explicit ban-risk warning.
  - Done when: Discord QR pairing completes inside the Vue UI; logout works.

**GATE M3 (STOP):** WA QR and TG phone+OTP/2FA paired in-app without touching bridge bot DMs (Discord 3.3 on hold).

## Batch 4 — Milestone 4: 2-pane UI + power tools

- [x] **4.1 Shell: 2-pane + badges + filter pills** (needs M3 gate)
  - Files: `src/App.vue`, `src/components/{RoomList,FilterPills}*`, badge logic.
  - Done when: Telegram/Apple-Messages-feel 2-pane layout; correct network badges; All/Unread/WA/TG pills filter correctly.
- [x] **4.2 Virtualized timeline + thread drawer** (needs 4.1)
  - Files: `src/components/{Timeline,ThreadDrawer}*`, `paginate_back` wiring.
  - Details: `@tanstack/vue-virtual` 3.13.58; lazy media placeholders; slide-over threads.
  - Done when: smooth scroll on a 90-day room; backfill pagination loads older pages; thread drawer opens/replies in-thread.
- [x] **4.3 Custom folders** (needs 4.1; ∥ with 4.2)
  - Files: folder pills + management UI, `get_folders`/`save_folders`.
  - Done when: folders created/edited persist locally and filter chats.
- [x] **4.4 Universal search** (needs 4.1; ∥ with 4.2/4.3)
  - Files: `src/components/SearchModal*`, `search_messages` command.
  - Done when: one query returns hits across WA/TG rooms; tap opens the exact message context.
- [x] **4.5 Opt-in channel modal** (needs 4.1)
  - Files: `src/components/SettingsModal.vue`, TG channel opt-in path, per-room mute/archive controls.
  - Done when: unopted TG channels stay hidden; opting in shows them; muting stops notifications.

**GATE M4 (STOP):** smooth scrolling, working cross-app search, silent/unpinned channels hidden.

## Batch 5 — Milestone 5: rich chat & media parity

- [ ] **5.1 Quote-replies, edit/delete, reactions** (needs M4 gate)
  - Files: composer + timeline item actions, commands wiring.
  - Done when: each action round-trips across WA/TG and renders correctly.
- [ ] **5.2 Media: upload + lazy download** (needs 5.1; ∥ with 5.3)
  - Files: media renderers (image/video/file), download-on-demand cache.
  - Done when: send and view images/videos/files; received media downloads only when viewed.
- [ ] **5.3 Voice notes** (needs 5.1; ∥ with 5.2)
  - Files: `tauri-plugin-audio-recorder` 0.1.2 wiring, `Info.plist` + macOS entitlement, playback UI.
  - Done when: record → send → play a voice note on macOS; received WA/TG voice notes play.
- [ ] **5.4 Receipts, typing, offline queue UX** (needs 5.1)
  - Files: receipt/typing indicators, queued/sending/failed chips, retry/cancel.
  - Done when: read receipts + typing visible; failed/queued sends offer retry.

**GATE M5 (STOP):** every message type round-trips across WA/TG; offline queue flush verified.

## Batch 6 — Milestone 6: Android push + releases *(6.1–6.2 superseded; 6.3 moved to Batch 7 R1)*

- [ ] **6.1 FCM service + pusher registration** *(superseded by Batch 7)*
  - Superseded by the on-device architecture: Android will use a background foreground service instead of Sygnal + FCM.
- [ ] **6.2 Notification tap → room deep link** *(superseded by Batch 7)*
  - Deferred until the Android foreground service is built.
- [ ] **6.3 Release workflow: macOS .dmg** *(moved to Batch 7 **R1**)*
  - Implemented as **R1 macOS alpha release** in Batch 7.
- [ ] **6.4 Release workflow: Android .apk** *(deferred past macOS alpha)*
  - Deferred until Android foreground service support is implemented.

## Batch 7 — On-device engine (macOS first, replaces the server stack)

Decided 2026-12-11: no server, the app embeds the Go engine (`engine/`, contract in [ENGINE.md](./ENGINE.md)). macOS only until the app is ready; Android comes after the macOS alpha (requires a foreground service). The existing Vue IPC contract stays; Rust re-implements the commands on the engine.

- [x] **E0 Spike** — Go engine (whatsmeow + gotd/td) linked into Tauri; WA QR pairing and live messages in a settings panel.
- [x] **E1 Engine store + query ABI** (∥ E2)
  - Files: `engine/` only.
  - Done when: `meld_engine_query`/`meld_engine_free` and every query, command and event in ENGINE.md work. WA history sync and TG dialogs are stored in `meld.db`. TG messages received while closed are recovered on restart. Go tests cover the store and the queries.
- [x] **E2 Rust commands on the engine** (∥ E1)
  - Files: `src-tauri/src/` (new engine-backed command implementations, `dto.rs` mapping), `src-tauri/build.rs`.
  - Done when: `rooms_snapshot`, `open_room`, `paginate_back`, send/reply/react/edit/delete, media fetch/send, voice notes, `mark_read`, typing, pin/archive/mute, search and folders all run on the engine, with unchanged names and DTOs. `cargo build` links.
- [x] **E3 Onboarding + accounts UI** (needs E2)
  - Files: `src/components/LoginView.vue`, `AccountsModal.vue`, `src/stores/session.ts`.
  - Done when: first launch shows "Link WhatsApp" (QR) and "Link Telegram" (phone, code, 2FA) instead of a server login. Accounts can be added and removed from settings.
- [x] **E4 Remove server stack + rewrite docs** (needs E3)
  - Files: `src-tauri/src/core/`, `provision/`, legacy deps in `Cargo.toml`, `server/`, `BLUEPRINT.md`, `docs/ARCHITECTURE.md`, `docs/RESEARCH.md`, `docs/ROADMAP.md`, `AGENTS.md`, `README.md`, `DESIGN.md`.
  - Done when: `cargo build` passes without old server SDKs; the docs describe the on-device design.

**GATE E (PASSED 2026-12-11):** on macOS, WhatsApp and Telegram link from a fresh install and run end-to-end against the embedded Go engine with merged chats, history, media, voice, search, and session restore on relaunch.

- [ ] **R1 macOS alpha release** (needs Gate E)
  - Files: `.github/workflows/release.yml`, `src-tauri/tauri.conf.json` (`0.1.0-alpha.1`, `bundleVersion: "1"`, ad-hoc `signingIdentity: "-"`, `dmg` target), `package.json`, `src/components/LoginView.vue`, `src/components/SettingsModal.vue`, `README.md`.
  - Details: GitHub Actions workflow on `macos-latest` triggered by `v*` tag pushes and `workflow_dispatch`; injects `MELD_TG_API_ID` and `MELD_TG_API_HASH` from repository secrets; builds and publishes a non-draft GitHub prerelease named `Meld v__VERSION__ (alpha)` with the ad-hoc signed `.dmg`, Gatekeeper bypass notes, and unofficial-client/alpha warnings.
  - Done when: workflow YAML validates, `v*` tag build succeeds on `macos-latest`, and the published `.dmg` launches on Apple Silicon after Gatekeeper bypass.

## Dependency summary

```text
E0 → {E1 ∥ E2} → E3 → E4 → GATE E (PASSED 2026-12-11) → R1 (macOS alpha release)
```

Phase 2 (deferred, do not build): multi-account, calls, stickers, polls, WA Status, local DB encryption/app lock, incognito read, snooze/send-later, merged contacts, AI summaries/transcription, Obsidian capture, UnifiedPush/ntfy.
