<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import CategoryModal from "./components/CategoryModal.vue";
import ChatPane from "./components/ChatPane.vue";
import type { Network, RoomSummary } from "./lib/ipc";
import { useSessionStore } from "./stores/session";

type ViewFilter =
  | { kind: "all" }
  | { kind: "unread" }
  | { kind: "network"; network: Network }
  | { kind: "archived" }
  | { kind: "folder"; folderId: string };

const {
  session,
  rooms,
  folders,
  syncState,
  booting,
  submitting,
  error,
  selectedRoomId,
  selectedRoom,
  timelineItems,
  timelineLoading,
  paginating,
  reachedStart,
  sending,
  bootstrap,
  signIn,
  signOut,
  selectRoom,
  clearSelectedRoom,
  loadOlderMessages,
  sendMessage,
  togglePin,
  toggleArchive,
  toggleMute,
  createFolder,
  renameFolder,
  deleteFolder,
  toggleRoomInFolder,
} = useSessionStore();

const homeserverUrl = ref("");
const username = ref("");
const password = ref("");
const searchQuery = ref("");
const activeFilter = ref<ViewFilter>({ kind: "all" });
const showCategoryModal = ref(false);

const contextMenu = ref<{
  roomId: string;
  x: number;
  y: number;
} | null>(null);

let cleanupBootstrap: (() => void) | null = null;

function closeContextMenu(): void {
  contextMenu.value = null;
}

onMounted(() => {
  cleanupBootstrap = bootstrap();
  window.addEventListener("click", closeContextMenu);
});

onUnmounted(() => {
  cleanupBootstrap?.();
  cleanupBootstrap = null;
  window.removeEventListener("click", closeContextMenu);
});

const syncLabel = computed(() => {
  if (syncState.value.state === "running") {
    return "Synced";
  }
  if (syncState.value.state === "error") {
    return "Error";
  }
  return "Offline";
});

const activeRooms = computed(() => rooms.value.filter((r) => !r.is_archived));
const archivedCount = computed(
  () => rooms.value.filter((r) => r.is_archived).length,
);
const unreadCount = computed(
  () => activeRooms.value.filter((r) => r.unread_count > 0).length,
);
const waCount = computed(
  () => activeRooms.value.filter((r) => r.network === "whatsapp").length,
);
const tgCount = computed(
  () => activeRooms.value.filter((r) => r.network === "telegram").length,
);
const hasDiscord = computed(() =>
  activeRooms.value.some((r) => r.network === "discord"),
);
const hasMatrix = computed(() =>
  activeRooms.value.some((r) => r.network === "matrix"),
);

const filteredRooms = computed(() => {
  const f = activeFilter.value;
  let base: RoomSummary[];

  if (f.kind === "archived") {
    base = rooms.value.filter((r) => r.is_archived);
  } else if (f.kind === "unread") {
    base = activeRooms.value.filter((r) => r.unread_count > 0);
  } else if (f.kind === "network") {
    base = activeRooms.value.filter((r) => r.network === f.network);
  } else if (f.kind === "folder") {
    const folder = folders.value.find((item) => item.id === f.folderId);
    const idSet = new Set(folder?.rooms ?? []);
    base = activeRooms.value.filter((r) => idSet.has(r.room_id));
  } else {
    base = activeRooms.value;
  }

  const q = searchQuery.value.trim().toLowerCase();
  if (!q) {
    return base;
  }
  return base.filter(
    (r) =>
      r.name.toLowerCase().includes(q) ||
      (r.last_preview?.toLowerCase().includes(q) ?? false),
  );
});

const contextRoom = computed(() => {
  if (!contextMenu.value) {
    return null;
  }
  return (
    rooms.value.find((r) => r.room_id === contextMenu.value?.roomId) ?? null
  );
});

function isFilterActive(candidate: ViewFilter): boolean {
  const cur = activeFilter.value;
  if (cur.kind !== candidate.kind) {
    return false;
  }
  if (cur.kind === "network" && candidate.kind === "network") {
    return cur.network === candidate.network;
  }
  if (cur.kind === "folder" && candidate.kind === "folder") {
    return cur.folderId === candidate.folderId;
  }
  return true;
}

function networkBadge(network: Network): string {
  switch (network) {
    case "whatsapp":
      return "WA";
    case "telegram":
      return "TG";
    case "discord":
      return "DC";
    case "matrix":
      return "MX";
  }
}

