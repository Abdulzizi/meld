# Meld Architecture

Companion to [ENGINE.md](./ENGINE.md) (C ABI and engine contract), [RESEARCH.md](./RESEARCH.md) (pinned versions, verification dates), and [ROADMAP.md](./ROADMAP.md) (execution order). Stack: Tauri v2 + Vue 3/TS + Rust (`src-tauri`) + embedded Go engine (`engine/`) · macOS (Apple Silicon) · MIT.

## Repository layout

```text
meld/
├── AGENTS.md                  agent guide (constraints, safety, commands)
├── BLUEPRINT.md               product scope + locked decisions
├── CHANGELOG.md               release history and upgrade notes
├── DESIGN.md                  visual & interaction specification
├── LICENSE                    MIT
├── README.md
├── .github/
│   ├── CODE_OF_CONDUCT.md     community standards
│   ├── CONTRIBUTING.md        dev setup, verification, and PR guidelines
│   ├── SECURITY.md            vulnerability disclosure and known limitations
│   ├── dependabot.yml         grouped weekly updates (gomod, cargo, npm, actions)
│   ├── release.yml            automated release notes categories
│   ├── ISSUE_TEMPLATE/        bug report / feature request forms
│   ├── pull_request_template.md
│   └── workflows/
│       ├── ci.yml             Go tests/vet/fmt, cargo check/clippy/test, Vitest, vue-tsc, build, hygiene
│       ├── pages.yml          GitHub Pages deploy for site/
│       └── release.yml        macOS alpha .dmg build & GitHub prerelease workflow
├── docs/
│   ├── ARCHITECTURE.md        this file
│   ├── ENGINE.md              C ABI, queries, commands, events, sync/storage rules
│   ├── RELEASING.md           maintainer release checklist (secrets, tags, verification)
│   ├── RESEARCH.md            pinned library/toolchain versions + verified facts
│   ├── ROADMAP.md             batches, packages, gates
│   ├── assets/                adaptive hero, social preview, screenshots, and walkthrough GIF
│   └── plans/                 plan → execution workflow, ongoing/ and done/ plans
├── site/                      zero-dependency static GitHub Pages showcase
├── design/
│   └── meld-hero.figcraft     FigCraft source for the README hero (export: docs/assets/hero.png)
├── package.json               Vue 3 + Vite + Vitest + Tauri CLI (pnpm)
├── vite.config.ts
├── vitest.config.ts
├── index.html
├── engine/                    embedded Go messaging engine
│   ├── go.mod                 Go 1.27.3, whatsmeow, gotd/td, modernc.org/sqlite
│   ├── go.sum
│   ├── main.go                cgo C ABI exports (meld_engine_*)
│   ├── cmd/meldcli/           standalone CLI harness for local engine testing
│   └── internal/core/         WhatsApp + Telegram managers, SQLite store, event batcher
├── src/                       Vue 3 + TypeScript UI
│   ├── main.ts
│   ├── App.vue                2-pane shell (lazy-loaded modals and peek card)
│   ├── assets/main.css        Tailwind v4 theme tokens
│   ├── components/            RoomList, RoomPeek, ChatPane, LoginView, LinkWhatsApp, LinkTelegram,
│   │                          QrCode, SettingsModal, AccountsModal, SearchModal,
│   │                          MediaMessage, MediaLightbox, ToastHost, ui/*,
│   │                          chat/ (ChatHeader, InChatSearchBar, MessageRow, MessageComposer,
│   │                                 VoiceRecorderBar, EmojiPickerPopover, ChatInfoDrawer, ForwardModal)
│   ├── lib/                   ipc.ts (typed invoke/listen), media.ts (blob cache + photo
│   │                          preview downscaling), mentions.ts (@ query + mention ranges),
│   │                          prefs.ts (time format, notifications, sidebar width),
│   │                          engineAccounts.ts, notifications.ts,
│   │                          richtext.ts, theme.ts, toast.ts, format.ts, utils.ts,
│   │                          __tests__/ (Vitest unit tests)
│   ├── stores/                session.ts (room list, reactive drafts, timeline state)
│   └── types/                 ambient declarations (hugeicons.d.ts)
└── src-tauri/
    ├── Cargo.toml             tauri 2.13.0, plugins (audio-recorder, autostart, notification),
    │                          serde, tokio, ogg, rusty-opus, symphonia, percent-encoding
    ├── build.rs               compiles engine/ via `go build -buildmode=c-archive`
    ├── tauri.conf.json        app metadata, strict CSP, macOS ad-hoc signing + dmg target
    ├── Entitlements.plist     audio-input entitlement
    ├── Info.plist             NSMicrophoneUsageDescription
    ├── capabilities/          default Tauri capability permissions
    └── src/
        ├── main.rs
        ├── lib.rs             Tauri builder, setup, command registration, lifecycle
        ├── engine.rs          unsafe C FFI wrapper + callback bridge to Rust
        ├── diagnostics.rs     redacted diagnostics export formatting and log tail
        ├── dto.rs             serde DTOs mirroring src/lib/ipc.ts
        ├── voice.rs           WAV → OGG/Opus transcode for voice notes
        ├── commands/
        │   ├── engine.rs      engine_accounts, set_wa_account_label, allowlisted engine_command
        │   └── mod.rs         IPC command handlers backed by the Go engine
        └── local/
            ├── mod.rs         LocalState, private file/dir helpers, event worker, folders.json
            └── mapper.rs      EngineChat/EngineMessage -> RoomSummary/TimelineItem mapping
```

