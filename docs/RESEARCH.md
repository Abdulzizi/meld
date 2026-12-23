# Meld Research & Pinned Versions

Pinned versions and runtime notes for Meld's on-device architecture, verified against `engine/go.mod`, `src-tauri/Cargo.toml`, `package.json`, and local toolchains on **2026-12-23**. Re-verify tags before bumping anything.

## Pinned Go engine libraries (`engine/go.mod`)

| Module | Pinned Version | Role | Source |
| :--- | :--- | :--- | :--- |
| `go.mau.fi/whatsmeow` | `v0.0.0-20261209130540-c9d56b97bb4c` | WhatsApp Web multidevice client, Signal sessions, history sync | https://pkg.go.dev/go.mau.fi/whatsmeow |
| `github.com/gotd/td` | `v0.179.0` | Pure-Go Telegram MTProto client, auth, dialogs, updates | https://github.com/gotd/td |
| `modernc.org/sqlite` | `v1.64.0` | Pure-Go SQLite driver (WAL mode, FTS5 full-text search) | https://pkg.go.dev/modernc.org/sqlite |
| `google.golang.org/protobuf` | `v1.36.12` | Protobuf runtime used by `whatsmeow` | https://pkg.go.dev/google.golang.org/protobuf |

Engine notes:
- `engine/main.go` builds as a C static archive (`go build -buildmode=c-archive`, `CGO_ENABLED=1`) invoked from `src-tauri/build.rs`.
- `modernc.org/sqlite` avoids linking a second C SQLite library alongside `c-archive`, keeping FTS5 and WAL self-contained in Go.

## Pinned client crates & packages (`package.json`, `src-tauri/Cargo.toml`)

| Package / Crate | Version | Role |
| :--- | :--- | :--- |
| `tauri` / `@tauri-apps/api` / `@tauri-apps/cli` | `2.13.0` | Desktop app runtime and IPC (`tauri-build` `2.8.0`) |
| `vue` | `3.5.47` | Reactive UI framework |
| `@tanstack/vue-virtual` | `3.13.58` | Virtualized message timeline |
| `uqr` | `^0.1.3` | In-app QR code rendering for WhatsApp and Telegram pairing |
| `tauri-plugin-autostart` | `2` | Optional launch at login on macOS |
| `tauri-plugin-notification` | `2.8.1` | Native macOS desktop notifications |
| `tauri-plugin-audio-recorder` / `-api` | `0.1.2` | Native microphone capture (WAV on macOS) |
| `ogg` / `rusty-opus` / `symphonia` | `0.9.2` / `1.2.1` / `0.6.1` | Rust-side WAV/audio decode and OGG/Opus voice note encoding |
| `tailwindcss` / `@tailwindcss/vite` | `^4.3.5` | CSS-first styling and theme tokens |
| `reka-ui` | `^2.12.0` | Accessible primitives backing `src/components/ui/*` |
| `vite` / `vitest` / `typescript` / `vue-tsc` | `^8.4.1` / `^5.1.2` / `^6.0.3` / `^3.4.1` | Bundler, unit tests, TypeScript, and Vue typecheck |

## Toolchain versions (verified 2026-12-23)

| Tool | Version | Notes |
| :--- | :--- | :--- |
| Go | `1.27.3` (`darwin/arm64`) | Required by `engine/go.mod`; `CGO_ENABLED=1` for `c-archive` |
| Rust (`rustup`) | `1.100.1` (`aarch64-apple-darwin`) | Edition 2024 in `src-tauri/Cargo.toml` |
| Node / pnpm | `v26.12.1` / `11.9.0` | Frontend toolchain and Tauri CLI runner |
| Xcode | `27.2` | Apple Clang / macOS SDK / `codesign` for ad-hoc signing |

## Risks & platform constraints

1. **WhatsApp account ban risk (Critical):** Meta prohibits unauthorized third-party clients and unofficial linked-device implementations (`whatsmeow`). Running directly on the user's own residential IP avoids shared-server mass-ban heuristics, but account restriction or permanent ban risk remains. Multi-account doubles the exposure: each linked number carries the risk on its own. Keep clear disclaimers in `README.md`, `LoginView.vue`, and GitHub Releases.
2. **Telegram `api_id` / `api_hash` requirement (Low to Moderate ban risk):** Every Telegram MTProto application must supply its own `api_id` and `api_hash` obtained from https://my.telegram.org. Meld injects `MELD_TG_API_ID` and `MELD_TG_API_HASH` at compile time (`option_env!` in `src-tauri/src/engine.rs`) and never commits them. Without valid credentials, Telegram linking fails. Respect `FloodWait` limits and avoid scraping/spam patterns.
3. **macOS Gatekeeper & ad-hoc signing:** Without a paid Apple Developer ID (99 USD/yr), `src-tauri/tauri.conf.json` uses `"signingIdentity": "-"` (ad-hoc signing, required for Apple Silicon binaries to launch) and `"bundleVersion": "3"` alongside prerelease `"version": "0.1.0-alpha.3"`. Downloaded `.dmg` builds trigger Gatekeeper and require right-click → Open or `xattr -cr /Applications/Meld.app`.
4. **macOS microphone permissions:** Voice recording requires `NSMicrophoneUsageDescription` in `src-tauri/Info.plist` and `com.apple.security.device.audio-input` in `src-tauri/Entitlements.plist`.
5. **Android deferred:** Embedding a live Go engine on Android requires a native Android foreground service to keep WhatsApp and Telegram sockets alive in the background without OS termination; Android builds are deferred until after the macOS alpha stabilizes.
6. **Alpha storage stability:** Local SQLite schema (`meld.db`), `whatsapp.db`, and `telegram.session` formats may change during alpha; users should expect occasional local data resets between breaking alpha releases.
