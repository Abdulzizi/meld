# Meld — Architecture

Companion to [RESEARCH.md](./RESEARCH.md) (pinned versions, verification dates) and [ROADMAP.md](./ROADMAP.md) (execution order). Locked: Tauri v2 + Vue 3/TS + matrix-rust-sdk 0.20 · Tuwunel v2.1.0 · mautrix bridges · Mac + Tailscale host · MIT.

## Repository layout (target)

```text
meld/
├── AGENTS.md                  agent guide (constraints, safety, commands)
├── BLUEPRINT.md               product scope + locked decisions
├── LICENSE                    MIT
├── README.md
├── docs/
│   ├── RESEARCH.md            pinned versions + verified facts
│   ├── ARCHITECTURE.md        this file
│   └── ROADMAP.md             batches, packages, gates
├── package.json               Vue 3 + Vite + Tauri CLI (pnpm)
├── vite.config.ts
├── index.html
├── src/                       Vue 3 + TypeScript UI
│   ├── main.ts
│   ├── App.vue                2-pane shell
│   ├── components/            RoomList, Timeline, Composer, ThreadDrawer, FilterPills, SearchView, SetupWizard, OptInModal
│   ├── lib/ipc.ts             typed invoke/listen wrappers (single source of DTO types)
│   └── stores/                room list + timeline state (plain composables; no state library until needed)
├── src-tauri/
│   ├── Cargo.toml             tauri 2.13, matrix-sdk 0.20 (+ui, +sqlite, bundled-sqlite), serde, tokio
│   ├── tauri.conf.json
│   ├── capabilities/
│   ├── src/
│   │   ├── main.rs
│   │   ├── core/              client builder, SyncService, SQLite store, send_queue wiring
│   │   ├── commands/          IPC command handlers (session, rooms, timeline, send, search, folders, provision)
│   │   ├── dto.rs             serde DTOs mirroring src/lib/ipc.ts
│   │   └── provision/         v3 HTTP client (wa/tg) + discord adapter client (same shape)
│   ├── Info.plist             NSMicrophoneUsageDescription
│   └── gen/android/           generated; Kotlin FCM service + manifest edits live here (M6)
└── server/
    ├── docker-compose.yml
    ├── .env.example           only sanitized template committed; real .env gitignored
    ├── README.md              forker setup guide
    ├── caddy/Caddyfile
    ├── tuwunel/tuwunel.toml.example
    ├── bridges/
    │   ├── whatsapp/config.yaml.example
    │   ├── telegram/config.yaml.example
    │   └── discord/config.yaml.example
    ├── sygnal/sygnal.yaml.example
    └── provision-adapter/     Rust axum crate (Discord v3 facade)
        ├── Cargo.toml
        ├── Dockerfile
        └── src/main.rs
```

Runtime data (SQLite DBs, RocksDB, generated `registration*.yaml`, real configs, media, `google-services.json`, service-account JSON) lives under gitignored `server/data/` and `src-tauri/gen/android/app/google-services.json`. Two independent Rust crates (app + adapter); no workspace until a real need exists.

## Network topology

```text
macOS app / Android app (Tauri)
   │  HTTPS, one origin: https://<host>.<tailnet>.ts.net:8443
   ▼
tailscale serve (8443, auto-HTTPS, tailnet-only, single mount / → 127.0.0.1:8080)
   ▼
Caddy (host port 8080 → compose)
   ├─ /_matrix/*            → tuwunel:6167        (CS API incl. unstable MSC4186 sync, /search, media)
   ├─ /_tuwunel/*           → tuwunel:6167        (server_version/health, SSO callback)
   ├─ /.well-known/matrix/* → tuwunel:6167        (client discovery, served by Tuwunel)
   ├─ /_provision/wa/*      → whatsapp:29318      (handle_path strips /_provision/wa)
   ├─ /_provision/tg/*      → telegram:29317      (handle_path strips /_provision/tg)
   └─ /_provision/dc/*      → provision-adapter:29340 → discord:29334 (internal)
docker-internal only:
   tuwunel → sygnal:5000 (/_matrix/push/v1/notify) → FCM HTTP v1 → phone
   bridges → tuwunel:6167 (appservice traffic + /account/whoami token validation)
```

