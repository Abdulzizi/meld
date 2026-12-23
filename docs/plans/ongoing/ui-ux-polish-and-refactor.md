# Plan: UI/UX Polish and ChatPane Refactor

Status: `ongoing`

Scope: Implement items 1 through 16 from the Wave 2 UI/UX audit across three disjoint parallel tracks after a small shared prep commit on `main`.

## Phases

### P0: Shared prep (tokens, helpers, search anchor fix)
- Add `--status-warn` token (`#b45309` light / `#f59e0b` dark) and `.rich-body mark` highlight styling in `src/assets/main.css`.
- Add persisted `sidebarWidth` (`240` to `420`, default `320`) in `src/lib/prefs.ts`.
- Strip `\u0000` in `renderRichMessage` and add `highlightRichHtml` in `src/lib/richtext.ts`.
- Fix `clearHighlightEvent` and `jumpToLatest` force-reload in `src/stores/session.ts`.

### P1: UI polish, modals, Dependabot grouping, and unit tests (Track P)
- Destructive button surface contrast (`src/components/ui/button/index.ts`).
- Toast positioning above composer and action dismissal (`src/lib/toast.ts`, `src/components/ToastHost.vue`).
- Notification permission recovery after macOS System Settings change (`src/lib/notifications.ts`).
- Quick switcher stale-query reset, scroll-into-view, archived match search, label cleanup, keyboard footer (`src/components/SearchModal.vue`).
- Quiet chat peek avatar cutout, `shadow-float`, dynamic sidebar offset, rich bubble rendering, thumbnail sizing (`src/components/RoomPeek.vue`).
- Account rename autofocus and Esc guard (`src/components/AccountsModal.vue`).
- Settings warn dot, delete-folder inline confirmation, Esc guards, updated shortcuts (`src/components/SettingsModal.vue`).
- macOS drag region on `LoginView.vue`.
- Dependabot ecosystem grouping (`.github/dependabot.yml`).
- Vitest setup with unit tests for `richtext`, `format`, `mentions`, and `prefs`, wired into `.github/workflows/ci.yml`.

### P2: Sidebar and media UX (Track M)
- Resizable sidebar with drag handle and keyboard support, `--status-warn` dot, macOS narrow traffic-light clearance, `Cmd+K` pill in filter input, filter bar wheel scroll and auto-scroll active pill, hover-jitter fix (`src/components/RoomList.vue`).
- Lightbox gallery counter, `Cmd+C` copy, zoom pan, Esc unzoom-first, no em dash (`src/components/MediaLightbox.vue`).
- Video hover-reveal download button hidden during native controls, audio/voice download button, no em dash (`src/components/MediaMessage.vue`).

### P3: ChatPane refactor, inline search, and composer craft (Track C)
- Unified `multiWhatsApp` source of truth, unmuted-first `Cmd+Shift+U` with toast feedback, `RoomPeek` shortcut guards, inline `Cmd+F` wiring (`src/App.vue`).
- Decompose `src/components/ChatPane.vue` into `ChatHeader.vue`, `InChatSearchBar.vue`, `MessageRow.vue`, `MessageComposer.vue`, `VoiceRecorderBar.vue`, and `EmojiPickerPopover.vue`.
- Add incoming image copy action, double-click quick-reply, hover tooltips, inline match stepper and highlighting, emoji picker, selection formatting mini-bar, multi-file caption hint and add button, and enriched empty state.

## Automated exit checks (passed 2026-12-23)
- [x] `pnpm test` (4 files, 19 tests passed)
- [x] `pnpm exec vue-tsc --noEmit && pnpm build`
- [x] `cd engine && go test ./... && go vet ./... && test -z "$(gofmt -l .)"`
- [x] `cargo check --manifest-path src-tauri/Cargo.toml && cargo test --manifest-path src-tauri/Cargo.toml` (19 tests passed)
- [x] Secret/path grep, em-dash grep, and code comment check across all modified/added files

## Manual GUI checks remaining
- Visual inspection of light and dark modes in `pnpm tauri dev` (degraded status dot, peek card, toasts above composer, inline search bar, emoji picker, selection formatting bar, destructive buttons).
- Resizable sidebar drag, double-click reset, and persistence across relaunch.
- Lightbox zoom pan, `Cmd+C` image copy, and `Esc` unzoom-first behavior.
- Audio/voice note download saving to Downloads and Finder reveal toast.
- Live `Cmd+F` search stepping and match highlighting across paginated results.
- Multi-file staging hint and double-click reply in both DM and group chats.