## Runtime data flow

```text
Vue UI (src/)
   │  Tauri IPC (invoke commands + listen events; unchanged command/event names)
   ▼
Rust Core (src-tauri/)
   ├─ commands/mod.rs & commands/engine.rs
   ├─ local/mod.rs + local/mapper.rs (state cache, DTO mapping, folders.json)
   ├─ voice.rs (voice note WAV/OGG/Opus transcode)
   └─ engine.rs (C FFI: meld_engine_start, meld_engine_command, meld_engine_query, meld_engine_free, meld_engine_stop)
        │  JSON payloads over C ABI (static library libmeldengine.a built by build.rs)
        ▼
Go Engine (engine/)
   ├─ internal/core/engine.go    command router, download single-flight, event batcher, typing tracker
   ├─ internal/core/store.go     modernc.org/sqlite (WAL, FTS5 search, chats, messages, reactions, TG state)
   ├─ internal/core/whatsapp.go  go.mau.fi/whatsmeow client + whatsapp.db device store
   └─ internal/core/telegram.go  github.com/gotd/td MTProto client + telegram.session
        │
        ├──► WhatsApp Web multidevice servers
        └──► Telegram MTProto DC servers
```

## Build & linking pipeline

1. `src-tauri/build.rs` watches `../engine` (`cargo:rerun-if-changed=../engine`) and runs:
   `go build -buildmode=c-archive -o $OUT_DIR/libmeldengine.a .` with `CGO_ENABLED=1` and `GOOS`/`GOARCH` matched to the Cargo target.
2. On macOS, `build.rs` links `libmeldengine.a` statically alongside `CoreFoundation`, `Security`, and `resolv`.
3. `src-tauri/src/engine.rs` reads `option_env!("MELD_TG_API_ID")` and `option_env!("MELD_TG_API_HASH")` at compile time and passes them into `meld_engine_start` on app launch.
4. `src-tauri/src/lib.rs` initializes `LocalState`, spawns the async event worker (`local::spawn_event_worker`), starts the Go engine, and calls `engine::stop()` on `tauri::RunEvent::Exit`. A failed start is stored in `LocalState.startup_error`; the UI reads it through `startup_error()` before session restore and shows a blocking screen instead of the login view.

## On-disk data locations

All persistent state lives inside Tauri's `app_data_dir()` (on macOS: `~/Library/Application Support/org.meld.app/`). On first launch after the bundle-id change, the app renames the old `org.meld.android/engine` folder and `folders.json` into the new location so alpha data is not orphaned:

