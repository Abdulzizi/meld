# Meld

Free, 0 USD-budget, open-source personal unified messaging client for macOS and Android (WhatsApp, Telegram, Discord in one merged feed), built with Tauri v2, Vue 3, Rust (`matrix-rust-sdk`), and Matrix / `mautrix` bridges.

Built as a personal tool in public on GitHub — fork it and run your own private instance.

## Status

Research complete (2026-12-07); execution docs in place. Next: Milestone 1, package 1.1 — Docker stack scaffold (see [docs/ROADMAP.md](./docs/ROADMAP.md)).

## Stack

- **Client:** Tauri v2 (macOS + Android), Vue 3 + TypeScript
- **Matrix Core:** Rust `matrix-rust-sdk` with MSC4186 Simplified Sliding Sync and SQLite cache
- **Backend:** Self-hosted Matrix (**Tuwunel v2.1.0**, Synapse fallback) + `mautrix` bridges (`mautrix-whatsapp`, `mautrix-telegram`, `mautrix-discord` + server-side provisioning adapter)
- **Push & Transport:** Sygnal + FCM for Android push, Tailscale Serve / Caddy for auto-HTTPS

## 0 USD Setup Model

- **Host:** Portable `docker-compose.yml` running on your Mac (with Tailscale free tier MagicDNS + `tailscale serve` auto-HTTPS), or moved onto a spare Linux machine, Raspberry Pi, or free-tier cloud VM for 24/7 sync.
- **Android Push:** Firebase Spark free tier (0 USD) + Sygnal — each user/forker plugs in their own free Firebase config.
- **Releases:** Free GitHub Actions + GitHub Releases for macOS `.dmg` and sideloaded Android `.apk`.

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
