# Security Policy

Meld is an early-alpha, single-user, on-device app. Only the latest release and the `main` branch receive fixes.

## Reporting a vulnerability

**Please do not open a public issue for a security problem.**

Use GitHub's private vulnerability reporting: [github.com/Abdulzizi/meld/security/advisories/new](https://github.com/Abdulzizi/meld/security/advisories/new).

Include:

- what the issue is and its impact,
- steps to reproduce (or a proof of concept),
- the Meld version and macOS version,
- relevant logs or console output **with secrets removed**.

This is a volunteer project without a bounty budget. Reports are acknowledged on a best-effort basis, and fixes ship in a normal release.

## Scope

In scope:

- Tauri IPC commands and the Rust ↔ Vue boundary,
- the Go engine C ABI, SQLite store, and media/avatar handling,
- credential injection (`MELD_TG_API_ID`, `MELD_TG_API_HASH`) and the release workflow,
- local data handling and anything that could leak a session to another process or the network.

Out of scope:

- WhatsApp or Telegram restricting or banning accounts for using unofficial clients (see the warning in the README),
- vulnerabilities in upstream libraries (`whatsmeow`, `gotd/td`, Tauri, SQLite) that are already tracked upstream,
- Gatekeeper warnings caused by ad-hoc signing,
- data loss during alpha upgrades.

## Hardening controls

- Production webviews run under a strict Content Security Policy (`src-tauri/tauri.conf.json`).
- The webview can call only allowlisted auth/status engine commands (`engine_command`); raw command execution is internal to Rust.
- File uploads (`send_media`) require canonical containment inside `upload_tmp/`, media reads (`query_media_file`) require canonical containment inside `engine/{media,avatars}/`, Finder reveals are confined to Downloads and app data, and downloaded filenames strip leading dots.
- App data directories and sensitive local files (`meld.db`, `whatsapp.db`, `telegram.session`, `folders.json`, staged uploads) use `0700`/`0600` permissions on Unix.
- Signing out wipes in-memory and `localStorage` drafts and recent emojis.
- Diagnostics exports redact home paths, long digit runs, email addresses, and `@username` handles.

## Known limitations

- **Unofficial clients carry ban risk.** This is a product risk accepted by every user, not a vulnerability.
- **Data at rest is not encrypted.** `meld.db`, `whatsapp.db`, `telegram.session`, and cached media are protected only by your macOS user account; database encryption is a Phase 2 item.
- **Official builds embed a shared Telegram `api_id` / `api_hash`.** Anyone can extract them from the binary. They identify the Meld application, not your account, but they should not be reused for a different app. Extract only for inspection, never to impersonate Meld builds.
- **There is no auto-update yet.** Verify that a `.dmg` comes from this repository's Releases page before installing.

## Handling secrets in reports

Never paste any of the following into an issue, PR, or discussion:

- `MELD_TG_API_ID`, `MELD_TG_API_HASH`, or any value from `my.telegram.org`,
- phone numbers, login codes, 2FA passwords, or QR payloads,
- `whatsapp.db`, `telegram.session`, `meld.db`, or media/avatar caches,
- signing certificates, keystores, or `.env` files.

If you accidentally expose a credential, rotate or delete it at the provider (for Telegram, delete the app on my.telegram.org) and mention it in the private report.