| Path (relative to `app_data_dir`) | Owner | Contents |
| :--- | :--- | :--- |
| `engine/meld.db` | Go engine (`modernc.org/sqlite`) | Chats, messages, reactions, read markers, local pin/mute/archive overrides (`local_flags`), WhatsApp accounts (`wa_accounts`), Telegram peers/access hashes, Telegram update state, SQLite FTS5 index (WAL mode) |
| `engine/whatsapp.db` | Go engine (`whatsmeow` sqlstore) | One linked-device session per WhatsApp number: keys, Signal sessions, contact/store state |
| `engine/telegram.session` | Go engine (`gotd/td`) | Serialized Telegram MTProto auth key and session state |
| `engine/media/` | Go engine (`downloadFlight`) | On-demand downloaded attachments and thumbnails (keyed by content hash) |
| `engine/avatars/` | Go engine (`downloadFlight`) | Cached chat avatars downloaded on first request |
| `engine/logs/meld.log` | Go engine (`logging.go`) | Rotating text log (5 MB, `meld.log.1`, `meld.log.2`) with library warnings; no message text, media names, JIDs, or keys |
| `folders.json` | Rust (`local/mod.rs`) | User-created sidebar categories (`Folder[]`) |

## Network & chat semantics

- **Stable IDs:**
  - WhatsApp chats: `wa:<account>:<jid>`, where `<account>` is the local slug (`wa1`, `wa2`, …) and the JID is `@s.whatsapp.net`, `@g.us`, or `@lid`, preferring phone-number JIDs when known.
  - Telegram chats: `tg:user:<id>`, `tg:chat:<id>`, `tg:channel:<id>`. Access hashes stay inside `meld.db`, never in IPC IDs.
- **WhatsApp accounts:** one `sqlstore.Container` holds every paired device and the engine runs one client per device. `wa_accounts` maps slug -> JID/label/push name; `accounts` is keyed by `(network, account)` with Telegram on `''`. A chat command is routed by the slug in its id, so send, react, edit, delete, media, members, and typing use that room's number. Unlinking WhatsApp or Telegram purges that account's local chats, messages, and cached media from disk and clears matching session state. Custom labels are editable via `set_wa_label` (`set_wa_account_label` command in Rust) and shown on every room and in the composer.
- **Local chat flags:** pin, mute, and archive overrides are stored in SQLite `local_flags` so user choices survive restarts and incoming syncs without writing upstream MTProto state.
- **Dock & tray unread badge:** total unread count drives the macOS Dock icon badge and menu-bar tray indicator.
- **Channel noise control:**
  - WhatsApp status broadcasts and newsletters are skipped.
  - Telegram broadcast channels are always skipped in Phase 1. Real per-channel opt-in is tracked as `F2` in the roadmap.
- **Voice notes:** Recorded natively via `tauri-plugin-audio-recorder` (WAV on macOS), transcoded in Rust (`voice.rs`, `ogg`, `rusty-opus`, `symphonia`) to OGG/Opus before handing to the engine's `send_media` with `voice: true`.
- **On-demand media:** Media and avatars are fetched lazily when `fetch_media` is called, deduplicated per key in Go, and cached under `engine/media/` and `engine/avatars/`. Photo bubbles build a 1280 px preview from the full media in the webview (`src/lib/media.ts`) and fall back to the network thumbnail when the original cannot be fetched. The cache is capped at 2 GiB by message age (`MELD_MEDIA_CACHE_MB` overrides it), pruned at engine start and every 24 hours; uploads and full-file `fetch_media` downloads are capped at 64 MiB (`media_too_large: <bytes>` while thumbnails still load). Saved files are written natively via `save_media` and revealed with `reveal_in_finder`.

## Rust ↔ Vue IPC

The Vue UI keeps its normalized IPC surface in `src/lib/ipc.ts`, mirrored by `src-tauri/src/dto.rs`.

Commands (`invoke`):