Meld-assigned ports (set explicitly in configs/`.env`, not upstream defaults): tuwunel 6167, whatsapp 29318, telegram 29317, discord 29334, adapter 29340, sygnal 5000, caddy 8080.

Rules:
- Client calls provisioning as `https://<origin>/_provision/wa/_matrix/provision/v3/whoami` — after Caddy strips the prefix, the bridge receives its expected full `/_matrix/provision/...` path. Same pattern for tg/dc.
- `tailscale serve` strips its mount prefix too; with a single `/` mount there is nothing to strip. Serve only proxies localhost → Caddy must publish 8080 on the host.
- Authorization headers pass through serve and Caddy untouched; Caddy `reverse_proxy` handles WebSocket upgrades (Discord QR, optional v3 tunnel).
- No federation exposure needed for personal use; everything stays tailnet-only. No funnel.
- Setup: `tailscale serve --bg --https=8443 http://127.0.0.1:8080` (tailnet HTTPS must be enabled in the admin console). Port 8443 keeps any pre-existing 443 serve config untouched; any free HTTPS port works — clients use the explicit origin URL with port.

## Homeserver deployment notes (Tuwunel v2.1.0, verified)

- Config entirely via `TUWUNEL_*` env vars in Compose (legacy flat spellings; hierarchical keys use `__`, e.g. `TUWUNEL_WELL_KNOWN__CLIENT`). `server/tuwunel/tuwunel.toml.example` is optional advanced tuning via `TUWUNEL_CONFIG`; never set both spellings of one key.
- `TUWUNEL_ADDRESS=0.0.0.0` + `TUWUNEL_PORT=6167` required in containers (defaults are loopback:8008). No host port publishing; only Caddy publishes `127.0.0.1:8080`.
- `stop_grace_period: 30m` — RocksDB migrations on upgrade must not be SIGKILLed. Image is FROM scratch (no shell, runs as root); built-in healthcheck `tuwunel --health-check`.
- `TUWUNEL_IP_SOURCE=rightmost_x_forwarded_for` behind Caddy (restart, not reload, to change).
- Registration: `enable=true` requires a token (startup refuses otherwise); UIA stage `m.login.registration_token`; **first registered user is auto-admin**. Password login works with Element X — OIDC not required.
- `server_name` is **immutable after first boot**: pick a stable, host-independent name (`meld.<tailnet>.ts.net`); clients connect via the machine's actual MagicDNS URL + port. Federation off for personal use.
- MSC4186 unstable endpoint on by default (no knob); long-poll `timeout_max` 90 s — Caddy `reverse_proxy` has no default read timeout, so long-polls survive. No websockets needed for sync.

## Provisioning auth flow (all three networks)

1. Rust core holds the Matrix access token (never exposed to the WebView).
2. Rust sends `Authorization: Bearer <token>` + `?user_id=@user:server` to `/_provision/{wa,tg}/_matrix/provision/v3/...`.
3. WA/TG bridges validate the token against tuwunel `/account/whoami` (5-min cache) and check bridge login permission.
4. Discord: the **adapter** performs the same whoami validation itself, then talks to the legacy bridge with `shared_secret` (server-side only).
5. `shared_secret` (≥ 16 chars, generated into `server/.env`) is required on every bridge or its provisioning API disables itself. It never enters the client binary, the repo, or any committed file.

## Discord provision-adapter contract

Small axum service. Facade = the same v3 shapes the wizard uses for WA/TG, so the Vue wizard has one code path. Swap boundary: when megadiscord ships a self-hostable release, replace the adapter container with a direct `/_provision/dc/` → megadiscord route; wizard unchanged.

