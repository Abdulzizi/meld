# Meld

Minimal unified messaging client for macOS and Android (WhatsApp, Telegram, Discord in one merged feed), built with Tauri v2, Vue 3, Rust (`matrix-rust-sdk`), and Matrix / `mautrix` bridges.

## Status

Planning / pre-Milestone 1. Phase 1 targets personal daily use on a single VPS; long-term direction is a phased Hosted SaaS. Built in public.

## Stack

- **Client:** Tauri v2 (macOS + Android), Vue 3 + TypeScript
- **Matrix Core:** Rust `matrix-rust-sdk` with MSC4186 Simplified Sliding Sync and SQLite cache
- **Backend:** Matrix homeserver (Tuwunel / Continuwuity) + `mautrix` bridges (`mautrix-whatsapp`, `mautrix-telegram`, `mautrix-discord`)
- **Push & TLS:** Sygnal + FCM for Android push, Caddy for auto-TLS

## Documentation

See [BLUEPRINT.md](./BLUEPRINT.md) for the full architecture, locked decisions, Phase 1 milestones, and Phase 2 Hosted SaaS requirements.

## Disclaimer

Third-party bridge logins (such as unofficial WhatsApp and Discord protocols) may violate those platforms' Terms of Service and carry account-ban risk.
