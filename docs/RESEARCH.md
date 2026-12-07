# Meld — Research & Pinned Versions

All facts verified live against official sources on **2026-12-07**. Re-verify tags before bumping anything. Decisions locked with the maintainer on 2026-12-07: **MIT license · Mac + Tailscale host · Tuwunel homeserver · mautrix-discord legacy + server-side provisioning adapter**.

## Pinned Docker images

| Component | Image | Release date | Source |
| :--- | :--- | :--- | :--- |
| Homeserver | `ghcr.io/matrix-construct/tuwunel:v2.1.0` (mirror `docker.io/jevolk/tuwunel:v2.1.0`, amd64+arm64) | 2026-11-26 | https://github.com/matrix-construct/tuwunel/releases/tag/v2.1.0 |
| WhatsApp bridge | `dock.mau.dev/mautrix/whatsapp:v26.11` (= v0.2611.0, Go bridgev2) | 2026-11-16 | https://github.com/mautrix/whatsapp/releases |
| Telegram bridge | `dock.mau.dev/mautrix/telegram:v0.2611.0` (Go bridgev2) | 2026-11-16 | https://github.com/mautrix/telegram/releases |
| Discord bridge | `dock.mau.dev/mautrix/discord:v0.7.7` (legacy Go, pre-bridgev2) | 2026-08-16 | https://github.com/mautrix/discord/releases |
| Push gateway | `matrixdotorg/sygnal:v0.17.0` (maintained fork `element-hq/sygnal`) | 2025-11-05 | https://github.com/element-hq/sygnal/releases |
| Reverse proxy | `caddy:2.11.9` | 2026-11-10 | https://hub.docker.com/r/library/caddy/tags |
| Synapse (fallback only) | `matrixdotorg/synapse:v1.166.0` | 2026-11-24 | https://github.com/element-hq/synapse/releases/tag/v1.166.0 |

