# Telegram QR login

Status: done · Opened 2026-12-14 · Closed 2026-12-14 · Phase 1 linking · macOS alpha

## Goal

Add QR linking for Telegram as an extra option in the existing logged-out panel. Users scan a `tg://login` QR with the Telegram app on their phone and are linked without typing a phone number or code. The phone → code → 2FA flow stays exactly as it is today, and only one linking method can run at a time.

## Decisions

| Decision | Choice |
| :--- | :--- |
| Default panel | QR first, a visible toggle switches to the phone form |
| Scan window | 3 minutes, then `logged_out` with "QR pairing timed out" |
| QR renderer | Extract `src/components/QrCode.vue` and switch WhatsApp to it in the same PR |
| Concurrency | Starting either method cancels the other |
| Sign-up | Not supported over QR, unchanged |

## Non-goals

- No account sign-up or registration.
- No removal, reordering, or restyling of the phone/code/2FA path.
- No Rust bridge changes: `engine_event` already forwards unknown event types, and `src-tauri/src/local/mod.rs` ignores them.
- No new Go or npm dependencies. `qrlogin` is part of gotd v0.179.0; `uqr` is already installed.
- No Android work.

## Behavior

```
logged_out --tg_qr_login--> pairing --scan--> [wait_password] --> connected
                              |                    |
                              +-- cancel/timeout --+--> logged_out

logged_out --tg_login{phone}--> connecting --> wait_code --> [wait_password] --> connected
```

- `pairing` means a QR is on screen. Telegram tokens live about 30 seconds, so every refresh emits a new `tg_qr` event and the UI redraws.
- Accounts with 2FA reuse the existing `wait_password` state and `tg_password` command; gotd runs `auth.checkPassword` through `qrlogin.Options.Password`.
- Both entry points call `cancelRunAndWait()` before starting, so the two methods can never run concurrently.
- Cancel keeps using `tg_logout`, which already removes the session file and update state.
- Errors and timeouts land in the existing run-error path: `logged_out` plus an event, with the phone toggle immediately available.

New engine surface:

| Kind | Value |
| :--- | :--- |
| Command | `{"cmd":"tg_qr_login"}` (no fields) |
| Event | `{"type":"tg_qr","url":"tg://login?token=..."}` |
| New states | none; reuses `pairing`, `wait_password`, `logged_out`, `connected` |

Sizing: `tg://login?token=` plus a ~356-byte token is roughly 490 characters. With `uqr` that is 77 modules at ECC L and 85 at ECC M, against about 57 for the WhatsApp test payload. Render at 240 px with ECC L so a phone camera reads it at arm's length.

## Engine work

All paths under `engine/internal/core/`.

### 1. Command and event

- `types.go`: add `EventTGQR{Type string, URL string}` with tags `type`/`url` beside `EventWAQR`; map `url` to `URL`.
- `types.go`: accept `tg_qr_login` in `ParseCommand` with no required fields.
- `engine.go`: add a case beside `tg_login` calling `t.tg.loginQR()`.

### 2. QR run mode

- `telegram.go`: add `loginQR()` beside `login()` with the same API-credentials guard, then `cancelRunAndWait()` and a QR start.
- Replace `startClient(phone string, autoOnly bool)` with a mode enum: `tgRunAuto`, `tgRunPhone`, `tgRunQR`. Auto keeps the session-restore path, phone keeps `auth.NewFlow`, QR takes the new branch.
- QR branch inside `client.Run`, replacing the `auth.NewFlow` block only for that mode:

```go
qrCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
defer cancel()
q := qrlogin.NewQR(client.API(), t.apiID, t.apiHash, qrlogin.Options{
	Migrate:  client.MigrateTo,
	Password: passwordCallback,
})
t.setState("pairing", "")
_, err := q.Auth(qrCtx, loggedIn, func(_ context.Context, tok qrlogin.Token) error {
	t.emit(EventTGQR{Type: "tg_qr", URL: tok.URL()})
	return nil
})
```

- `passwordCallback` sets `wait_password` and reads `passCh`, mirroring `tgAuthenticator.Password`.
- Map `context.DeadlineExceeded` from `Auth` to a "QR pairing timed out" error so the run-error path is readable.
- After `Auth` succeeds, the existing `Self` → `UpsertTGPeer` → `connected` → `gaps.Run` sequence runs unchanged, so history sync and session restore keep working.

### 3. Login-token routing

`telegram.Options.UpdateHandler` is immutable after `NewClient`, and `updates.Manager` does not implement `OnLoginToken`. Add a small router at the client construction site:

- `OnLoginToken(h tg.LoginTokenHandler)` forwards to the existing `tg.UpdateDispatcher`.
- `Handle(ctx, u)` routes containers that carry `*tg.UpdateLoginToken` to the dispatcher only; everything else goes to `gaps` only.
- Forwarding a container to both would dispatch messages twice, because `gaps` already hands updates to the same dispatcher. Route exclusively, and cover it with the unit test below.

Without the router, QR still works, but the UI waits up to 30 seconds for the token to expire before showing success.

### 4. Session hygiene

Before constructing the client in QR mode, when not connected: remove `telegram.session` and call `store.ClearTGUpdateState()`. A cancelled `password_pending` session would otherwise skip the QR and jump straight to a password prompt on the next attempt.

### 5. Logging

Never log the token URL. It only travels through the event callback.

## UI work