function formatTimestamp(ts?: number): string {
  if (!ts) {
    return "";
  }
  const ms = ts < 1_000_000_000_000 ? ts * 1000 : ts;
  const date = new Date(ms);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  const now = new Date();
  const sameDay =
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate();

  if (sameDay) {
    return date.toLocaleTimeString([], {
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    });
  }
  return date.toLocaleDateString([], {
    month: "short",
    day: "numeric",
  });
}

function openRoomMenu(event: MouseEvent, roomId: string): void {
  event.preventDefault();
  event.stopPropagation();
  const menuW = Math.min(210, window.innerWidth - 16);
  const menuH = Math.min(260, window.innerHeight - 16);
  const x = Math.min(event.clientX, window.innerWidth - menuW - 8);
  const y = Math.min(event.clientY, window.innerHeight - menuH - 8);
  contextMenu.value = { roomId, x: Math.max(8, x), y: Math.max(8, y) };
}

async function handleDeleteFolder(folderId: string): Promise<void> {
  if (
    activeFilter.value.kind === "folder" &&
    activeFilter.value.folderId === folderId
  ) {
    activeFilter.value = { kind: "all" };
  }
  await deleteFolder(folderId);
}

async function handleSignIn(): Promise<void> {
  const ok = await signIn(homeserverUrl.value, username.value, password.value);
  if (ok) {
    password.value = "";
  }
}
</script>