Notes:
- `ghcr.io/mautrix/*` does **not** exist (registry 403). mautrix images live on **dock.mau.dev** only (https://docs.mau.fi/bridges/general/docker-setup.html).
- `matrix-org/sygnal` was **archived 2025-07-21**; last release there v0.15.1. Use `element-hq/sygnal` (AGPLv3/commercial dual license; running it unmodified as a separate service imposes no obligation on Meld's MIT code).
- Continuwuity (alternative homeserver, not chosen): latest GitHub release `v26.9.4` (2026-11-26), image `ghcr.io/continuwuity/continuwuity:v26.9.4`. Tag `v26.11.0` exists without a GitHub release; primary development moved to a Forgejo mirror (forgejo.ellis.link).

## Pinned client crates & packages

| Package | Version | Date | Notes |
| :--- | :--- | :--- | :--- |
| `tauri` / `tauri-cli` / `@tauri-apps/api` / `@tauri-apps/cli` | 2.13.0 | 2026-11-28 | MSRV Rust 1.92; Android template AGP 9.5.2 / Gradle 9.9.2 / targetSdk 37 |
| `matrix-sdk` / `matrix-sdk-ui` / `matrix-sdk-sqlite` | 0.20.0 | 2026-11-25 | MSRV Rust 1.96, edition 2024 |
| `vue` | 3.5.47 | verified 2026-12-07 | https://registry.npmjs.org/vue/latest |
| `@tauri-apps/plugin-dialog` | 2.9.0 | 2026-11-30 | Android returns `content://` URIs; no folder picker on mobile |
| `@tauri-apps/plugin-upload` | 2.5.0 | stable | all platforms |
| `@tauri-apps/plugin-notification` | 2.8.1 | 2026-11-10 | Android + iOS supported |
| `@tauri-apps/plugin-http` | 2.10.0 | 2026-11-30 | mobile supported |
| `@tauri-apps/plugin-deep-link` | 2.6.3 | verified 2026-12-07 | mobile scheme handling |
| `tauri-plugin-audio-recorder` (brenogonzaga) | 0.1.2 | 2026-07-08 | desktop CPAL→WAV, Android MediaRecorder→M4A; chosen over WebView getUserMedia |
| mautrix/go (bridgev2, reference for provisioning) | v0.33.0 | 2026-11-16 | provisioning v3 source of truth |

matrix-sdk 0.20.0 feature notes:
- MSC4186 simplified sliding sync: **stable, no feature flag**. `Version::Stable` / `VersionBuilder::DiscoverStable` added; `Native` renamed `Unstable`. Requests still POST to the **unstable endpoint** (`/_matrix/client/unstable/org.matrix.simplified_msc3575/sync`) — both Tuwunel and Continuwuity serve it. MSC3575 proxy support was removed in 0.11.0 (PR #4531); old proxy-based servers will not work.
- `sqlite` is a default feature (state + event cache + media). Use `bundled-sqlite` for Android cross-builds. `e2e-encryption` default stays on (Phase 1 does not enable Megolm rooms; Phase 2 flips usage).
- `send_queue` / `RoomSendQueue`: stable, no flag; local echoes, offline retry, `SendHandle::unwedge()`.
- TLS: rustls only (native-tls removed in 0.17.0); default crypto provider `rustls-aws-lc-rs` → **CMake required** for Android builds. NDK r27 had a CMake regression (aws/aws-lc-rs#504); **NDK ≥ 28 required** — local NDK 28.2.13676358 is exactly the Tauri-recommended version (16 KB page alignment automatic).
- `matrix-sdk-ui` services: `SyncService` wraps `RoomListService` + `EncryptionSyncService`, both on MSC4186; `Timeline` for room timelines. This is what Element X uses.

## Local toolchain (audited + installed 2026-12-07)

| Tool | Version | Status |
| :--- | :--- | :--- |
| OrbStack / Docker | 2.2.5 / 29.8.2 | present, `orbstack` context active |
| Tailscale | 1.104.2 | present (app + CLI) |
| Node / pnpm / npm | v26.12.1 / 11.9.0 / 11.20.0 | present |
| Rust (rustup) | stable 1.100.1 | installed 2026-12-07 via rustup.rs, minimal profile |
| Rust targets | `aarch64-apple-darwin`, `aarch64-linux-android` | installed 2026-12-07 |
| cargo-ndk | 4.1.2 | installed 2026-12-07 via `cargo install cargo-ndk` |
| JDK | OpenJDK 21.0.10 (Android Studio JBR) | present; `JAVA_HOME` set in `~/.zshrc` (system `java` is 1.8 — do not use) |
| Android SDK | platforms 34–37, build-tools 36.0.0/36.1.0/37.0.0, cmdline-tools | present; `ANDROID_HOME` set in `~/.zshrc` |
| Android NDK | 28.2.13676358 | present; `NDK_HOME` set in `~/.zshrc` |
| CMake | 3.22.1 (SDK) / 4.4.4 (brew) | present (aws-lc-rs requirement) |
| Xcode | 27.2 | present |
| Homebrew / git / gh | 7.0.19 / 2.56.0 / 2.103.2 | present; gh authed as Abdulzizi |

AGP 9.5.x requirements (https://developer.android.com/build/releases/gradle-plugin, updated 2026-12-04): JDK ≥ 17, Gradle ≥ 9.6, build-tools ≥ 36.0.0, default NDK 28.2.13676358, max API 37 — all satisfied.

## Homeserver comparison (why Tuwunel)

| Criterion | Tuwunel v2.1.0 | Continuwuity v26.9.4 | Synapse v1.166.0 (fallback) |
| :--- | :--- | :--- | :--- |
| MSC4186 native | ✅ 85/88 compliance (no `expanded_timeline`) | ✅ (`sync_events_v5_route`, unstable path) | ✅ native simplified sliding sync |
| mautrix appservices | mature; docs example uses mautrix-whatsapp; TOML/inline registration | `!admin appservices register` | reference platform |
| Double-puppeting (`m.login.application_service`) | ✅ MSC2778 100/100 | ✅ appservice login implemented | ✅ |
| `/search` | ✅ | ✅ (`search.rs`) | ✅ |
| Push gateways | ✅ (incl. UnifiedPush) | ✅ (`notification_push_path`) | ✅ |
| Release hygiene | clean GitHub releases + GHCR + Docker Hub | tag/image without release; Forgejo primary | clean |
| Footprint | Rust single binary, RocksDB, cache-capacity tuning knobs | same lineage (conduwuit fork) | Python + Postgres, heavier |
| Migration | no Synapse→Tuwunel DB migration (issue #2) | conduwuit only | — |

**Fallback triggers to Synapse:** double-puppeting or backfill edge cases on the pinned Tuwunel tag, Element X incompatibility, or any missing API discovered in Milestone 1. The choice is sticky (no DB migration back), so Milestone 1's gate validates all three bridges + Element X before UI work starts. Synapse single-user tuning: `presence.enabled: false`, low `caches.global_factor`, MAU limits, `media_retention` lifetimes.

## Tuwunel v2.1.0 deployment facts (verified 2026-12-07)

Sources: https://github.com/matrix-construct/tuwunel/blob/v2.1.0/docker/bake.hcl · https://github.com/matrix-construct/tuwunel/blob/v2.1.0/docs/deploying/docker-compose.yml · https://matrix-construct.github.io/tuwunel/print.html · v2.1.0 source (`src/core/config/registration.rs`, `src/api/client/register/register.rs`, `src/admin/user/create_user.rs`, `src/api/client/sync/v5.rs`).

- Image: FROM scratch, entrypoint `tuwunel`, no shell, root user, no PUID/PGID. Built-in healthcheck `tuwunel --health-check` (probes `/_tuwunel/server_version`). `stop_grace_period: 30m` required (upgrade migrations).
- No default config path: `TUWUNEL_CONFIG` or `-c/--config`; official compose mounts `/etc/tuwunel.toml`. **Full config via env**: `TUWUNEL_` + uppercase path, `__` between levels; legacy flat aliases (`TUWUNEL_ALLOW_REGISTRATION`, `TUWUNEL_REGISTRATION_TOKEN`, `TUWUNEL_PORT`, `TUWUNEL_ADDRESS`, `TUWUNEL_MAX_REQUEST_SIZE`, `TUWUNEL_ALLOW_FEDERATION`) confirmed in v2.1.0. Precedence: file < env < `-O key=value`.
- Defaults: listen 127.0.0.1:8008 (containers need `TUWUNEL_ADDRESS=0.0.0.0`), `database_path=/var/lib/tuwunel` (DB + media), `max_request_size` 24 MiB, sync `timeout_max` 90000 ms, presence on, federation on, registration off.
- Registration: `[global.registration] enable` (legacy `allow_registration`) requires `token` (or explicit open-registration flag) else startup refuses. UIA: `m.login.registration_token` (`auth.token` + session). `grant_admin_to_first_user` default true. Password login default on; Element X needs no OIDC.
- Admin: `!admin users create_user <username> [password]` in `#admins:<server_name>` (underscores); CLI `tuwunel --execute "users create_user <name>"` only while server stopped (single-writer RocksDB).
- MSC4186: `POST /_matrix/client/unstable/org.matrix.simplified_msc3575/sync`, unconditional route, no config knob, unstable path only in v2.1.0.
- Proxy: forward `/_matrix/`, `/_tuwunel/` (SSO callback moved there in v2.1.0), `/.well-known/matrix/`; set `ip_source=rightmost_x_forwarded_for`; keep proxy read timeout > 90 s sync long-poll (Caddy default: none). Well-known served by Tuwunel when `[global.well_known] client` set (`TUWUNEL_WELL_KNOWN__CLIENT`).
- `server_name` immutable after first boot. GHCR `v2.1.0` tag existence checked at pull time; Docker Hub mirror `jevolk/tuwunel:v2.1.0` verified 2026-12-07.

## Provisioning API v3 (WhatsApp + Telegram)

Source: https://github.com/mautrix/go/blob/v0.33.0/bridgev2/matrix/provisioning.go. Mounted at **`/_matrix/provision`** on the bridge's appservice HTTP listener (fixed mount). Released bridges speak **v3** (v4 exists only on mautrix/go main).

| Method | Path (after `/_matrix/provision`) | Purpose |
| :--- | :--- | :--- |
| GET | `/v3/whoami` | bridge bot + login state |
| GET | `/v3/capabilities` | bridge capabilities |
| GET | `/v3/logins` | active network logins |
| GET | `/v3/login/flows` | WA: `qr`, `phone` · TG: `phone`, `qr`, `bot`, `manual` |
| POST | `/v3/login/start/{flowID}` | returns loginProcessID + first step (WA QR step `fi.mau.whatsapp.login.qr`; phone flows `.phone` → `.code`) |
| POST | `/v3/login/step/{loginProcessID}/{stepID}/{stepType}` | submit OTP / 2FA / QR confirmations |
| POST | `/v3/login/step/{loginProcessID}/{stepID}/cancel` | cancel a step |
| POST | `/v3/login/cancel/{loginProcessID}` | cancel a login process |
| POST | `/v3/logout/{loginID}` | log out a network session |
| POST | `/v3/backfill/{roomID}` | manual history pagination |
| GET (WS) | `/v3/login/client_websocket/{loginProcessID}/{streamID}` | optional tunnel, only if login start used `client_websocket=2`; QR data otherwise arrives in normal HTTP step responses |

No v3 ping/reconnect/disconnect endpoints (legacy v1 only).

**Auth (`allow_matrix_auth: true`):** client sends `Authorization: Bearer <Matrix access token>` + `?user_id=@user:server`. Bridge validates the token against the homeserver's `/account/whoami` (5-min cache) → **bridge must reach the homeserver CS API** (satisfied inside the Compose network). User needs bridge login permission. **`provisioning.shared_secret` must still be set and ≥ 16 chars or the whole provisioning API disables itself** — it stays server-side only, never in the client.

## Discord legacy v1 + adapter decision

mautrix-discord v0.7.7 is **legacy Go (pre-bridgev2)**. The `megadiscord` rewrite lives in the `megadiscord` **branch of mautrix/discord** (not a separate repo); README: "work-in-progress… NOT ready for general consumption, especially for self-hosting"; active (commits 2026-12-03) but no release. **Decision: ship v0.7.7 behind a server-side adapter; swap to megadiscord later without touching the wizard.**

Legacy routes (prefix configurable via `bridge.provisioning.prefix`; config has only `{prefix, shared_secret, debug_endpoints}` — **no `allow_matrix_auth`**, auth compares the token to `shared_secret`):

| Method | Path | Purpose |
| :--- | :--- | :--- |
| GET | `/v1/ping` | connection state (no whoami exists) |
| POST | `/v1/reconnect` / `/v1/disconnect` / `/v1/logout` | session control |
| POST | `/v1/login/token` | user-token login (self-bot ban risk — prefer QR) |
| GET (WS) | `/v1/login/qr` | QR login over WebSocket; auth via `Sec-WebSocket-Protocol: com.gitlab.beeper.discord-<secret>` |
| GET | `/v1/guilds` | guild list (opt-in modal) |
| POST / DELETE | `/v1/guilds/{guildID}` | bridge / unbridge a guild |

Adapter contract (full design in ARCHITECTURE.md): small Rust axum service inside Compose at `/_provision/dc/`, exposes the **same v3 shape** as WA/TG, validates Matrix tokens against the homeserver itself, holds `shared_secret` server-side, translates to v1 (incl. WebSocket QR relay).

## Proxy facts (Tailscale Serve + Caddy)

- `tailscale serve --set-path` mounts use Go ServeMux semantics and **strip the mount prefix before proxying** (verified in tailscale source `ipn/ipnlocal/serve.go`, PR #6571). https://tailscale.com/docs/reference/tailscale-cli/serve
- Serve proxies **only `http://127.0.0.1` targets on the same host** → Caddy runs on the host network edge of the Compose stack and does all path routing; serve fronts Caddy with one mount at `/`.
- Serve passes `Authorization` untouched; injects/striips its own identity headers. HTTPS certs need tailnet HTTPS enabled (MagicDNS). Serve = tailnet-only; funnel = public (not needed).
- Caddy `handle_path /_provision/wa/*` strips the prefix; the bridge expects the remainder to be the full `/_matrix/provision/...` path. `reverse_proxy` forwards Authorization and handles WebSocket upgrades automatically (needed for Discord QR + optional v3 tunnel).
- Tailscale Personal free tier (https://tailscale.com/pricing, fetched 2026-12-07): $0, up to 6 users, **unlimited user devices**, 50 tagged resources.

## Push facts (Sygnal + FCM)

- **FCM HTTP v1 supported in Sygnal since v0.14.0** (2024-03-21, PR #361) → not a blocker. Legacy FCM `api_key` (server key) API was shut down starting 2024-07-22 — never use it.
- Sygnal `gcm` app config for v1: `api_version: v1`, `project_id`, `service_account_file` (service-account JSON from Firebase console; gitignored).
- FCM is no-cost on Firebase Spark (https://firebase.google.com/pricing). Delivery requires Google Play services on the phone.
- **Watch item:** FCM `AndroidConfigV2` announced 2026-11-03 (https://firebase.blog/posts/2026/11/fcm-android-config-v2) — v1 `priority` deprecated, `RemoteNotification` bypasses Doze batching. Classic `android` payloads still work; Sygnal support for `android_v2` UNVERIFIED. Re-check at Milestone 6.
- Tauri Android: generated project at `src-tauri/gen/android`; `google-services.json` goes in the app module root; a Kotlin `FirebaseMessagingService` (declared in the generated manifest with `com.google.firebase.MESSAGING_EVENT` intent filter) receives data messages in background; notification taps deep-link via `meld://room/<id>` handled by the deep-link plugin.

## Risks / open watch items

1. **Account bans:** WhatsApp (critical) and Discord user-token/self-bot (high–critical) ToS risk; Telegram low–moderate. Personal self-hosting on own IP mitigates mass-ban patterns. Disclaimer stays in README + wizard. Prefer Discord **QR** login over token login.
2. SDK posts to the **unstable MSC4186 endpoint**; track matrix-rust-sdk#7465 / #7479 for the stable-endpoint switch and match homeserver support then.
3. Tuwunel MSC4186 is 85/88 (no `expanded_timeline`) — minor Element X edge cases possible; Milestone 1 gate catches them.
4. No Synapse→Tuwunel migration — validate everything in Milestone 1 before committing data.
5. Mac sleep pauses sync (host choice accepted); compose is portable to a spare machine / Pi / Oracle Always Free later.
6. Mic on Android WebView has an open wry permission bug (tauri-apps/wry#1917) — avoided by using the native audio-recorder plugin. Android 14+ forbids starting a microphone foreground service from background.
7. macOS mic needs `NSMicrophoneUsageDescription` + `com.apple.security.device.audio-input` entitlement; media-capture permission API requires macOS 12+.
8. Idle RAM figures for Tuwunel/Continuwuity: UNVERIFIED (no official numbers); measure in Milestone 1.
