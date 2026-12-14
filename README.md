<p align="center">
  <img src="./docs/assets/hero.png" alt="Meld: WhatsApp and Telegram in one private inbox, running entirely on your Mac" width="100%" />
</p>

# Meld

<p>
  <img alt="Platform: macOS Apple Silicon" src="https://img.shields.io/badge/platform-macOS%20Apple%20Silicon-1C1C1E?logo=apple&logoColor=white" />
  <img alt="Status: early alpha" src="https://img.shields.io/badge/status-early%20alpha-D97706" />
  <img alt="CI" src="https://github.com/Abdulzizi/meld/actions/workflows/ci.yml/badge.svg" />
  <img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-2EA44F" />
  <img alt="Stack: Tauri, Rust, Go" src="https://img.shields.io/badge/stack-Tauri%20%C2%B7%20Rust%20%C2%B7%20Go-0A6CE0" />
</p>

Meld is a free, open-source macOS app that puts **WhatsApp** and **Telegram** in one merged inbox. It runs entirely on your Mac: no server, no relay, no cloud account, no subscription.

Unlike webview wrappers, Meld talks to both networks directly through an embedded Go engine (`whatsmeow` and `gotd/td`) linked into a Tauri/Rust core. Chats, history, media, search, and sessions stay in a local SQLite database.

> [!WARNING]
> **Early alpha, and unofficial clients carry account risk.**
> - Expect bugs, rough edges, and breaking changes between builds. Local data and sessions may need a reset during alpha.
> - WhatsApp and Telegram may restrict or ban accounts that use unofficial third-party clients (especially WhatsApp). Use Meld with your own personal account, at your own risk.

## Features

| Feature | What it does |
| :--- | :--- |
| One inbox | WhatsApp and Telegram chats merged in a single two-pane window, with network badges and filter pills. |
| Chat parity | Text, quote-replies, mentions with `@` member suggestions, reactions, edits, deletes, images, video, files, voice notes, read receipts, and typing indicators. |
| Local search | SQLite FTS5 across every message on both networks. |
| On-device by design | Messages, sessions, and media live in your app data directory. Nothing is sent to a Meld server. |
| Custom categories | Local folders, pin/mute/archive, and unread filters. |
| Native macOS feel | Apple Messages-style layout, with light and dark themes that follow the system. |

Android is planned after the macOS alpha and needs a foreground service for background receive; see [docs/ROADMAP.md](./docs/ROADMAP.md).

## Install (macOS, Apple Silicon)

1. Download the latest `.dmg` from [Releases](https://github.com/Abdulzizi/meld/releases). If no release is listed yet, [build from source](#build-from-source).
2. Open the `.dmg` and drag **Meld.app** into **Applications**.
3. **Bypass Gatekeeper (required for ad-hoc signed builds).** Meld is distributed without a paid Apple Developer ID certificate, so macOS warns on first launch:
   - Finder: right-click `Meld.app` → **Open** → **Open**. If macOS still blocks it, use **System Settings → Privacy & Security → Open Anyway**.
   - Terminal: `xattr -cr /Applications/Meld.app`
4. Launch Meld and link your accounts:
   - **WhatsApp**: scan the QR code from **WhatsApp → Settings → Linked Devices → Link a Device**.
   - **Telegram**: scan the QR code from **Telegram → Settings → Devices → Link Desktop Device**, or switch to phone number and enter the login code plus your 2FA password if enabled.

Official releases ship with the Telegram API credentials baked in, so installing requires no API setup. Only local source builds need your own credentials (see below).

## Build from source

Requires **Go 1.27+**, **Rust**, **Node.js 26+**, **pnpm**, and **Xcode Command Line Tools**.

```sh
git clone https://github.com/Abdulzizi/meld.git
cd meld
pnpm install
pnpm tauri dev
```

Telegram needs an `api_id` and `api_hash` for local builds. Create them once at [my.telegram.org](https://my.telegram.org) → **API development tools**, then export them in the shell that runs the build:

```sh
export MELD_TG_API_ID="1234567"
export MELD_TG_API_HASH="your_api_hash_here"
pnpm tauri dev
```

To produce a release `.app` and `.dmg`:

```sh
pnpm tauri build
```

Verify the code:

```sh
cd engine && go test ./...
cargo check --manifest-path src-tauri/Cargo.toml
pnpm exec vue-tsc --noEmit
```

## Troubleshooting

| Symptom | Fix |
| :--- | :--- |
| “Meld is damaged and can’t be opened” | Ad-hoc signing triggers Gatekeeper: right-click → **Open**, or run `xattr -cr /Applications/Meld.app` |
| Telegram says API credentials are required | You are running a local build without `MELD_TG_API_ID` / `MELD_TG_API_HASH`; export them and rebuild (`touch src-tauri/src/engine.rs && pnpm tauri dev`), or install an official release |
| Telegram linking fails after a rebuild | Confirm the variables are in the same shell (`echo "$MELD_TG_API_ID"`) and force a recompile as above |
| No release is available | Releases are cut from `v*` tags; build from source until one is published |
| Vite says another dev process holds port 1420 | Stop the old `pnpm tauri dev` session, or find the owner with `lsof -nP -iTCP:1420 -sTCP:LISTEN` |

## Privacy and security

- **No Meld backend.** Protocol traffic goes straight from your Mac to WhatsApp and Telegram. Meld sends no telemetry, analytics, or crash reports.
- **Local data** lives in `~/Library/Application Support/org.meld.app/` (engine database, device store, Telegram session, cached media and avatars).
- **Secrets** are build-time only (`MELD_TG_API_ID`, `MELD_TG_API_HASH`) and never committed.
- Found a security issue? Please follow [SECURITY.md](./SECURITY.md) instead of opening a public issue.

## Documentation

- [BLUEPRINT.md](./BLUEPRINT.md): product scope, locked decisions, risks.
- [docs/ARCHITECTURE.md](./docs/ARCHITECTURE.md): repository layout, IPC contract, data paths.
- [docs/ENGINE.md](./docs/ENGINE.md): C ABI, queries, commands, events for the Go engine.
- [docs/ROADMAP.md](./docs/ROADMAP.md): status, remaining Phase 1 gaps, release plan.
- [docs/plans/README.md](./docs/plans/README.md): plan → execution workflow, statuses, and plan template.
- [docs/RESEARCH.md](./docs/RESEARCH.md): pinned versions and platform notes.
- [docs/RELEASING.md](./docs/RELEASING.md): how maintainers cut a plug-and-play release.
- [DESIGN.md](./DESIGN.md): visual system and interaction spec (hero source: [design/meld-hero.figcraft](./design/meld-hero.figcraft)).
- [AGENTS.md](./AGENTS.md): coding-agent guide and repo rules.

## Contributing

Issues and pull requests are welcome. Keep changes small and on scope, run the checks above, and never commit credentials, `.env` files, or local engine data. Commits follow Conventional Commits with no AI attribution; see [AGENTS.md](./AGENTS.md).

## License

[MIT](./LICENSE)