| Facade (v3 shape, under `/_provision/dc/_matrix/provision`) | Legacy translation |
| :--- | :--- |
| `GET /v3/whoami` | synthesized from `GET /v1/ping` + configured bridge bot ID (legacy has no whoami) |
| `GET /v3/logins` | synthesized from `/v1/ping` connection state |
| `GET /v3/login/flows` | static: `qr` (recommended), `token` (warn: self-bot ban risk) |
| `POST /v3/login/start/qr` | opens WS to bridge `/v1/login/qr` with `Sec-WebSocket-Protocol: com.gitlab.beeper.discord-<secret>`; returns loginProcessID + QR step (`fi.mau.discord.login.qr`) |
| `GET /v3/login/client_websocket/{process}/{stream}` | relays the bridge QR WebSocket frames (scan/success/expiry) to the client |
| `POST /v3/login/start/token` → step submit | `POST /v1/login/token` |
| `POST /v3/login/cancel/{process}` | closes the WS |
| `POST /v3/logout/{loginID}` | `POST /v1/logout` |
| `GET /guilds`, `POST /guilds/{id}`, `DELETE /guilds/{id}` (adapter extension, same auth) | passthrough `/v1/guilds` for the opt-in modal |

Adapter auth: same `Bearer <Matrix token>` + `user_id` semantics; validates via tuwunel whoami; single allowed user from `.env`. Adapter holds `DISCORD_PROVISIONING_SECRET`. No secrets in responses.

## Room badge detection (`m.bridge`)

- Read room state event `m.bridge` (state key `""`). `content.protocol.id` ∈ `whatsapp` | `telegram` | `discord` → render the subtle network badge. Absent → native Matrix.
- Never parse room names/aliases for network detection.
- DM vs group: `is_direct` flag from account data + room member count (≤ 2 non-bridge members ⇒ DM heuristic), not name patterns.
- Opt-in state for Discord guilds / TG channels comes from the bridge (bridged rooms exist only after opt-in), so the main feed stays clean by construction; muted rooms additionally get a per-room push rule.

## Custom folders (Matrix account data)

Single global account-data event, synced to both devices automatically:

```json
{
  "type": "org.meld.folders",
  "content": {
    "version": 1,
    "folders": [
      { "id": "f_9f2c", "name": "Work", "position": 0, "rooms": ["!abc:server", "!def:server"] }
    ]
  }
}
```

- `m.tag` stays reserved for standard `m.favourite` / `m.lowpriority`.
- Filter pills: `All`, `Unread`, `WA`, `TG`, `Discord` computed locally from room state; folder pills from `org.meld.folders`. Writes: full-event replace via `PUT /_matrix/client/v3/user/{userId}/account_data/org.meld.folders` (last-write-wins, single user).

## Rust ↔ Vue IPC (minimal DTOs)

Commands (invoke):

```text
login(homeserver_url, username, password) -> Session
logout()
restore_session() -> Session | null
rooms_snapshot() -> RoomSummary[]
timeline(room_id, limit) -> TimelineItem[]
paginate_back(room_id) -> TimelineItem[]
send_text(room_id, body, reply_to?) -> local_echo_id
send_media(room_id, path, mime) -> local_echo_id
send_reaction(room_id, event_id, key)
edit_message(room_id, event_id, body)
delete_message(room_id, event_id)
mark_read(room_id, event_id)
set_typing(room_id, typing)
search(query, network?) -> SearchHit[]
get_folders() -> Folder[]
save_folders(folders)
provision_whoami(network) -> ProvisionIdentity
provision_flows(network) -> LoginFlow[]
provision_start(network, flow) -> LoginProcess
provision_step(network, process_id, step_id, step_type, input) -> LoginStep
provision_cancel(network, process_id)
provision_logout(network, login_id)
provision_logins(network) -> NetworkLogin[]
discord_guilds() -> Guild[]
discord_guild_set(guild_id, bridged)
pusher_register(fcm_token)      (Android, M6)
```

Events (Rust → Vue, `listen`):

```text
rooms_updated        RoomSummary[] (full list, diffed in Vue)
timeline_items       { room_id, items: TimelineItem[], append: bool }
sync_state           { state: "running" | "offline" | "error", detail? }
send_queue_update    { room_id, local_echo_id, state: "queued" | "sending" | "sent" | "failed", event_id? }
typing_update        { room_id, user_ids: string[] }
receipt_update       { room_id, user_id, event_id }
provision_step       { network, process_id, step: LoginStep }   (QR data / OTP prompts, incl. adapter WS relay)
```