<template>
  <main v-if="booting" class="center-screen">
    <p class="muted-state">Restoring session…</p>
  </main>

  <main v-else-if="!session" class="center-screen">
    <section class="login-card">
      <header class="login-header">
        <h1>Meld</h1>
        <p>Sign in to your Matrix homeserver</p>
      </header>

      <form class="login-form" @submit.prevent="handleSignIn">
        <label class="field">
          <span>Homeserver URL</span>
          <input
            v-model="homeserverUrl"
            type="url"
            placeholder="https://..."
            autocomplete="url"
            :disabled="submitting"
            required
          />
        </label>

        <label class="field">
          <span>Username</span>
          <input
            v-model="username"
            type="text"
            placeholder="username"
            autocomplete="username"
            :disabled="submitting"
            required
          />
        </label>

        <label class="field">
          <span>Password</span>
          <input
            v-model="password"
            type="password"
            placeholder="Password"
            autocomplete="current-password"
            :disabled="submitting"
            required
          />
        </label>

        <div v-if="error" class="error-banner" role="alert">
          {{ error }}
        </div>

        <button type="submit" class="primary-btn" :disabled="submitting">
          {{ submitting ? "Signing in…" : "Sign in" }}
        </button>
      </form>
    </section>
  </main>

  <main v-else class="workspace" :class="{ 'has-selection': Boolean(selectedRoom) }">
    <aside class="sidebar">
      <header class="top-bar">
        <div class="top-bar-left">
          <span class="brand">Meld</span>
          <span
            class="sync-status"
            :data-state="syncState.state"
            :title="syncState.detail || syncLabel"
          >
            <span class="sync-dot" aria-hidden="true"></span>
            <span>{{ syncLabel }}</span>
          </span>
        </div>

        <div class="top-bar-right">
          <button
            type="button"
            class="ghost-btn"
            title="Manage categories"
            @click="showCategoryModal = true"
          >
            + Category
          </button>
          <button
            type="button"
            class="ghost-btn"
            :disabled="submitting"
            @click="signOut"
          >
            Sign out
          </button>
        </div>
      </header>

      <div class="search-wrap">
        <input
          v-model="searchQuery"
          type="search"
          class="search-input"
          placeholder="Filter chats…"
        />
      </div>

      <nav class="tabs-bar" aria-label="Network and status filters">
        <button
          type="button"
          class="tab-pill"
          :class="{ active: isFilterActive({ kind: 'all' }) }"
          @click="activeFilter = { kind: 'all' }"
        >
          All
          <span class="tab-count">{{ activeRooms.length }}</span>
        </button>
        <button
          type="button"
          class="tab-pill wa"
          :class="{
            active: isFilterActive({ kind: 'network', network: 'whatsapp' }),
          }"
          @click="activeFilter = { kind: 'network', network: 'whatsapp' }"
        >
          WhatsApp
          <span class="tab-count">{{ waCount }}</span>
        </button>
        <button
          type="button"
          class="tab-pill tg"
          :class="{
            active: isFilterActive({ kind: 'network', network: 'telegram' }),
          }"
          @click="activeFilter = { kind: 'network', network: 'telegram' }"
        >
          Telegram
          <span class="tab-count">{{ tgCount }}</span>
        </button>
        <button
          v-if="hasDiscord"
          type="button"
          class="tab-pill"
          :class="{
            active: isFilterActive({ kind: 'network', network: 'discord' }),
          }"
          @click="activeFilter = { kind: 'network', network: 'discord' }"
        >
          Discord
        </button>
        <button
          v-if="hasMatrix"
          type="button"
          class="tab-pill"
          :class="{
            active: isFilterActive({ kind: 'network', network: 'matrix' }),
          }"
          @click="activeFilter = { kind: 'network', network: 'matrix' }"
        >
          Matrix
        </button>
        <button
          type="button"
          class="tab-pill"
          :class="{ active: isFilterActive({ kind: 'unread' }) }"
          @click="activeFilter = { kind: 'unread' }"
        >
          Unread
          <span v-if="unreadCount > 0" class="tab-count">{{ unreadCount }}</span>
        </button>
        <button
          type="button"
          class="tab-pill"
          :class="{ active: isFilterActive({ kind: 'archived' }) }"
          @click="activeFilter = { kind: 'archived' }"
        >
          Archived
          <span v-if="archivedCount > 0" class="tab-count">{{ archivedCount }}</span>
        </button>
      </nav>

      <nav v-if="folders.length > 0" class="category-bar" aria-label="Categories">
        <button
          v-for="folder in folders"
          :key="folder.id"
          type="button"
          class="tab-pill category-pill"
          :class="{
            active: isFilterActive({ kind: 'folder', folderId: folder.id }),
          }"
          @click="activeFilter = { kind: 'folder', folderId: folder.id }"
        >
          {{ folder.name }}
          <span class="tab-count">{{ folder.rooms.length }}</span>
        </button>
      </nav>

      <div v-if="error" class="error-banner inline-error" role="alert">
        {{ error }}
      </div>

      <section v-if="rooms.length === 0" class="empty-rooms">
        <p class="muted-state">Waiting for rooms…</p>
      </section>

      <section v-else-if="filteredRooms.length === 0" class="empty-rooms">
        <p class="muted-state">No chats match this view.</p>
      </section>

      <ul v-else class="room-list">
        <li
          v-for="room in filteredRooms"
          :key="room.room_id"
          class="room-row"
          :class="{
            selected: room.room_id === selectedRoomId,
            muted: room.is_muted,
          }"
          @click="selectRoom(room.room_id)"
          @contextmenu="openRoomMenu($event, room.room_id)"
        >
          <span class="network-badge" :data-network="room.network">
            {{ networkBadge(room.network) }}
          </span>

          <div class="room-body">
            <div class="room-top">
              <span class="room-name">{{ room.name || room.room_id }}</span>
              <div class="room-top-right">
                <span v-if="room.is_pinned" class="flag-chip" title="Pinned">Pin</span>
                <span v-if="room.is_muted" class="flag-chip" title="Muted">Muted</span>
                <time v-if="room.last_ts" class="room-ts">
                  {{ formatTimestamp(room.last_ts) }}
                </time>
              </div>
            </div>

            <div class="room-bottom">
              <span class="room-preview">
                {{ room.last_preview || "" }}
              </span>
              <div class="room-bottom-right">
                <span
                  v-if="room.unread_count > 0"
                  class="unread-pill"
                  :class="{
                    highlighted: room.highlight_count > 0 && !room.is_muted,
                    muted: room.is_muted,
                  }"
                >
                  {{ room.unread_count }}
                </span>
                <button
                  type="button"
                  class="row-menu-btn"
                  title="Chat actions"
                  @click="openRoomMenu($event, room.room_id)"
                >
                  •••
                </button>
              </div>
            </div>
          </div>
        </li>
      </ul>
    </aside>

    <ChatPane
      :room="selectedRoom"
      :items="timelineItems"
      :folders="folders"
      :loading="timelineLoading"
      :paginating="paginating"
      :reached-start="reachedStart"
      :sending="sending"
      @back="clearSelectedRoom"
      @send="sendMessage"
      @load-older="loadOlderMessages"
      @toggle-pin="togglePin"
      @toggle-mute="toggleMute"
      @toggle-archive="toggleArchive"
      @toggle-folder="toggleRoomInFolder"
      @open-categories="showCategoryModal = true"
    />

    <div
      v-if="contextMenu && contextRoom"
      class="context-menu"
      :style="{ left: `${contextMenu.x}px`, top: `${contextMenu.y}px` }"
      @click.stop
    >
      <button
        type="button"
        class="menu-item"
        @click="
          togglePin(contextRoom.room_id);
          closeContextMenu();
        "
      >
        {{ contextRoom.is_pinned ? "Unpin chat" : "Pin chat" }}
      </button>
      <button
        type="button"
        class="menu-item"
        @click="
          toggleMute(contextRoom.room_id);
          closeContextMenu();
        "
      >
        {{ contextRoom.is_muted ? "Unmute chat" : "Mute chat" }}
      </button>
      <button
        type="button"
        class="menu-item"
        @click="
          toggleArchive(contextRoom.room_id);
          closeContextMenu();
        "
      >
        {{ contextRoom.is_archived ? "Unarchive chat" : "Archive chat" }}
      </button>

      <div class="menu-divider"></div>
      <div class="menu-section-label">Categories</div>

      <label
        v-for="folder in folders"
        :key="folder.id"
        class="menu-check-item"
      >
        <input
          type="checkbox"
          :checked="folder.rooms.includes(contextRoom.room_id)"
          @change="toggleRoomInFolder(folder.id, contextRoom.room_id)"
        />
        <span>{{ folder.name }}</span>
      </label>

      <button
        type="button"
        class="menu-item accent"
        @click="
          closeContextMenu();
          showCategoryModal = true;
        "
      >
        + Manage categories
      </button>
    </div>

    <CategoryModal
      v-if="showCategoryModal"
      :folders="folders"
      @close="showCategoryModal = false"
      @create="createFolder"
      @rename="renameFolder"
      @delete="handleDeleteFolder"
    />
  </main>
