# AGENTS.md: Meld repo guide

Read order for any session: `docs/plans/README.md` (plan → execution workflow) → `docs/ROADMAP.md` (current status + next package) → `docs/ARCHITECTURE.md` → `docs/ENGINE.md` → `docs/RESEARCH.md` (pinned versions) → `BLUEPRINT.md` (product scope). Check ROADMAP boxes only after a package's exit check passes.

## Layout

- `src/` Vue 3 + TS UI (`components/chat/` for conversation submodules, `lib/__tests__/` for Vitest) · `src-tauri/` Rust core (`engine.rs` FFI, `local/` state + mapper, `commands/` IPC handlers, `diagnostics.rs`, `build.rs` compiling the Go archive) · `engine/` embedded Go engine (`whatsmeow`, `gotd/td`, `modernc.org/sqlite`) · `.github/workflows/` release automation · `docs/` execution docs.
- One Rust crate (`src-tauri`), one Go module (`engine`), pnpm for the frontend.

## Plans & execution

- Follow [docs/plans/README.md](./docs/plans/README.md). `ROADMAP.md` owns status; a plan in `docs/plans/ongoing/` owns design. Do not duplicate either.
- New engine/API surface, schema change, migration, multi-file refactor, or more than one session: write the plan and add the roadmap line before the first code commit.
- One phase per commit. Tick a phase only after its verify step passes; record which manual checks remain.
- Phase 2 needs an explicit scope override. Stop at every roadmap gate and wait for go-ahead.
- Close by setting `done`, moving the plan to `docs/plans/done/`, and updating the roadmap plus the owning docs.

## Hard constraints

- 0 USD/month forever: no paid services, accounts, domains, or store fees. Personal single-user tool; runs completely on-device with no server.
- Phase 1 scope is locked in `BLUEPRINT.md`. Do not build Phase 2 items (calls, stickers, polls, AI features, etc.) or unsupported networks (Discord) without an approved plan. Multi-account WhatsApp is approved to start after the macOS alpha ([plan](./docs/plans/done/multi-account-whatsapp.md)); Telegram multi-account stays deferred.
- Android builds are deferred past the macOS alpha; do not regenerate `src-tauri/gen/android` unless the task is the Android foreground-service work.
- Minimal surgical changes; zero speculative abstractions.
- **No code comments** in code/config files (exceptions: shebangs, tool-required directives, license headers).
- Conventional Commits; **never** `Co-Authored-By` or AI attribution in commits/PRs/issues.
- Stop at every milestone gate in `ROADMAP.md` and wait for maintainer go-ahead.

## Secret safety (repo is PUBLIC)

Telegram `api_id` and `api_hash` come ONLY from build-time environment variables `MELD_TG_API_ID` and `MELD_TG_API_HASH` (or GitHub Actions secrets in CI). Never commit them to the repository.

Never commit: `.env`, Telegram API credentials (`MELD_TG_API_ID`, `MELD_TG_API_HASH`), local engine data (`meld.db`, `whatsapp.db`, `telegram.session`, `media/`, `avatars/`), signing certificates/keystores, or personal local paths (`/Users/...`).

Before every commit/push, grep staged content:

```sh
git diff --cached | grep -nEi '/Users/|MELD_TG_API_HASH[":= ]+[A-Za-z0-9]{16,}|MELD_TG_API_ID[":= ]+[0-9]{4,}|ghp_|gho_|github_pat_|AKIA|-----BEGIN' && echo "SECRET SUSPECT: FIX BEFORE COMMIT" || echo "clean"
```

Also verify staged file list (`git diff --cached --name-only`) contains no gitignored-category files. If anything looks sensitive, ask before pushing.

## Build / verify

```sh
cd engine && go test ./...                             # Go engine unit + store tests
cargo check --manifest-path src-tauri/Cargo.toml       # Rust typecheck + C archive link
cargo test --manifest-path src-tauri/Cargo.toml        # Rust unit tests
cargo build --manifest-path src-tauri/Cargo.toml       # full Rust + Go engine build
pnpm test                                              # Vitest frontend unit tests
pnpm exec vue-tsc --noEmit                             # TypeScript / Vue typecheck
pnpm install && pnpm tauri dev                         # macOS dev app
pnpm tauri build                                       # macOS release .app + .dmg
```

Set `MELD_TG_API_ID` and `MELD_TG_API_HASH` in your shell before running `cargo build`, `pnpm tauri dev`, or `pnpm tauri build` if you want Telegram linking enabled in the binary.

Toolchain (verified 2026-12-23): Go 1.27.3, Rust 1.100.1 (`aarch64-apple-darwin`), Xcode 27.2, Node 26.12 / pnpm 11.9.

After code changes: `git status` + `git diff` to confirm zero unexpected side effects. Re-verify pinned versions (`docs/RESEARCH.md`) before any dependency bump.
