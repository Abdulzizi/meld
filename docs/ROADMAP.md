# Meld — Roadmap & Batched Execution Plan

Six milestones, each split into packages sized for **one clean commit / one session**. Work top-to-bottom; packages marked ∥ can run in parallel. After every milestone gate: **STOP, report results, wait for go-ahead.** Check boxes as packages land; this file is the single source of execution status.

Rules for every package: minimal surgical diff · no code comments · Conventional Commits, no AI attribution · secret/path grep before commit (AGENTS.md) · verify exit check before checking the box.

## Batch 1 — Milestone 1: portable 0-USD Docker stack

Goal: WA/TG round-trip through Element X/FluffyChat before any custom UI (Discord held off for now). Host: Mac + OrbStack + Tailscale (decided). All images pinned in RESEARCH.md.

- [x] **1.1 Stack scaffold: homeserver + proxy** ∥ start here
  - Files: `server/docker-compose.yml` (tuwunel + caddy services first), `server/.env.example`, `server/caddy/Caddyfile`, `server/tuwunel/tuwunel.toml.example`, `server/README.md`, `.gitignore` (add `server/data/`).
  - Details: single serve mount → Caddy 8080; `/_matrix/*` → tuwunel:6167; verify Tuwunel registration/config keys against its docs at package time; first user created via Tuwunel admin or tailnet-restricted registration.
  - Done when: `docker compose config` passes; `tailscale serve` up; `curl https://<host>.<tailnet>.ts.net/_matrix/client/versions` returns versions from a second tailnet device; account created and logged in via Element X.
- [x] **1.2 WhatsApp bridge** (needs 1.1)
  - Files: `server/bridges/whatsapp/config.yaml.example`, compose service + registration generation steps in `server/README.md`, `.env.example` additions.
  - Details: `dock.mau.dev/mautrix/whatsapp:v26.11`; `allow_matrix_auth: true`; generated ≥16-char `shared_secret` in `.env`; backfill/history caps per ARCHITECTURE; Caddy `/_provision/wa/` route.
  - Done when: QR-paired via bridge bot or provisioning curl with a Matrix token; WA message received in Element X and reply delivered back to WhatsApp; double-puppeting shows own sends as self.
- [x] **1.3 Telegram bridge** (needs 1.1; ∥ with 1.2)
  - Files: `server/bridges/telegram/config.yaml.example`, compose service, `.env.example`, Caddy `/_provision/tg/` route.
  - Details: `dock.mau.dev/mautrix/telegram:v0.2611.0` (Go bridgev2); same auth/backfill pattern; phone+OTP(+2FA) login.
  - Done when: TG logged in; round-trip TG ↔ Element X; large channels stay out until opted in.
- [ ] **1.4 Discord bridge (legacy)** *(ON HOLD)* (needs 1.1; ∥ with 1.2/1.3)
  - Files: `server/bridges/discord/config.yaml.example`, compose service, `.env.example`.
  - Details: `dock.mau.dev/mautrix/discord:v0.7.7`; pairing via bridge bot for this package (adapter comes next); guild bridging opt-in only.
  - Done when: Discord logged in via bot command; one opted-in guild channel round-trips; unopted guilds absent.
- [ ] **1.5 Discord provision-adapter** *(ON HOLD)* (needs 1.4)
  - Files: `server/provision-adapter/{Cargo.toml,Dockerfile,src/main.rs}`, compose service, Caddy `/_provision/dc/` route, `.env.example`.
  - Details: axum; contract table in ARCHITECTURE.md (whoami/logins/flows/start/step/cancel/logout/guilds + WS QR relay); Matrix-token validation via tuwunel whoami; secret stays server-side.
  - Done when: QR login completes through the adapter using only a Matrix access token (no secret client-side); `GET /v3/whoami` facade responds; guild list/set works through adapter.
