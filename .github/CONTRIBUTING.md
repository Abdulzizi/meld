# Contributing to Meld

Thanks for helping improve Meld. Read [AGENTS.md](../AGENTS.md) and [BLUEPRINT.md](../BLUEPRINT.md) first so your change fits the project's scope and constraints.

## Scope

Meld is a personal, single-user macOS app running on-device with no server and a 0 USD/month budget. Keep pull requests small, focused, and inside Phase 1 scope unless a plan in `docs/plans/ongoing/` has been approved.

## Prerequisites

- **Go 1.27+** (matches `engine/go.mod`)
- **Rust** (stable toolchain with `aarch64-apple-darwin`)
- **Node.js 26+** and **pnpm 11+**
- **Xcode Command Line Tools** (`xcode-select --install`)

## Dev setup

```sh
git clone https://github.com/Abdulzizi/meld.git
cd meld
pnpm install
pnpm tauri dev
```

### Local Telegram build credentials

Telegram linking requires an `api_id` and `api_hash` when building from source. Create them once at [my.telegram.org](https://my.telegram.org) under **API development tools**, then export them in your shell before building:

```sh
export MELD_TG_API_ID="1234567"
export MELD_TG_API_HASH="your_api_hash_here"
pnpm tauri dev
```

If you previously compiled without those variables, force Rust to re-read them:

```sh
touch src-tauri/src/engine.rs && pnpm tauri dev
```

Never commit `MELD_TG_API_ID`, `MELD_TG_API_HASH`, `.env` files, or local databases.

## Verify before opening a PR

Run all relevant checks locally:

```sh
cd engine && go test ./... && go vet ./... && test -z "$(gofmt -l .)"
cargo check --manifest-path src-tauri/Cargo.toml
cargo test --manifest-path src-tauri/Cargo.toml
pnpm test
pnpm exec vue-tsc --noEmit
pnpm build
```

## Plan workflow

Non-trivial changes (new engine or IPC surface, schema change, migration, multi-file refactor, or multi-session work) require a plan in `docs/plans/ongoing/` and a line in [docs/ROADMAP.md](../docs/ROADMAP.md) before the first code commit. See [docs/plans/README.md](../docs/plans/README.md) for the template and closing checklist.

## Commits and style

- Use [Conventional Commits](https://www.conventionalcommits.org/) (for example `fix(engine): ...`, `feat(app): ...`, `docs(repo): ...`).
- Do **not** include `Co-Authored-By` trailers or AI attribution in commits, PR descriptions, or issues.
- Do not add unnecessary code comments; keep diffs minimal and surgical.
- Do not use em dashes in UI copy or documentation.

## Secret safety check

Before every commit or push, scan your staged diff and file list:

```sh
git diff --cached --name-only
git diff --cached | grep -nEi '/Users/|MELD_TG_API_HASH[":= ]+[A-Za-z0-9]{16,}|MELD_TG_API_ID[":= ]+[0-9]{4,}|ghp_|gho_|github_pat_|AKIA|-----BEGIN' && echo "SECRET SUSPECT: FIX BEFORE COMMIT" || echo "clean"
```

Never commit `.env`, Telegram API credentials, `meld.db`, `whatsapp.db`, `telegram.session`, `media/`, `avatars/`, signing certificates/keystores, or personal local paths.

## Reporting bugs and security issues

- Bugs and feature requests: use the [GitHub issue forms](https://github.com/Abdulzizi/meld/issues/new/choose). For bugs, attach redacted output from **Settings → General → Export diagnostics**.
- Security vulnerabilities: do **not** open a public issue. Follow [SECURITY.md](./SECURITY.md).
