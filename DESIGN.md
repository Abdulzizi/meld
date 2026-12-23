# Meld Design System

Visual and interaction specification for Meld (macOS now, Android post-alpha; Tauri v2 + Vue 3). Grounded in [BLUEPRINT.md](./BLUEPRINT.md) and [docs/ARCHITECTURE.md](./docs/ARCHITECTURE.md).

## 1. Identity & Direction

- **Product personality:** Calm, fast, native-feeling personal messaging client that merges WhatsApp and Telegram into one inbox without looking like a browser tab or enterprise dashboard.
- **Visual reference:** Apple Messages (macOS Sequoia / iOS) adapted to a unified multi-network inbox.
- **Signature identity motif:** Circular contact/group avatars paired with a small, crisp bottom-right network badge (`WA`, `TG`), repeated consistently across the room list, chat header and search hits.
- **Dials:** `Dial: ENERGY 1 / RHYTHM 2 / MOTION 1`
  - **ENERGY 1 (Calm):** Messages and people carry the visual weight; chrome recedes.
  - **RHYTHM 2 (Balanced):** Distinct visual registers between the muted utility sidebar, clean open conversation canvas, and elevated floating composer/menus.
  - **MOTION 1 (Functional):** Crisp state transitions, menu reveals, and mobile pane slides only; zero decorative loops or idle animations.
- **Themes:** Both Light and Dark modes are first-class citizens following system preference by default, with a user override toggle in Settings → General. Every token below is verified for WCAG AA contrast in both themes.

## 2. UI Stack (0 USD / Open Source)

| Layer | Choice | Purpose |
| :--- | :--- | :--- |
| **Styling** | Tailwind CSS v4 (`tailwindcss` + `@tailwindcss/vite` >= 4.2.2) | CSS-first `@theme` tokens, zero runtime overhead, native Vite 8 support. |
| **Component Primitives** | `shadcn-vue` (built on `reka-ui`) | Copy-owned, accessible Vue 3 primitives in `src/components/ui/` (`Button`, `ContextMenu`, `Dialog`, `DropdownMenu`, `Input`, `Separator`, `Tooltip`). |
| **Icons** | Hugeicons (`@hugeicons/vue` + `@hugeicons/core-free-icons`) | Free stroke-rounded icon family; softer geometric curves that pair cleanly with Apple-style typography and rounded bubbles without the generic thin-Lucide look. |

Rules:
- Never commit code comments into `src/components/ui/` or app components (strip CLI-generated comments per `AGENTS.md`).
- Only add `shadcn-vue` primitives when an active screen uses them.

## 3. Color System (WCAG AA Verified)

Active palette stays strictly disciplined: neutral surfaces + **1 primary accent** (Apple Messages Blue) + semantic destructive/status roles + restrained network identifiers used exclusively on small network badges and active network filter chips.

### Light Mode Tokens

| Role | Token (`src/assets/main.css`) | Hex / Value | Verified Contrast |
| :--- | :--- | :--- | :--- |
| Conversation canvas | `--background` | `#FFFFFF` | Base |
| Sidebar surface | `--sidebar` | `#F5F5F7` | Subtle pane separation |
| Card / modal / popover | `--card`, `--popover` | `#FFFFFF` | Elevated surface |
| Primary text | `--foreground` | `#1C1C1E` | `17.01:1` on canvas, `15.63:1` on sidebar |
| Secondary / muted text | `--muted-foreground` | `#5C5C66` | `6.61:1` on canvas, `6.46:1` on sidebar |
| Incoming bubble surface | `--bubble-in` | `#E9E9EB` | `14.03:1` with `#1C1C1E` text |
| Outgoing bubble & primary CTA | `--primary` | `#0066D6` | `5.42:1` with `#FFFFFF` text |
| Primary CTA foreground | `--primary-foreground` | `#FFFFFF` | `5.42:1` on `#0066D6` |
| Outgoing metadata text | `--bubble-out-meta` | `#E6F0FF` | `4.72:1` on `#0066D6` |
| Active / selected row tint | `--accent` | `rgba(0, 102, 214, 0.11)` | Paired with `#0066D6` text/ring |
| Row hover surface | `--row-hover` | `#ECECF0` | Distinct hover affordance |
| Structural hairline divider | `--border` | `rgba(0, 0, 0, 0.09)` | Pane & list dividers |
| Interactive control border | `--input` | `#8E8E93` | `3.26:1` on `#FFFFFF` (WCAG 1.4.11) |
| Focus ring | `--ring` | `#0066D6` | `5.42:1` on `#FFFFFF` |
| Destructive text / icon | `--destructive` | `#C62828` | `5.62:1` on `#FFFFFF`, `4.92:1` on `#FDECEC` |
| Destructive tint surface | `--destructive-subtle` | `#FDECEC` | Error banners |
| Sync OK / Partial / Offline dots | `--status-ok` / `--status-warn` / `--status-idle` | `#1E8E3E` / `#B45309` / `#73737D` | Paired with text label (never color-only) |
| Search match highlight | `.rich-body mark` | `#1C1C1E` on `#FDE68A` | High contrast across incoming and outgoing bubbles |

