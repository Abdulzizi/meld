<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import type { Network } from "./lib/ipc";
import { useSessionStore } from "./stores/session";

const {
  session,
  rooms,
  syncState,
  booting,
  submitting,
  error,
  bootstrap,
  signIn,
  signOut,
} = useSessionStore();

const homeserverUrl = ref("");
const username = ref("");
const password = ref("");

let cleanupBootstrap: (() => void) | null = null;

onMounted(() => {
  cleanupBootstrap = bootstrap();
});

onUnmounted(() => {
  cleanupBootstrap?.();
  cleanupBootstrap = null;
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

const roomCountLabel = computed(() => {
  const count = rooms.value.length;
  return count === 1 ? "1 room" : `${count} rooms`;
});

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

  <main v-else class="app-shell">
    <header class="top-bar">
      <div class="top-bar-left">
        <span class="brand">Meld</span>
        <span class="user-id" :title="session.user_id">{{ session.user_id }}</span>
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
        <span class="room-count">{{ roomCountLabel }}</span>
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

    <div v-if="error" class="error-banner inline-error" role="alert">
      {{ error }}
    </div>

    <section v-if="rooms.length === 0" class="empty-rooms">
      <p class="muted-state">Waiting for rooms…</p>
    </section>

    <ul v-else class="room-list">
      <li v-for="room in rooms" :key="room.room_id" class="room-row">
        <span class="network-badge" :data-network="room.network">
          {{ networkBadge(room.network) }}
        </span>

        <div class="room-body">
          <div class="room-top">
            <span class="room-name">{{ room.name || room.room_id }}</span>
            <time v-if="room.last_ts" class="room-ts">
              {{ formatTimestamp(room.last_ts) }}
            </time>
          </div>

          <div class="room-bottom">
            <span class="room-preview">
              {{ room.last_preview || "" }}
            </span>
            <span
              v-if="room.unread_count > 0"
              class="unread-pill"
              :class="{ highlighted: room.highlight_count > 0 }"
            >
              {{ room.unread_count }}
            </span>
          </div>
        </div>
      </li>
    </ul>
  </main>
</template>

<style>
:root {
  color-scheme: light dark;
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, sans-serif;
  --bg: #f6f6f7;
  --surface: #ffffff;
  --row-hover: #f0f1f4;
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
  padding: 24px;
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
  margin: 8px 14px 0;
}

.app-shell {
  height: 100dvh;
  display: flex;
  flex-direction: column;
  background: var(--surface);
}

.top-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}

.top-bar-left,
.top-bar-right {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.brand {
  font-size: 0.9375rem;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.user-id {
  font-size: 0.75rem;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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

.room-count {
  font-size: 0.75rem;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.ghost-btn {
  height: 26px;
  padding: 0 10px;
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

.empty-rooms {
  flex: 1;
  display: grid;
  place-items: center;
  padding: 24px;
}

.room-list {
  flex: 1;
  margin: 0;
  padding: 6px;
  list-style: none;
  overflow-y: auto;
}

.room-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 10px;
  border-radius: 9px;
}

.room-row:hover {
  background: var(--row-hover);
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
  gap: 8px;
  min-width: 0;
}

.room-name {
  font-size: 0.875rem;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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
</style>