- [x] **1.6 Sygnal service + Firebase template** (needs 1.1; ∥ with bridges)
  - Files: `server/sygnal/sygnal.yaml.example`, compose service, `server/README.md` Firebase section, `.gitignore` check for service-account JSON.
  - Details: `matrixdotorg/sygnal:v0.17.0`; `gcm` app `org.meld.android` with `api_version: v1`, `project_id`, `service_account_file`; forker supplies own free Firebase project.
  - Done when: sygnal container healthy; config validates; pusher round-trip deferred to M6 (documented).

**GATE M1 (STOP):** send + receive on WA and TG via Element X or FluffyChat (Discord 1.4/1.5 on hold); double-puppeting and 30–90-day backfill confirmed on Tuwunel v2.1.0; any blocker → evaluate Synapse fallback (RESEARCH triggers) before continuing.

## Batch 2 — Milestone 2: Tauri + matrix-rust-sdk skeleton

- [x] **2.1 App scaffold (macOS)** (needs M1 gate)
  - Files: `package.json`, `vite.config.ts`, `index.html`, `src/main.ts`, `src/App.vue`, `src-tauri/{Cargo.toml,tauri.conf.json,capabilities/,src/main.rs}`, `.gitignore` additions.
  - Details: create-tauri-app Vue-TS template; tauri 2.13.0; matrix-sdk 0.20.0 (+ui, +sqlite) deps compile; pnpm.
  - Done when: `pnpm tauri dev` opens a window on macOS; `cargo check` clean.
- [x] **2.2 Core: login + live room list** (needs 2.1)
  - Files: `src-tauri/src/core/`, `src-tauri/src/commands/`, `src-tauri/src/dto.rs`, `src/lib/ipc.ts`, minimal room-list view in `src/`.
  - Details: Client builder + SQLite store; `SyncService` (MSC4186); `login`/`restore_session`/`rooms_snapshot` commands; `rooms_updated`/`sync_state` events; DTOs per ARCHITECTURE.
  - Done when: log in against the M1 stack from the dev app; merged room list updates live when a message arrives from any network; restart restores session from SQLite.
- [x] **2.3 Android build** (needs 2.2; ∥ polish on macOS)
  - Files: `src-tauri/gen/android/` (generated), manifest placeholders/permissions, `src-tauri/Cargo.toml` (`bundled-sqlite` for android target), README build notes.
  - Details: env already set (JDK 21 JBR, NDK 28.2, cargo-ndk 4.1.2); `tauri android init/build --apk`; cleartext placeholder only if needed (stack is HTTPS).
  - Done when: APK installs on a physical phone; login + live merged room list works there too.

**GATE M2 (STOP):** login + live merged room list on macOS AND physical Android.

## Batch 3 — Milestone 3: in-app bridge setup wizard

- [ ] **3.1 Rust provisioning client (WA/TG v3)** (needs M2 gate)
  - Files: `src-tauri/src/provision/`, `commands/provision.rs`, DTO additions, `src/lib/ipc.ts`.
  - Details: v3 endpoint map from RESEARCH; token stays in Rust; `provision_step` events incl. optional WS tunnel.
  - Done when: whoami/flows/start/step/logout callable via IPC against live bridges; QR step data reaches an event.
- [ ] **3.2 Wizard UI: WA QR + TG phone/OTP/2FA** (needs 3.1)
  - Files: `src/components/SetupWizard*`, wizard store/composable.
  - Details: network picker, QR render + refresh, phone → code → 2FA steps, login state list, logout; ToS/ban-risk disclaimer inline.
  - Done when: fresh WA QR pairing and TG phone+OTP(+2FA) complete entirely inside the Vue UI.
- [ ] **3.3 Discord via adapter in wizard** *(ON HOLD)* (needs 3.2 + 1.5)
  - Files: wizard discord flow, adapter WS relay wiring in `provision/`.
  - Details: same v3 code path; QR recommended, token flow behind explicit ban-risk warning.
  - Done when: Discord QR pairing completes inside the Vue UI; logout works.

**GATE M3 (STOP):** WA QR and TG phone+OTP/2FA paired in-app without touching bridge bot DMs (Discord 3.3 on hold).

