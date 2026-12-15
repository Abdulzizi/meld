# Menu-bar lifecycle

Status: done · Opened 2026-12-14 · Closed 2026-12-15 · M1-M2 landed, manual tray and login-item checks passed · maintainer-approved 2026-12-14
Roadmap: [Current status](../../ROADMAP.md); Phase 1 polish, does not add a messaging surface.

## Goal

Keep Meld receiving while its window is closed. Closing the window hides it and leaves the engine running; a menu-bar icon shows it again or quits for real. A Settings toggle makes Meld start at login, so the app is already connected when the Mac wakes.

## Decisions

| Decision | Choice |
| :--- | :--- |
| Tray presence | Always present while the process runs, one icon with "Show Meld" and "Quit Meld" |
| Close button | Hides the main window; the process and engine keep running |
| Dock icon | Stays visible. Rejected: switching to an accessory activation policy, which removes the Dock icon and the app menu, and surprises Cmd+Tab users |
| Quit | Only explicit quit paths exit: tray "Quit Meld", Cmd+Q, or the app menu. All stop the engine |
| Launch at login | Opt-in Settings toggle, default off, implemented with the OS login item (LaunchAgent) |
| Autostart source of truth | Read from the OS through the plugin on each settings open; no duplicate flag in `folders.json` |

## Non-goals

- Background receive while the app is fully quit (macOS launch agents do not restart an exited app).
- A dock-less menu-bar-only mode, notification center redesign, or badge sync.
- Android foreground service; still deferred.
- Multiple windows or a floating mini player.

## Context

- `src-tauri/Cargo.toml:14` pins `tauri = "2.13.0"` with no features; the tray API needs the `tray-icon` feature.
- `src-tauri/src/lib.rs:10-72` builds the app, starts the engine in `setup`, and handles only `RunEvent::Exit`.
- `src-tauri/capabilities/default.json` grants `core:default`, `audio-recorder:default`, and `notification:default`; the autostart plugin needs its own permission.
- Tauri 2 docs (checked 2026-12-14): `TrayIconBuilder` with `MenuBuilder`, `on_menu_event`, and `on_tray_icon_event`; `WindowEvent::CloseRequested { api, .. }` supports `api.prevent_close()`.
- tauri-plugin-autostart v2 (checked 2026-12-14): `Builder::new().macos_launcher(MacosLauncher::LaunchAgent)`, `ManagerExt::autolaunch()` with `enable`/`disable`/`is_enabled`, default permission `autostart:default`.
- The alpha runs through an ad-hoc signature; macOS may require approving the login item in System Settings → General → Login Items the first time.

## Design

### Tray and window lifecycle

- Enable `tray-icon` on the `tauri` crate; no `tauri.conf.json` tray block, the icon comes from `app.default_window_icon()`.
- Build the tray in `setup`: menu items `show` ("Show Meld") and `quit` ("Quit Meld").
  - `show` / left-click on the icon: unminimize, show, focus the `main` window.
  - `quit`: `app.exit(0)`, which reaches `RunEvent::Exit` and stops the engine.
- Window event: `CloseRequested` on `main` calls `api.prevent_close()` and `hide()`. The process keeps the engine, tray, and notifications alive.
- `RunEvent::Reopen` (Dock click) shows and focuses the window again.
- Cmd+Q and the app menu still quit because they do not raise `CloseRequested`.

### Launch at login

- Register `tauri_plugin_autostart::init(MacosLauncher::LaunchAgent, None)`.
- IPC: `autostart_enabled() -> bool` and `set_autostart(enabled: bool)`, both thin wrappers around `app.autolaunch()`.
- Settings → General gains a "Startup" section with a switch, the current OS state, and a hint that the first enable may need approval in Login Items.
- The toggle reflects `is_enabled()` whenever Settings opens; failures surface as a toast and leave the switch unchanged.

## Phases

- [x] **M1 Tray and close-to-tray** — tray icon, menu, hide on close, reopen, quit.
  - Files: `src-tauri/Cargo.toml`, `src-tauri/src/lib.rs`.
  - Verify: `cargo check --manifest-path src-tauri/Cargo.toml`; `pnpm tauri dev` manual close/reopen/quit pass.
  - Exit: closing the window leaves the app running and connected; the tray reopens it; Quit terminates the process and the engine.
  - Note: tray uses the app icon, "Show Meld"/"Quit Meld" menu on right-click, left-click restores; `CloseRequested` hides, macOS `Reopen` restores, and quit still reaches `RunEvent::Exit` -> `engine::stop()`. `cargo check` passes; the close/reopen/quit pass is manual.

- [x] **M2 Launch at login** — plugin, commands, IPC, Settings toggle.
  - Files: `src-tauri/Cargo.toml`, `src-tauri/src/lib.rs`, `src-tauri/src/commands/mod.rs`, `src-tauri/capabilities/default.json`, `src/lib/ipc.ts`, `src/components/SettingsModal.vue`.
  - Verify: `cargo check --manifest-path src-tauri/Cargo.toml`; `pnpm exec vue-tsc --noEmit`; manual enable → sign out/in → disable.
  - Exit: the toggle enables and disables the login item, survives an app restart, and the Settings switch matches the OS state.
  - Note: `tauri-plugin-autostart 2.7.0` with `MacosLauncher::LaunchAgent`; `autostart_enabled`/`set_autostart` wrap `app.autolaunch()`; Settings → General → Startup reads the OS state each open and toasts on failure. `autostart:default` is the only new permission. M1 and M2 share the same builder chain, so they landed in one commit.

## Verification status (2026-12-14)

Automated and passing: `cargo check --manifest-path src-tauri/Cargo.toml`, `cargo test --manifest-path src-tauri/Cargo.toml` (11 tests), `pnpm exec vue-tsc --noEmit`, secret/path grep. No Rust unit test covers the tray or the login item; both are OS integrations.

Manual checks passed (maintainer, 2026-12-15):
- Close hides the window while the process, engine, and notifications keep running.
- Tray left-click / "Show Meld" and Dock `Reopen` restore focus; "Quit Meld" and Cmd+Q exit and stop the engine exactly once.
- Enable launch at login, relaunch, confirm the switch stays on; sign out/in to confirm the LaunchAgent; disable and confirm removal.
- Tray icon contrast in light and dark menu bars.

## Acceptance criteria

- Closing the main window keeps Meld in the menu bar and the engine connected; an incoming message still notifies.
- Tray "Show Meld" and a Dock click restore the window with focus.
- Tray "Quit Meld" and Cmd+Q exit fully; no process remains and the engine closes cleanly.
- "Launch at login" is off by default, turns on and off from Settings, and the OS state matches the switch after reopening Settings.
- No new permissions are requested beyond the autostart default.

## Risks

1. **Ad-hoc signature and Login Items.** macOS may block or require approval; the Settings hint tells the user where to look, and the switch stays truthful to `is_enabled()`.
2. **Updates move the app bundle.** The login item stores the current path; after replacing the `.app` the user may need to re-enable. Record this in release notes if it is observed.
3. **Hidden window confusion.** Notifications still bring the app forward; without them a hidden app can look quit. The tray presence is the signal, and Quit stays explicit.
4. **Tray icon contrast.** The default app icon is full color; check it in light and dark menu bars before release, and switch to a template image if it reads poorly.
5. **Engine stop ordering.** Quit now happens from a tray callback instead of the window close path; verify `RunEvent::Exit` still fires and `engine::stop()` runs exactly once.