| File | Change |
| :--- | :--- |
| `src/lib/ipc.ts` | `{cmd:"tg_qr_login"}` in `EngineCommand`; `{type:"tg_qr";url:string}` in `EngineEvent` |
| `src/lib/engineAccounts.ts` | `telegram.qrCode`, set on `tg_qr`, cleared on `tg_state` `connected`/`logged_out` |
| `src/components/QrCode.vue` | New. Vector builder moved from `LinkWhatsApp.vue`; props `value`, `size`, `ecc`, `label` |
| `src/components/LinkWhatsApp.vue` | Use `QrCode.vue`, same visuals |
| `src/components/LinkTelegram.vue` | `qrCode?` prop, `start-qr` emit, `mode` ref defaulting to `"qr"`, two-way toggle in `logged_out`, `pairing` branch with the QR panel; phone/code/2FA branches untouched |
| `src/components/LoginView.vue`, `src/components/AccountsModal.vue` | Pass `:qr-code`, wire `@start-qr` to `tg_qr_login` |

Copy for `pairing`: "Open Telegram → Settings → Devices → Link Desktop Device" and "QR code refreshes automatically." Do not say "scan with your camera": `tg://` links only open inside Telegram.

Toggle: an accessible two-option control (radio group or buttons with `aria-pressed`), not a bare div with a click handler. Phone stays one click away at all times.

## Phases

- [x] **P1 Engine flow** — event, command, mode enum, `qrlogin.Auth`, timeout, session hygiene, router.
  - Verify: `cd engine && go test ./...`.
- [x] **P2 Engine tests** — `tg_qr_login` parse case; router table test (login token reaches the dispatcher and not `gaps`; a normal update reaches `gaps` and not the dispatcher).
  - Verify: `cd engine && go test ./...` and `go test -race ./...`.
- [x] **P3 Types and store** — `ipc.ts`, `engineAccounts.ts`.
  - Verify: `pnpm exec vue-tsc --noEmit`.
- [x] **P4 UI** — `QrCode.vue`, `LinkWhatsApp.vue` swap, `LinkTelegram.vue` toggle and QR panel, both parents.
  - Verify: manual QR scan on a real phone, plus the WhatsApp panel unchanged.
  - Note: implementation and `vue-tsc` pass; the real-phone scan stays manual.
- [x] **P5 Docs** — `docs/ENGINE.md` command and event tables, `docs/ROADMAP.md` item, any "phone, code, 2FA" wording in `BLUEPRINT.md` or `docs/ARCHITECTURE.md`.
  - Verify: `grep -rn "phone, code, 2FA" .` returns only intended mentions.
- [x] **P6 Full verify and hand-off** — `go test ./...`, `vue-tsc`, `cargo check`, `git status`/`git diff` review; move this file to `docs/plans/done/` once every acceptance criterion passes.
  - Automated 2026-12-14: `go test ./...`, `go test -race ./...`, `gofmt` on touched files, `go vet`, `pnpm exec vue-tsc --noEmit`, and `cargo check` pass. `gofmt -l .` still flags the pre-existing `events.go`; untouched.
  - Closed 2026-12-14 on maintainer request after the automated checks passed. Real-phone checks (scan, stale token, 2FA and wrong password, 3-minute timeout, cancel at QR/password, phone-after-QR-cancel, relaunch restore, WhatsApp panel visual) remain manual.

## Acceptance criteria

- Fresh install, QR path, no 2FA: linked in under 30 seconds with zero typing.
- Account with 2FA: QR → password prompt → connected; a wrong password shows an error and allows retry or cancel.
- Phone path unchanged: phone → code → (2FA) → connected, same copy and states as today.
- QR refreshes on its own; scanning a stale token leaves the app in `pairing` with no crash.
- Cancel during `pairing` or `wait_password` returns to `logged_out`, removes the session file, and a following phone link works.
- Starting phone while QR is shown cancels QR, and the reverse; no two runs, no duplicate `connected`.
- Relaunch restores the linked session through the normal auto path.
- Multi-account flow from settings behaves the same as first launch.
- `go test ./...`, `go test -race ./...`, `pnpm exec vue-tsc --noEmit`, `cargo check --manifest-path src-tauri/Cargo.toml` pass.
- No new dependencies; no secrets, session files, or local paths in the diff.

## Test matrix

| Case | Expected |
| :--- | :--- |
| QR, no 2FA | `pairing` → `connected`, chats sync |
| QR, 2FA | `pairing` → `wait_password` → `connected` |
| QR, wrong password | error event, state stays usable, retry works |
| QR, 3-minute timeout | `logged_out`, "QR pairing timed out" |
| Stale QR scanned | no change, new token still valid |
| Cancel at QR | `logged_out`, session file gone |
| Cancel at password | `logged_out`, next QR starts clean |
| Phone link after QR cancel | full phone flow works |
| Relaunch after QR link | auto-connect, no QR shown |
| WhatsApp linking | identical to before the `QrCode.vue` swap |

## Risks

| Risk | Mitigation |
| :--- | :--- |
| Duplicate message delivery through the router | exclusive routing plus the router unit test |
| Dense QR fails to scan | 240 px, ECC L, verify on a real phone at arm's length |
| Stale `password_pending` session | delete session file at QR start; `tg_logout` on cancel |
| Telegram rejects `exportLoginToken` for an account | error surfaces, phone toggle stays available |
| Token URL leaks into logs | emit only, never log |
| `QrCode.vue` swap regresses WhatsApp | separate commit for the swap, visual check of both panels |

## Commit plan

Conventional Commits, no AI attribution.

1. `feat(engine): telegram qr login command and event`
2. `test(engine): cover telegram qr login token routing`
3. `refactor(ui): extract shared qr code renderer`
4. `feat(ui): telegram qr linking option`
5. `docs: document telegram qr login`