</template>

<style>
:root {
  color-scheme: light dark;
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, sans-serif;
  --bg: #f6f6f7;
  --surface: #ffffff;
  --row-hover: #f0f1f4;
  --row-selected: rgba(10, 132, 255, 0.12);
  --text: #16181d;
  --text-muted: #666c78;
  --border: rgba(0, 0, 0, 0.09);
  --input-bg: #ffffff;
  --accent: #0a84ff;
  --accent-text: #ffffff;
  --danger: #d93025;
  --danger-bg: rgba(217, 48, 37, 0.1);
  --ok: #28a745;
  --warn: #8b949e;
  --unread-bg: rgba(0, 0, 0, 0.09);
  --unread-text: #16181d;
  --wa-bg: rgba(37, 211, 102, 0.13);
  --wa-text: #137a3b;
  --tg-bg: rgba(34, 158, 217, 0.13);
  --tg-text: #0f6e9c;
  --dc-bg: rgba(88, 101, 242, 0.13);
  --dc-text: #4752c4;
  --mx-bg: rgba(0, 0, 0, 0.07);
  --mx-text: #4c525e;
}

@media (prefers-color-scheme: dark) {
  :root {
    --bg: #141518;
    --surface: #1c1e22;
    --row-hover: #25282e;
    --row-selected: rgba(10, 132, 255, 0.2);
    --text: #eef0f4;
    --text-muted: #939aa6;
    --border: rgba(255, 255, 255, 0.1);
    --input-bg: #16181c;
    --accent: #0a84ff;
    --accent-text: #ffffff;
    --danger: #ff6961;
    --danger-bg: rgba(255, 105, 97, 0.14);
    --ok: #32d74b;
    --warn: #8e8e93;
    --unread-bg: rgba(255, 255, 255, 0.14);
    --unread-text: #eef0f4;
    --wa-bg: rgba(37, 211, 102, 0.16);
    --wa-text: #5ee38d;
    --tg-bg: rgba(56, 178, 240, 0.16);
    --tg-text: #6bc4f5;
    --dc-bg: rgba(114, 137, 218, 0.18);
    --dc-text: #9fb0f7;
    --mx-bg: rgba(255, 255, 255, 0.1);
    --mx-text: #b3b9c5;
  }
}