## Batch 4 — Milestone 4: 2-pane UI + power tools

- [x] **4.1 Shell: 2-pane + badges + filter pills** (needs M3 gate)
  - Files: `src/App.vue`, `src/components/{RoomList,FilterPills}*`, badge logic from `m.bridge`.
  - Done when: Telegram/Apple-Messages-feel 2-pane layout; correct network badges; All/Unread/WA/TG/Discord pills filter correctly.
- [x] **4.2 Virtualized timeline + thread drawer** (needs 4.1)
  - Files: `src/components/{Timeline,ThreadDrawer}*`, `paginate_back` wiring.
  - Details: virtualization library chosen + version-verified at package start (`@tanstack/vue-virtual` 3.13.58); lazy media placeholders; slide-over threads.
  - Done when: smooth scroll on a 90-day room; backfill pagination loads older pages; thread drawer opens/replies in-thread.
- [x] **4.3 Custom folders** (needs 4.1; ∥ with 4.2)
  - Files: folder pills + management UI, `get_folders`/`save_folders` (`org.meld.folders` account data).
  - Done when: folders created/edited on macOS appear on Android after sync; folder pills filter.
- [x] **4.4 Universal server search** (needs 4.1; ∥ with 4.2/4.3)
  - Files: `src/components/SearchView*`, `search` command (server `/search`).
  - Done when: one query returns hits across WA/TG/Discord rooms; tap opens the exact message context.
- [x] **4.5 Opt-in channel modal** (needs 4.1; Discord guilds on hold with 1.5)
  - Files: `src/components/OptInModal*`, TG channel opt-in path, per-room mute push rule (`discord_guilds`/`discord_guild_set` deferred while Discord is on hold).
  - Done when: unopted TG channels stay hidden; opting in bridges + shows them; muting stops notifications.

**GATE M4 (STOP):** smooth scrolling, working cross-app search, silent/unpinned channels hidden.

## Batch 5 — Milestone 5: rich chat & media parity

- [ ] **5.1 Quote-replies, edit/delete, reactions** (needs M4 gate)
  - Files: composer + timeline item actions, commands wiring.
  - Done when: each action round-trips on all three networks and renders correctly.
- [ ] **5.2 Media: upload + lazy download** (needs 5.1; ∥ with 5.3)
  - Files: dialog/upload plugin wiring, media renderers (image/video/file), download-on-demand cache.
  - Done when: send an image/video/file from both platforms; received media downloads only when viewed; Android `content://` URIs handled.
- [ ] **5.3 Voice notes** (needs 5.1; ∥ with 5.2)
  - Files: `tauri-plugin-audio-recorder` 0.1.2 wiring, `Info.plist` + macOS entitlement, Android `RECORD_AUDIO` (+ FGS type if background recording needed), playback UI.
  - Done when: record → send → play a voice note on macOS and Android; received WA/TG voice notes play.
- [ ] **5.4 Receipts, typing, offline queue UX** (needs 5.1)
  - Files: receipt/typing indicators, `send_queue_update` UI (queued/sending/failed chips, retry).
  - Done when: read receipts + typing visible both directions; message queued airplane-mode auto-flushes on reconnect; failed sends offer retry.

**GATE M5 (STOP):** every message type round-trips across WA/TG/Discord; offline queue flush verified.

## Batch 6 — Milestone 6: Android push + releases

- [ ] **6.1 FCM service + pusher registration** (needs M5 gate + 1.6 + forker Firebase project)
  - Files: `gen/android` Kotlin `FirebaseMessagingService` + manifest + gradle dep, `pusher_register` command, sygnal real config (gitignored).
  - Done when: pusher set succeeds; test push from homeserver reaches the phone with app swiped closed.
- [ ] **6.2 Notification tap → room deep link** (needs 6.1)
  - Files: deep-link plugin config (`meld` scheme), PendingIntent, Vue route handling.
  - Done when: tapping a notification opens the exact room; Doze/high-priority behavior verified.