```text
ping() -> "ok"
restore_session() -> Session | null
logout()
set_app_foreground(foreground)
open_external(url)                    // https, http, mailto only; runs /usr/bin/open
rooms_snapshot() -> RoomSummary[]
open_room(room_id, limit?) -> TimelineItem[]
open_room_around(room_id, event_id, limit?) -> TimelineItem[]   // anchored window; paginate_back returns true
peek_room(room_id, limit?) -> TimelineItem[]   // read-only snapshot; never calls open_room or mark_read
paginate_back(room_id) -> boolean
send_text(room_id, body, reply_to?, mentions?)
fetch_media(source, mode?) -> bytes
save_media(source, filename) -> string
reveal_in_finder(path)
startup_error() -> StartupFailure | null     // { message, data_dir }
export_diagnostics() -> string                // file path written to Downloads
autostart_enabled() -> boolean
set_autostart(enabled)
cache_info() -> CacheInfo                     // { media_bytes, avatar_bytes, files }
clear_media_cache() -> u64                    // bytes freed
get_chat_members(room_id) -> ChatMember[]
chat_media(room_id, filter, limit?) -> TimelineItem[]  // media | files | links
forward_message(source_room_id, event_id, target_room_id)
send_media(bytes, headers)
send_reaction(room_id, event_id, key) -> boolean
edit_message(room_id, event_id, body)
delete_message(room_id, event_id)
prepare_voice_recording() -> string
discard_voice_note(file_path)
send_voice_note(room_id, file_path, duration_ms, reply_to?)
mark_read(room_id)
set_typing(room_id, typing)
retry_send(room_id, local_echo_id) -> boolean
cancel_send(room_id, local_echo_id) -> boolean
set_room_pinned(room_id, pinned)
set_room_archived(room_id, archived)
set_room_muted(room_id, muted)
search_messages(query, network?, room_id?, next_batch?) -> SearchResponse
get_folders() -> Folder[]
save_folders(folders)
engine_accounts() -> EngineAccount[]          // { network, account, state, id, name, label }
set_wa_account_label(account, label)
engine_command(command)                       // allowlisted auth/status commands only
```

Events (Rust → Vue, `listen`):

```text
rooms_updated     RoomSummary[]              // each room carries account + account_label
timeline_items    { room_id, items: TimelineItem[] }
sync_state        { state: "running" | "degraded" | "offline" | "error", detail? }
typing_update     { room_id, users: TypingUser[] }
engine_event      { type: "wa_qr" | "tg_qr" | "wa_state" | "tg_state" | "message" | "error", ... }
                  // WhatsApp events carry the account slug; two pairings can show two QRs
```

## Known gaps (verified 2026-12-23)

- **Threads:** not implemented; no thread commands, events, or UI exist (`F1`).
- **Telegram channels:** broadcast channels are always skipped; there is no opt-in command or UI (`F2`).

## Security boundaries

- **No central backend:** All protocol traffic goes directly from the user's device to WhatsApp and Telegram.
- **Strict webview CSP:** `src-tauri/tauri.conf.json` enforces a strict production CSP (`devCsp: null` for local Vite HMR) alongside HTML escaping in `src/lib/richtext.ts`.
- **Allowlisted IPC & path containment:** `engine_command` allows only auth/status commands (no raw `command_async` exposed). Go `send_media` validates canonical containment inside `upload_tmp/`, Rust `query_media_file` enforces canonical containment inside `engine/{media,avatars}/`, `reveal_in_finder` confines paths to Downloads and app data, and `sanitize_filename` strips leading dots.
- **Telegram app credentials:** `MELD_TG_API_ID` and `MELD_TG_API_HASH` are supplied via build-time environment variables (or GitHub Actions secrets in CI) and never committed to source control.
- **Local storage:** Session keys (`whatsapp.db`, `telegram.session`), message history (`meld.db`), `folders.json`, and staged uploads are restricted to `0700` dirs / `0600` files on Unix inside the user's OS app data directory. Signing out clears in-memory and `localStorage` drafts and recent emojis.
- **Public repo hygiene:** Secret/path grep runs before every commit (`AGENTS.md`) and in CI.