* {
  box-sizing: border-box;
}

html,
body,
#app {
  height: 100%;
  margin: 0;
  background: var(--bg);
  color: var(--text);
  -webkit-font-smoothing: antialiased;
}

.center-screen {
  min-height: 100dvh;
  display: grid;
  place-items: center;
  padding: calc(24px + env(safe-area-inset-top)) calc(24px + env(safe-area-inset-right)) calc(24px + env(safe-area-inset-bottom)) calc(24px + env(safe-area-inset-left));
}

.muted-state {
  margin: 0;
  font-size: 0.875rem;
  color: var(--text-muted);
}

.login-card {
  width: 100%;
  max-width: 360px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 14px;
  padding: 24px;
  box-shadow: 0 8px 28px rgba(0, 0, 0, 0.08);
}

.login-header {
  margin-bottom: 18px;
}

.login-header h1 {
  margin: 0 0 4px;
  font-size: 1.375rem;
  font-weight: 600;
  letter-spacing: -0.02em;
}

.login-header p {
  margin: 0;
  font-size: 0.8125rem;
  color: var(--text-muted);
}

.login-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.field span {
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--text-muted);
}

.field input {
  width: 100%;
  height: 36px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--input-bg);
  color: var(--text);
  font: inherit;
  font-size: 0.875rem;
  outline: none;
}

.field input:focus {
  border-color: var(--accent);
}

.primary-btn {
  margin-top: 4px;
  height: 36px;
  border: none;
  border-radius: 8px;
  background: var(--accent);
  color: var(--accent-text);
  font: inherit;
  font-size: 0.875rem;
  font-weight: 500;
  cursor: pointer;
}

.primary-btn:disabled {
  opacity: 0.6;
  cursor: default;
}

.error-banner {
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--danger-bg);
  color: var(--danger);
  font-size: 0.8125rem;
  line-height: 1.35;
  word-break: break-word;
}

.inline-error {
  margin: 6px 10px 0;
}

.workspace {
  height: 100dvh;
  display: flex;
  background: var(--bg);
  overflow: hidden;
}

.sidebar {
  width: 336px;
  min-width: 280px;
  max-width: 420px;
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border-right: 1px solid var(--border);
  flex-shrink: 0;
}

.top-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: calc(10px + env(safe-area-inset-top)) calc(12px + env(safe-area-inset-right)) 10px calc(12px + env(safe-area-inset-left));
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}

.top-bar-left,
.top-bar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.brand {
  font-size: 0.9375rem;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.sync-status {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 0.75rem;
  color: var(--text-muted);
  flex-shrink: 0;
}

.sync-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--warn);
}

.sync-status[data-state="running"] .sync-dot {
  background: var(--ok);
}

.sync-status[data-state="error"] .sync-dot {
  background: var(--danger);
}

.ghost-btn {
  height: 26px;
  padding: 0 9px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: transparent;
  color: var(--text);
  font: inherit;
  font-size: 0.75rem;
  font-weight: 500;
  cursor: pointer;
  flex-shrink: 0;
}

.ghost-btn:hover:not(:disabled) {
  background: var(--row-hover);
}

.ghost-btn:disabled {
  opacity: 0.5;
  cursor: default;
}

.search-wrap {
  padding: 8px 10px 4px;
  flex-shrink: 0;
}

.search-input {
  width: 100%;
  height: 32px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--input-bg);
  color: var(--text);
  font: inherit;
  font-size: 0.8125rem;
  outline: none;
}

.search-input:focus {
  border-color: var(--accent);
}

.tabs-bar,
.category-bar {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 6px 10px;
  overflow-x: auto;
  scrollbar-width: none;
  flex-shrink: 0;
}

.tabs-bar {
  border-bottom: 1px solid var(--border);
}

.category-bar {
  border-bottom: 1px solid var(--border);
  background: var(--bg);
}

.tabs-bar::-webkit-scrollbar,
.category-bar::-webkit-scrollbar {
  display: none;
}

.tab-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 9px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: transparent;
  color: var(--text-muted);
  font: inherit;
  font-size: 0.75rem;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
  flex-shrink: 0;
}