### Dark Mode Tokens

| Role | Token (`src/assets/main.css`) | Hex / Value | Verified Contrast |
| :--- | :--- | :--- | :--- |
| Conversation canvas | `--background` | `#141416` | Base |
| Sidebar surface | `--sidebar` | `#1C1C1E` | Subtle pane separation |
| Card / modal / popover | `--card`, `--popover` | `#242428` | Elevated surface |
| Primary text | `--foreground` | `#F2F2F7` | `16.49:1` on canvas, `15.25:1` on sidebar |
| Secondary / muted text | `--muted-foreground` | `#A1A1AA` | `7.18:1` on canvas, `6.64:1` on sidebar |
| Incoming bubble surface | `--bubble-in` | `#2C2C2E` | `12.49:1` with `#F2F2F7` text |
| Outgoing bubble & primary CTA | `--primary` | `#0A6CE0` | `4.96:1` with `#FFFFFF` text |
| Primary CTA foreground | `--primary-foreground` | `#FFFFFF` | `4.96:1` on `#0A6CE0` |
| Accent link / active icon on dark | `--accent-text` | `#4DA3FF` | `7.01:1` on `#141416`, `6.48:1` on `#1C1C1E` |
| Outgoing metadata text | `--bubble-out-meta` | `#F0F6FF` | `4.57:1` on `#0A6CE0` |
| Active / selected row tint | `--accent` | `rgba(77, 163, 255, 0.16)` | Paired with `#F2F2F7` text |
| Row hover surface | `--row-hover` | `#26262A` | Distinct hover affordance |
| Structural hairline divider | `--border` | `rgba(255, 255, 255, 0.10)` | Pane & list dividers |
| Interactive control border | `--input` | `#787880` | `3.89:1` on `#1C1C1E`, `4.20:1` on `#141416` |
| Focus ring | `--ring` | `#4DA3FF` | `7.01:1` on `#141416` |
| Destructive text / icon | `--destructive` | `#FF7B72` | `7.30:1` on `#141416`, `6.80:1` on `#341A1A` |
| Destructive tint surface | `--destructive-subtle` | `#341A1A` | Error banners |
| Sync OK / Partial / Offline dots | `--status-ok` / `--status-warn` / `--status-idle` | `#30D158` / `#F59E0B` / `#8E8E93` | Paired with text label |

### Network Identifier Badges (Restricted Scope)

Used **only** on the avatar corner badge and active network filter pill:

| Network | Light Text / Surface | Light Ratio | Dark Text / Surface | Dark Ratio |
| :--- | :--- | :--- | :--- | :--- |
| WhatsApp (`WA`) | `#116D32` on `#E2F7EA` | `5.75:1` | `#5CE08B` on `#152D1E` | `8.76:1` |
| Telegram (`TG`) | `#0B618C` on `#E1F3FC` | `5.94:1` | `#68C6F7` on `#142936` | `7.86:1` |

Phase 1 renders only `WA` and `TG` badges.

## 4. Typography

- **Font stack:** `-apple-system, BlinkMacSystemFont, "SF Pro Text", "SF Pro Display", "Segoe UI", Roboto, sans-serif`.
- **Why:** Native system fonts match macOS SF Pro and Android Roboto with zero font-download flash, crisp subpixel rendering in WebViews, and immediate platform familiarity.
- **No decorative monospace:** Reserve monospace strictly for literal account identifiers or setup codes when shown. No uppercase wide-tracked eyebrow labels.
- **Scale & hierarchy (rem-based for 200% zoom compliance):**
  - App brand / Modal title: `1.0625rem` (17px), `font-weight: 600`, `tracking: -0.02em`
  - Chat header title: `0.9375rem` (15px), `font-weight: 600`, `tracking: -0.01em`
  - Room list title: `0.875rem` (14px), `font-weight: 600` when unread, `500` when read
  - Message body & composer input: `0.9375rem` (15px) on mobile, `0.875rem` (14px) on desktop, `line-height: 1.42`
  - Room preview & secondary labels: `0.8125rem` (13px), `line-height: 1.35`
  - Timestamps, sender name in group, date divider: `0.75rem` (12px), `font-variant-numeric: tabular-nums`
  - Micro badge text (`WA`/`TG` corner chip, unread count): `0.6875rem` (11px), `font-weight: 600`, `tabular-nums`

