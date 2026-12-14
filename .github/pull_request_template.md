## Summary

<!-- What changed and why, in a few sentences. Link the issue if there is one. -->

## Scope

- [ ] Fits Phase 1 scope in `BLUEPRINT.md` (no Phase 2 features, no unsupported networks)
- [ ] Small, surgical diff with no speculative abstractions
- [ ] No secrets, `.env` files, credentials, or local engine data committed
- [ ] Conventional Commit message, no AI attribution

## Verification

- [ ] `cd engine && go test ./...`
- [ ] `cargo check --manifest-path src-tauri/Cargo.toml`
- [ ] `pnpm exec vue-tsc --noEmit`
- [ ] Manually exercised the affected screen or command

## Screenshots

<!-- Optional, for UI changes. Redact phone numbers and message contents you do not want public. -->