Core DTO shapes (serde in `dto.rs`, mirrored in `src/lib/ipc.ts`):

```ts
type Network = "matrix" | "whatsapp" | "telegram" | "discord"
interface RoomSummary { room_id: string; name: string; avatar_url?: string; network: Network; is_dm: boolean; unread_count: number; highlight_count: number; last_preview?: string; last_ts?: number }
interface TimelineItem { event_id: string; sender: string; sender_name?: string; ts: number; kind: "text" | "image" | "video" | "file" | "audio" | "notice" | "redacted" | "unsupported"; body?: string; media?: { mxc: string; mime: string; size?: number }; reply_to?: { event_id: string; sender: string; preview: string }; reactions: { key: string; count: number; mine: boolean }[]; edited: boolean; local_echo_id?: string; send_state?: "queued" | "sending" | "sent" | "failed" }
interface SearchHit { room_id: string; event_id: string; network: Network; sender: string; ts: number; preview: string; rank?: number }
interface Folder { id: string; name: string; position: number; rooms: string[] }
interface LoginStep { id: string; type: "qr" | "phone" | "code" | "password" | "complete" | "error"; qr_data?: string; prompt?: string }
```

Principles: batched events (no per-frame IPC), full-list snapshots over deltas until measured otherwise, all Matrix/provisioning HTTP stays in Rust (token never reaches the WebView), media downloaded lazily on demand.

## Android push sequence (FCM + Sygnal, M6)

1. Firebase console (forker's own free project): Android app `org.meld.android`, download `google-services.json` → `src-tauri/gen/android/app/` (gitignored), create service account JSON → `server/data/sygnal/` (gitignored).
2. Kotlin `FirebaseMessagingService` in `gen/android` obtains the FCM token → Rust `pusher_register`.
3. Rust registers the pusher: `POST /_matrix/client/v3/pushers/set` with `kind: "http"`, `app_id: "org.meld.android"`, `pushkey: <fcm token>`, `data: { url: "http://sygnal:5000/_matrix/push/v1/notify", format: "event_id_only" }` (docker-internal URL; push gateway is never public).
4. Sygnal config maps app `org.meld.android` → `type: gcm`, `api_version: v1`, `project_id`, `service_account_file`.
5. tuwunel → Sygnal → FCM HTTP v1 (high-priority data message) → `onMessageReceived` (works swiped-closed; Doze high-priority exemption).
6. Kotlin builds the notification (title: room name from local store via JNI if resolvable, else "Meld"; body: "New message" — `event_id_only` keeps content off Google's servers), `PendingIntent` → `meld://room/<room_id>`.
7. Deep-link plugin (`plugins.deep-link.mobile` scheme `meld`) → Vue opens the room; timeline loads normally.
8. Re-check FCM `AndroidConfigV2` support in Sygnal at M6 (RESEARCH watch item).

## Backfill & history (bridge-side, 30–90 days)

- WhatsApp: `bridge.history_sync.full_sync_config.days_limit: 90` (+ `size_mb_limit`, `request_full_sync`), `bridge.backfill.max_initial_messages` / `max_catchup_messages` capped.
- Telegram/Discord: `bridge.backfill.{enabled, max_initial_messages, max_catchup_messages, queue.batch_size, queue.max_batches}` capped; Discord guilds bridged only via opt-in.
- Exact key names verified against each pinned image's example config at package time (ROADMAP 1.2–1.4); homeserver needs no backfill knob for this window.

## Security boundaries

- Secrets only in `server/.env` + `server/data/` (gitignored): bridge `shared_secret`s, `registration*.yaml`, Tuwunel DB, Firebase service-account JSON, `google-services.json`.
- Client binary contains: homeserver URL + user access token (in Rust core / OS-appropriate storage), never any bridge secret.
- Transport: WireGuard (Tailscale) + TLS (serve auto-HTTPS); no Megolm in Phase 1 (server-side `/search` stays fast); private host disk.
- Public repo: templates only (`.env.example`, `*.yaml.example`, `Caddyfile`, `tuwunel.toml.example`), secret/path grep before every commit (AGENTS.md).