## 5. Iconography (Hugeicons)

All UI icons come from `@hugeicons/vue` + `@hugeicons/core-free-icons`.
- **Stroke weight:** `1.75` (slightly fuller than Lucide's 1.5 default, matching Apple HIG visual weight).
- **Standard sizes:** `18px` for header/toolbar actions, `16px` for menu items & inline chips, `14px` for micro status indicators (pinned/muted).
- **Accessibility:** Every icon-only `<button>` gets a clear `aria-label` and `Tooltip` (desktop), and `<HugeiconsIcon aria-hidden="true" />`.
- **Zero decorative emoji or sparkle/AI icons** in chrome, headings, or empty states.

| Action / Concept | Hugeicons Free Icon | Usage |
| :--- | :--- | :--- |
| Search / Filter chats | `Search01Icon` | Sidebar search field & universal search trigger (`Cmd+K`) |
| Back (mobile) | `ArrowLeft01Icon` | Return from `ChatPane` to `RoomList` on `< 768px` |
| Send message | `ArrowUp02Icon` | Inside circular primary blue send button (Apple Messages cue) |
| Pin / Unpin | `PinIcon` | Room row indicator, header action, context menu |
| Mute / Unmute | `NotificationOff01Icon` / `Notification01Icon` | Room row indicator, header/overflow menu |
| Archive / Unarchive | `Archive01Icon` | Room overflow & context menu |
| Categories / Folders | `Folder01Icon` / `FolderAddIcon` | Sidebar header button & category assignment |
| More actions | `MoreHorizontalIcon` | Chat header overflow menu & touch-visible row action |
| Scroll to bottom | `ArrowDown01Icon` | Floating pill when user scrolls up in timeline |
| Sign out | `Logout01Icon` | Sidebar utility menu |
| Close / Clear | `Cancel01Icon` | Modal dismiss, clear search input |
| Account linking | `Link01Icon` / `QrCodeIcon` | WhatsApp QR and Telegram QR or phone/code/2FA onboarding |
| Reply / React / Edit / Delete | `ArrowTurnBackwardIcon`, `SmileIcon`, `PencilEdit01Icon`, `Delete02Icon` | Timeline message actions |
| Attachments / Voice | `Attachment01Icon`, `Mic01Icon`, `PlayIcon`, `PauseIcon` | Composer & media cards |

## 6. Spatial System, Radius & Surface Hierarchy

- **Spacing rhythm:** `4px` base unit. Tighter internal spacing inside message clusters (`2px` between same-sender bubbles, `10px` between sender turns), generous breathing room around modals (`20px`) and empty states (`32px`).
- **Deliberate radius scale (never uniform pills everywhere):**
  - `18px`: Chat bubbles (with `5px` on inner stacked corners of consecutive bubbles from the same sender, giving the unmistakable Apple Messages grouped cluster silhouette).
  - `14px`: Dialogs, login card, floating popovers/context menus.
  - `10px`: Room list rows, search input, buttons.
  - `9999px` (pill/circle): Avatars, circular send button, filter pills, unread count badge, composer input shell, date divider pill.
- **Glassmorphism (strictly capped at max 2 surfaces):**
  - Applied **only** to (1) the sticky `ChatPane` header (`backdrop-filter: blur(18px)` over semi-transparent `--background`) and (2) the floating jump-to-bottom button when visible.
  - Sidebar, modals, menus, and bubbles stay solid so foreground hierarchy remains crisp and fast on Android WebViews.
- **Elevation shadows (selective):**
  - Sidebar, room rows, and chat bubbles sit **flat** (no drop shadows).
  - Soft elevation shadow (`0 12px 32px rgba(0, 0, 0, 0.16)` light / `0 12px 36px rgba(0, 0, 0, 0.45)` dark) applies **only** to floating layers: `ContextMenu`, `DropdownMenu`, `Popover`, `Dialog`, `Sheet`, and the floating jump-to-bottom button.

## 7. Responsive Layout & Breakpoints

Viewport height uses `100dvh` (never `100vh`) with `env(safe-area-inset-*)` padding on top bars, lists, and composer so system bars and keyboards never obscure controls.

Three deliberate responsive bands (no stretched 2-state gap):
1. **Compact / Phone (`< 768px`):**
   - Single-pane navigation: either `RoomList` OR `ChatPane` fills `100%` width.
   - `ChatPane` shows a `44x44px` Back button on the left and collapses secondary room actions (`Pin`, `Mute`, `Archive`, `Category`) into a single `44x44px` `More` `DropdownMenu` so the header stays one clean compact row (`52px` + top inset).
   - All interactive controls enforce `>= 44x44px` hit area with `>= 6px` gap between adjacent touch targets.
   - Row `More` button stays visible on touch (`@media (hover: none)` or `< 768px`).
2. **Medium / Tablet & Narrow Desktop (`768px` to `1023px`):**
   - 2-pane split with resizable sidebar (`240px` to `420px`, persisted, default `320px`) and fluid conversation pane (`min-width: 0`).
   - Chat header shows Search, Pin, Mute, Info icon toggles + `More` dropdown for Archive/Categories.
3. **Wide Desktop (`>= 1024px`):**
   - 2-pane split with resizable sidebar (`240px` to `420px`, persisted, default `320px`) and spacious conversation canvas where message bubbles cap at `min(68%, 560px)` for comfortable reading line length; `ChatInfoDrawer` docks at `320px` on the right when open.
   - Hover actions on room rows and message bubbles (with keyboard focus-within parity).

## 8. Component Specifications

### A. Sidebar (`RoomList`)
- **Top bar:** Left: `Meld` wordmark + clickable live sync status pill (`Synced` / `Partial` / `Offline` / `Error` opening connection details dropdown). Right: icon buttons with tooltips for `Search messages` (`Cmd+K`) and `Settings` (`Cmd+,`).
- **Search field:** Rounded (`10px`) recessed input (`--search-bg` fill, subtle focus ring) with leading `Search01Icon`, clickable `⌘K` pill when empty, and clear `Cancel01Icon` button when non-empty.
- **Filter bar:** Horizontally scrollable single row of filter pills (`All`, `Unread`, `WhatsApp`, `Telegram`, optional per-account WA pills when >1 linked, `Archived`) followed by a subtle vertical hairline divider and user custom categories (`folders`). Supports mouse-wheel horizontal scroll and auto-scrolls the active pill into view.
- **Room row:**
  - Left: `40px` circular avatar (contact photo when available, otherwise deterministic muted-tone initials circle) with an `18px` bottom-right network badge chip (`WA`/`TG`) ringed by a `2px` `--sidebar` cutout.
  - Body: Top line = room name + pinned/muted micro icons + tabular timestamp. Bottom line = `Draft:` preview (in accent color when unsent text exists) or single-line preview + unread pill + overlaid hover/touch `More` trigger (zero reflow jitter).
  - Right-click opens `ContextMenu` (Preview without reading, Mark as read when unread, Pin, Mute, Archive, category checkboxes, Manage categories).

### B. Conversation Pane (`ChatPane` + `src/components/chat/*`)
- **Empty state (desktop, no chat selected):** Quiet centered prompt with `"Manage accounts"` button and compact `⌘K` Quick switcher + `⌘⇧U` Next unread hints.
- **Sticky translucent header (`ChatHeader`):** Left: mobile Back button + clickable `36px` avatar/title block opening `ChatInfoDrawer` + subtitle (`WhatsApp` / `Telegram` plus subtle state text like `Muted` or `Pinned`). Right: Search (`Cmd+F`), Pin, Mute, Archive, Categories, and Info icon toggles (or single `DropdownMenu` overflow on narrower widths).
- **Inline search bar (`InChatSearchBar`):** Match count stepper (`Enter` older / `Shift+Enter` newer) with `.rich-body mark` highlighting across visible bubbles.
- **Message timeline (`MessageRow`):**
  - **Date dividers:** Centered neutral label (`Today`, `Yesterday`, `Mon, Dec 7`).
  - **Smart bubble grouping:** Messages from the same sender within 3 minutes cluster together (`2px` vertical gap inside a cluster, `10px` between clusters). Only the first message in a group-chat cluster shows the sender name; only the last message in a cluster shows the timestamp (or hovering reveals exact time on inner bubbles).
  - **Actions:** Double-click non-interactive bubble area to reply; hover strip with tooltips for Reply, React, and More (`Copy text`, `Copy image` for both own and incoming, `Forward`, `Edit`, `Delete`).
  - **Pagination & scroll hygiene:** Loading older messages preserves the current scroll anchor so reading position never jumps. Scrolling up > 240px reveals a floating jump-to-bottom pill (switching to `"Latest"` when anchored to a search result).
- **Auto-growing composer (`MessageComposer`):**
  - Pill-ended container housing attach button, auto-resizing `<textarea>` (1 to 5 rows max), `EmojiPickerPopover`, and `VoiceRecorderBar` / circular `--primary` blue `ArrowUp02Icon` send button.
  - Selecting text floats a compact formatting mini-bar (`B`, `I`, `S`, `<>`) immediately above the input pill with toggle-off support. Multi-file staging adds an `+ Add` chip and caption note.
  - `Enter` sends on desktop, `Shift+Enter` inserts newline.

### C. Modals & Drawers
- **`SettingsModal` (`Dialog`):** Tabs for General (appearance, time format, notifications, cache, launch at login, diagnostics export, shortcuts, sign out, about), Accounts (`AccountsModal` embedded), and Categories (create, rename, inline-confirmed delete).
- **`ChatInfoDrawer`:** Slide-over (`<lg`) or docked `320px` right panel (`lg:`) with quick actions and `Media`, `Files`, `Links`, and group `Members` tabs.
- **`ForwardModal` (`Dialog`):** Filterable cross-network chat picker with keyboard navigation and 1-line preview.
- **`RoomPeek`:** Read-only floating preview card (`shadow-float`, `cutout="canvas"`, positioned dynamically beside the resizable sidebar) that never sends read receipts.
- **Login / Onboarding (`LoginView`, `LinkWhatsApp`, `LinkTelegram`):** Centered cards on `--sidebar` canvas with macOS drag spacer, visible `<label for>` on every input, inline error banner, and unofficial-client ban-risk notice.
- **`SearchModal` (`Dialog`, `Cmd+K`):** Quick switcher + cross-network message search with archived-chat lookup, keyboard footer hints, and pagination.

## 9. Interaction, Accessibility & States

- **Pointer & focus base layer:** Every enabled interactive element shows `cursor: pointer`; disabled controls show `cursor: not-allowed`. Zero `outline: none` without a `2px solid var(--ring)` `:focus-visible` indicator with `2px` offset.
- **Native semantics:** Actions are `<button type="button">`, room rows are keyboard-focusable with Enter/Space activation, menus/dialogs trap focus and close on `Escape` (handled by `reka-ui`).
- **Required states:** Every async surface (session restore, room list, timeline, pagination, send queue) implements explicit **loading** (named progress, e.g. "Loading messages..."), **empty** (explaining why + next action), and **error** (what failed + what to try next) states.
- **Press feedback:** Buttons, icon buttons, filter pills, reaction chips scale to `0.97` (buttons) or `0.95` (small icon controls) on `:active`; room rows press at `0.985` on the inner button. All behind `motion-safe:`, transform and colour only.
- **Toasts:** `showToast()` from `src/lib/toast.ts` only for results that are otherwise invisible (copy, pin, mute, archive). Never for results already visible in the UI. Max 3, auto-dismiss 2.2s, plain copy.
- **Reactions:** A new chip pops in (`0.6 -> 1.08 -> 1`, 200ms); a changed count bumps (`1 -> 1.12 -> 1`). Pin and mute row indicators use `meld-pop`.
- **Reduced motion:** Wrap all non-essential transitions in `@media (prefers-reduced-motion: no-preference)`.
- **Copywriting:** Plain, human microcopy. Never use em dashes (U+2014), buzzwords, or fabricated placeholder names/numbers.

## 10. Design Decision Log

- **Color:** Apple Messages blue (`#0066D6` light / `#0A6CE0` dark) chosen to match the user-requested Apple Messages aesthetic while adjusted slightly darker than raw iOS `#007AFF` so white text inside bubbles and buttons clears WCAG AA 4.5:1.
- **Layout:** 2-pane desktop collapsing to a single-pane phone flow with a 3-band breakpoint structure keeps the sidebar functional at tablet widths without squeezing messages.
- **Typography:** Native system sans (`SF Pro` / `Roboto`) matches the macOS and Android host OS directly with zero webfont loading cost or FOUT.
- **Icons:** Hugeicons free stroke-rounded set (`1.75` stroke) replaces plain text chips and avoids the generic Lucide look while harmonizing with rounded Apple-style bubbles.
- **Primitives:** `shadcn-vue` (`reka-ui`) owns focus trapping, collision-aware menus, and keyboard navigation so custom manual `x/y` menu math can be removed.
- **Surfaces:** Flat sidebar/rows/bubbles with glassmorphism capped at 2 surfaces (sticky chat header + jump-to-bottom pill) preserve clear foreground hierarchy and smooth Android WebView scrolling.
