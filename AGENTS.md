# AGENTS.md — Meld repo guide

Read order for any session: `docs/ROADMAP.md` (current status + next package) → `docs/ARCHITECTURE.md` → `docs/RESEARCH.md` (pinned versions) → `BLUEPRINT.md` (product scope). Check ROADMAP boxes only after a package's exit check passes.

## Layout

- `src/` Vue 3 + TS UI · `src-tauri/` Rust core (matrix-rust-sdk) · `server/` Docker stack (Tuwunel, Caddy, mautrix bridges, Sygnal, Discord provision-adapter) · `docs/` execution docs.
- Two independent Rust crates (`src-tauri`, `server/provision-adapter`); pnpm for the frontend.

## Hard constraints

- 0 USD/month forever: no paid services, accounts, domains, or store fees. Personal single-user tool; forks run their own stack.
- Phase 1 scope is locked in BLUEPRINT.md — do not build Phase 2 items (multi-account, calls, Megolm E2EE, stickers, polls, UnifiedPush, AI features, etc.).
- Minimal surgical changes; zero speculative abstractions.
- **No code comments** in code/config files (exceptions: shebangs, tool-required directives, license headers).
- Conventional Commits; **never** `Co-Authored-By` or AI attribution in commits/PRs/issues.
- Stop at every milestone gate in ROADMAP.md and wait for maintainer go-ahead.

## Secret safety (repo is PUBLIC)

Never commit: `.env`, real configs with secrets, VPS IPs/SSH keys, bridge `shared_secret` values, `registration*.yaml`, `google-services.json`, `GoogleService-Info.plist`, Firebase service-account JSON, keystores, personal local paths (`/Users/...`), real tailnet hostnames. Templates only: `.env.example`, `*.yaml.example`, `*.toml.example`.

Before every commit/push, grep staged content:

```sh
git diff --cached | grep -nEi '/Users/|shared_secret[":= ]+[A-Za-z0-9]{8,}|ghp_|gho_|github_pat_|AKIA|-----BEGIN|tskey-|cfut_' && echo "SECRET SUSPECT — FIX BEFORE COMMIT" || echo "clean"
```

Also verify staged file list (`git diff --cached --name-only`) contains no gitignored-category files. If anything looks sensitive, ask before pushing.

## Build / verify

Current phase: docs + server stack (Milestone 1). App commands exist from Milestone 2 onward:

```sh
docker compose -f server/docker-compose.yml config     # validate stack
pnpm install && pnpm tauri dev                          # macOS app (M2+)
pnpm tauri android build -- --apk                       # Android APK (M2+)
cargo check --manifest-path src-tauri/Cargo.toml        # Rust core
cargo check --manifest-path server/provision-adapter/Cargo.toml
```

Toolchain (installed 2026-12-07): Rust 1.100.1 + `aarch64-linux-android`, cargo-ndk 4.1.2, JDK 21 via Android Studio JBR (`JAVA_HOME`), NDK 28.2.13676358 (`NDK_HOME`), OrbStack, Tailscale, Xcode 27.2, Node 26/pnpm 11. Env vars live in `~/.zshrc`; new shells pick them up.

After code changes: `git status` + `git diff` to confirm zero unexpected side effects. Re-verify pinned tags (docs/RESEARCH.md) before any version bump.