.tab-pill:hover {
  background: var(--row-hover);
  color: var(--text);
}

.tab-pill.active {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-text);
}

.tab-pill.wa.active {
  background: var(--wa-text);
  border-color: var(--wa-text);
  color: #ffffff;
}

.tab-pill.tg.active {
  background: var(--tg-text);
  border-color: var(--tg-text);
  color: #ffffff;
}

.tab-count {
  font-size: 0.6875rem;
  opacity: 0.8;
  font-variant-numeric: tabular-nums;
}

.empty-rooms {
  flex: 1;
  display: grid;
  place-items: center;
  padding: 24px;
  text-align: center;
}

.room-list {
  flex: 1;
  margin: 0;
  padding: 6px calc(6px + env(safe-area-inset-right)) calc(6px + env(safe-area-inset-bottom)) calc(6px + env(safe-area-inset-left));
  list-style: none;
  overflow-y: auto;
}

.room-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 10px;
  border-radius: 9px;
  cursor: pointer;
}

.room-row:hover {
  background: var(--row-hover);
}

.room-row.selected {
  background: var(--row-selected);
}

.room-row.muted .room-name {
  opacity: 0.75;
}

.network-badge {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  font-size: 0.6875rem;
  font-weight: 600;
  letter-spacing: 0.02em;
  flex-shrink: 0;
  background: var(--mx-bg);
  color: var(--mx-text);
}

.network-badge[data-network="whatsapp"] {
  background: var(--wa-bg);
  color: var(--wa-text);
}

.network-badge[data-network="telegram"] {
  background: var(--tg-bg);
  color: var(--tg-text);
}

.network-badge[data-network="discord"] {
  background: var(--dc-bg);
  color: var(--dc-text);
}

.room-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.room-top,
.room-bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  min-width: 0;
}

.room-top-right,
.room-bottom-right {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
}

.room-name {
  font-size: 0.875rem;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.flag-chip {
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--unread-bg);
  color: var(--text-muted);
  font-size: 0.625rem;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.02em;
}

.room-ts {
  font-size: 0.6875rem;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.room-preview {
  font-size: 0.8125rem;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.unread-pill {
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--unread-bg);
  color: var(--unread-text);
  font-size: 0.6875rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.unread-pill.highlighted {
  background: var(--accent);
  color: var(--accent-text);
}

.unread-pill.muted {
  opacity: 0.5;
}

.row-menu-btn {
  opacity: 0;
  height: 20px;
  padding: 0 5px;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--text-muted);
  font-size: 0.6875rem;
  cursor: pointer;
}

.room-row:hover .row-menu-btn,
.row-menu-btn:focus-visible {
  opacity: 1;
}

.row-menu-btn:hover {
  background: var(--unread-bg);
  color: var(--text);
}

.context-menu {
  position: fixed;
  min-width: 196px;
  max-width: calc(100vw - 16px);
  max-height: calc(100dvh - 16px - env(safe-area-inset-top) - env(safe-area-inset-bottom));
  overflow-y: auto;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 6px;
  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.22);
  z-index: 50;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.menu-item {
  width: 100%;
  padding: 7px 9px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--text);
  font: inherit;
  font-size: 0.8125rem;
  text-align: left;
  cursor: pointer;
}

.menu-item:hover {
  background: var(--row-hover);
}

.menu-item.accent {
  color: var(--accent);
  font-weight: 500;
}

.menu-divider {
  height: 1px;
  margin: 4px 2px;
  background: var(--border);
}

.menu-section-label {
  padding: 3px 9px;
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--text-muted);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.menu-check-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 9px;
  border-radius: 6px;
  font-size: 0.8125rem;
  cursor: pointer;
}

.menu-check-item:hover {
  background: var(--row-hover);
}

@media (hover: none), (max-width: 720px) {
  .row-menu-btn {
    opacity: 1;
    min-width: 28px;
    height: 24px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
}

@media (max-width: 720px) {
  .sidebar {
    width: 100%;
    min-width: 0;
    max-width: none;
    border-right: none;
  }

  .workspace:not(.has-selection) .chat-pane {
    display: none;
  }

  .workspace.has-selection .sidebar {
    display: none;
  }

  .top-bar-right {
    gap: 6px;
  }

  .ghost-btn {
    padding: 0 8px;
  }
}
</style>
