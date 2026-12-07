# Meld

Free, 0 USD-budget, open-source personal unified messaging client for macOS and Android (WhatsApp, Telegram, Discord in one merged feed), built with Tauri v2, Vue 3, Rust (`matrix-rust-sdk`), and Matrix / `mautrix` bridges.

Built as a personal tool in public on GitHub — fork it and run your own private instance.

## Status

Milestone 1 done for WhatsApp and Telegram (Tuwunel + Caddy + Tailscale + WA/TG bridges + Sygnal; Discord on hold). Milestone 2 macOS core and 2-pane UI done; Android build added in package 2.3 (see [docs/ROADMAP.md](./docs/ROADMAP.md)).

## Stack

- **Client:** Tauri v2 (macOS + Android), Vue 3 + TypeScript
- **Matrix Core:** Rust `matrix-rust-sdk` with MSC4186 Simplified Sliding Sync and SQLite cache
- **Backend:** Self-hosted Matrix (**Tuwunel v2.1.0**, Synapse fallback) + `mautrix` bridges (`mautrix-whatsapp`, `mautrix-telegram`, `mautrix-discord` + server-side provisioning adapter)
- **Push & Transport:** Sygnal + FCM for Android push, Tailscale Serve / Caddy for auto-HTTPS

## 0 USD Setup Model

- **Host:** Portable `docker-compose.yml` running on your Mac (with Tailscale free tier MagicDNS + `tailscale serve` auto-HTTPS), or moved onto a spare Linux machine, Raspberry Pi, or free-tier cloud VM for 24/7 sync.
- **Android Push:** Firebase Spark free tier (0 USD) + Sygnal — each user/forker plugs in their own free Firebase config.
- **Releases:** Free GitHub Actions + GitHub Releases for macOS `.dmg` and sideloaded Android `.apk`.

## Building locally

### macOS

Requires Rust, Node, pnpm, and Xcode Command Line Tools.

```sh
pnpm install
pnpm tauri dev
```

### Android

Requires the `aarch64-linux-android` Rust target (`rustup target add aarch64-linux-android`), JDK 21 (`JAVA_HOME`), Android SDK (`ANDROID_HOME`), and Android NDK (`NDK_HOME`).

Debug APK:

```sh
pnpm tauri android build --apk --target aarch64 --debug
```

Release APK:

```sh
pnpm tauri android build --apk --target aarch64
```

Install the generated APK from `src-tauri/gen/android/app/build/outputs/apk/` via `adb install` or sideloading. With Tailscale active on your phone and `tailscale serve` running on the host, sign in using your `https://<host>.<tailnet>.ts.net` homeserver URL.

## Documentation

- [BLUEPRINT.md](./BLUEPRINT.md) — product scope, locked decisions, milestones, Phase 2 ideas.
- [docs/RESEARCH.md](./docs/RESEARCH.md) — pinned image/crate/package versions, provisioning API maps, verification dates (2026-12-07).
- [docs/ARCHITECTURE.md](./docs/ARCHITECTURE.md) — directory layout, proxy topology, Discord adapter contract, IPC DTOs, push sequence.
- [docs/ROADMAP.md](./docs/ROADMAP.md) — batched work packages, exit checks, stop gates; single source of execution status.
- [AGENTS.md](./AGENTS.md) — guide for coding agents (constraints, secret safety, commands).

## License

[MIT](./LICENSE)

## Disclaimer

- Third-party bridge logins (such as unofficial WhatsApp and Discord protocols) may violate those platforms' Terms of Service and carry account-ban risk. Run bridges strictly for your own personal account and at your own risk.
- macOS release builds are unsigned (no paid Apple Developer certificate), so macOS Gatekeeper may require right-click → Open or `xattr -cr` unless built locally from source.
