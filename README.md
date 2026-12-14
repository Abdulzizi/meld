# Meld

> [!WARNING]
> **Early Alpha — Fragile Release**
> - Expect bugs, rough edges, and breaking changes between builds.
> - Local database and session formats may change during alpha, requiring you to reset local app data and re-link your accounts.
> - **Account restriction / ban risk:** WhatsApp and Telegram may restrict or ban accounts that use unofficial third-party clients (especially WhatsApp). Use Meld strictly with your own personal account and at your own risk.

Free, 0 USD-budget, open-source personal unified messaging app for macOS combining **WhatsApp** and **Telegram** in one merged feed. Everything runs directly on your Mac with no server, no relay, and no cloud account — built with Tauri v2, Vue 3, Rust, and an embedded Go engine (`whatsmeow`, `gotd/td`, and SQLite).

## Status

- **macOS (Apple Silicon):** Early alpha (`0.1.0-alpha.1`). Direct WhatsApp (QR) and Telegram (phone + code + 2FA) linking, merged chat list, history, text/replies/reactions/edits/deletes, media, voice notes, FTS5 search, categories, and session restore work end-to-end.
- **Android:** Not available yet. Running the embedded Go engine reliably on Android requires a dedicated foreground service for background receive, which is deferred until after the macOS alpha.

## Installing on macOS (GitHub Releases)

Releases are cut from `v*` tags by `.github/workflows/release.yml`. If no release is listed yet, build from source (see below).

1. Download the `.dmg` from [GitHub Releases](https://github.com/Abdulzizi/meld/releases).
2. Open the `.dmg` and drag **Meld.app** to **Applications**.
3. **Bypass macOS Gatekeeper (required for ad-hoc signed releases):**
   Meld is distributed without a paid Apple Developer ID certificate, so macOS will warn that the app cannot be verified on first launch.
   - Option A (Finder): Right-click `/Applications/Meld.app`, choose **Open**, and confirm **Open** (if macOS blocks it under Sequoia/Tahoe, open **System Settings → Privacy & Security** and click **Open Anyway**).
   - Option B (Terminal):
     ```sh
     xattr -cr /Applications/Meld.app
     ```

## Linking accounts

1. Launch Meld. On first start you will see **Link WhatsApp** and **Link Telegram**.
2. **WhatsApp:** Click to generate a QR code, then scan it from WhatsApp on your phone (**Settings → Linked Devices → Link a Device**).
3. **Telegram:** Enter your phone number (with country code), submit the verification code sent to your Telegram app/SMS, and enter your 2FA password if enabled.
4. You can add, check, or unlink accounts anytime from **Settings → Accounts**.

Local data (SQLite history, WhatsApp device store, Telegram session, cached media/avatars) is stored on your Mac at `~/Library/Application Support/org.meld.android/`.

## Building from source (macOS)

Requires **Go 1.27+**, **Rust**, **Node.js**, **pnpm**, and **Xcode Command Line Tools**.

Telegram requires your own API credentials (`api_id` and `api_hash`) from [https://my.telegram.org](https://my.telegram.org). Export them before building so Rust embeds them at compile time:

```sh
export MELD_TG_API_ID="12345678"
export MELD_TG_API_HASH="your_api_hash_here"

pnpm install
pnpm tauri dev
```

To build a release `.app` and `.dmg`:

```sh
pnpm tauri build
```

To run Go engine tests and Rust/UI checks:

```sh
cd engine && go test ./...
cargo check --manifest-path src-tauri/Cargo.toml
pnpm exec vue-tsc --noEmit
```

## Documentation

- [BLUEPRINT.md](./BLUEPRINT.md) — product scope, locked decisions, Phase 2 backlog, risks.
- [docs/ARCHITECTURE.md](./docs/ARCHITECTURE.md) — repository layout, IPC contract, on-disk data paths, security boundaries.
- [docs/ENGINE.md](./docs/ENGINE.md) — C ABI, queries, commands, events, and sync/storage rules for `engine/`.
- [docs/RESEARCH.md](./docs/RESEARCH.md) — pinned Go/Rust/npm versions and platform notes.
- [docs/ROADMAP.md](./docs/ROADMAP.md) — batched work packages, exit checks, and release status.
- [DESIGN.md](./DESIGN.md) — visual and interaction specification.
- [AGENTS.md](./AGENTS.md) — guide for coding agents (constraints, secret safety, commands).

## License

[MIT](./LICENSE)