- [ ] **6.3 Release workflow: macOS .dmg** (needs M5 gate; ∥ with 6.1/6.2)
  - Files: `.github/workflows/release.yml` (macos runner, unsigned/ad-hoc dmg), README install notes (Gatekeeper right-click Open / `xattr -cr`).
  - Done when: tag push produces a downloadable unsigned `.dmg` that runs after Gatekeeper bypass.
- [ ] **6.4 Release workflow: Android .apk** (needs 6.3)
  - Files: same workflow (linux runner, JDK 17+, NDK, cargo-ndk), signing via repo-secret keystore (forker-generated once; never committed), README sideload notes.
  - Done when: tag push produces a signed sideloadable `.apk` installable on a physical phone; FCM config documented as forker-supplied.

**GATE M6 (STOP):** instant notification with sender/network label while app is swiped closed in Doze; both release artifacts downloadable from GitHub Releases. Phase 1 complete.

## Batch 7 — On-device engine (macOS first, replaces the server stack)

Decided 2026-12-11: no server, the app embeds the Go engine (`engine/`, contract in [ENGINE.md](./ENGINE.md)). macOS only until the app is ready; Android comes after Gate E. The existing Vue IPC contract stays; Rust re-implements the commands on the engine.

- [x] **E0 Spike** — Go engine (whatsmeow + gotd/td) linked into Tauri; WA QR pairing and live messages in a settings panel.
- [ ] **E1 Engine store + query ABI** (∥ E2)
  - Files: `engine/` only.
  - Done when: `meld_engine_query`/`meld_engine_free` and every query, command and event in ENGINE.md work. WA history sync and TG dialogs are stored in `meld.db`. TG messages received while closed are recovered on restart. Go tests cover the store and the queries.
- [ ] **E2 Rust commands on the engine** (∥ E1)
  - Files: `src-tauri/src/` (new engine-backed command implementations, `dto.rs` mapping), `src-tauri/build.rs`.
  - Done when: `rooms_snapshot`, `open_room`, `paginate_back`, send/reply/react/edit/delete, media fetch/send, voice notes, `mark_read`, typing, pin/archive/mute, search and folders all run on the engine, with unchanged names and DTOs. `cargo build` links.
- [ ] **E3 Onboarding + accounts UI** (needs E2)
  - Files: `src/components/LoginView.vue`, `AccountsModal.vue`, `src/stores/session.ts`.
  - Done when: first launch shows "Link WhatsApp" (QR) and "Link Telegram" (phone, code, 2FA) instead of a Matrix login. Accounts can be added and removed from settings. No Matrix URL appears anywhere.
- [ ] **E4 Remove Matrix + server stack** (needs Gate E)
  - Files: `src-tauri/src/core/`, `provision/`, matrix deps in `Cargo.toml`, `server/`, `EngineSpike.vue`, BLUEPRINT/ARCHITECTURE/RESEARCH rewrite.
  - Done when: `cargo build` passes without matrix-sdk; the docs describe the on-device design.

**GATE E (STOP):** on macOS, link WA and TG from a fresh install, then confirm the merged chat list with history, round-trips of text, replies, reactions, edits, deletes, media and voice, unread counts, search, and session restore on relaunch.

## Dependency summary

```text
1.1 → {1.2 ∥ 1.3 ∥ 1.4 → 1.5, 1.6} → GATE M1
GATE M1 → 2.1 → 2.2 → 2.3 → GATE M2
GATE M2 → 3.1 → 3.2 → 3.3 (+1.5) → GATE M3
GATE M3 → 4.1 → {4.2 ∥ 4.3 ∥ 4.4 ∥ 4.5} → GATE M4
GATE M4 → 5.1 → {5.2 ∥ 5.3 ∥ 5.4} → GATE M5
GATE M5 → {6.1 → 6.2 ∥ 6.3 → 6.4} → GATE M6
```

Phase 2 (deferred, do not build): multi-account, calls, stickers, polls, WA Status, Megolm E2EE, incognito read, snooze/send-later, merged contacts, AI summaries/transcription, Obsidian capture, UnifiedPush/ntfy.
