<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import type { Folder, Network, RoomSummary, TimelineItem } from "../lib/ipc";

const props = defineProps<{
  room: RoomSummary | null;
  items: TimelineItem[];
  folders: Folder[];
  loading: boolean;
  paginating: boolean;
  reachedStart: boolean;
  sending: boolean;
}>();

const emit = defineEmits<{
  (e: "back"): void;
  (e: "send", body: string): void;
  (e: "load-older"): void;
  (e: "toggle-pin", roomId: string): void;
  (e: "toggle-mute", roomId: string): void;
  (e: "toggle-archive", roomId: string): void;
  (e: "toggle-folder", folderId: string, roomId: string): void;
  (e: "open-categories"): void;
}>();

const draft = ref("");
const scroller = ref<HTMLElement | null>(null);
const categoryMenuOpen = ref(false);
let pinnedToBottom = true;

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

function networkLabel(network: Network): string {
  switch (network) {
    case "whatsapp":
      return "WhatsApp";
    case "telegram":
      return "Telegram";
    case "discord":
      return "Discord";
    case "matrix":
      return "Matrix";
  }
}

function formatTime(ts: number): string {
  const ms = ts < 1_000_000_000_000 ? ts * 1000 : ts;
  const date = new Date(ms);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  return date.toLocaleTimeString([], {
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  });
}

function dateKey(ts: number): string {
  const ms = ts < 1_000_000_000_000 ? ts * 1000 : ts;
  const d = new Date(ms);
  return `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
}

function formatDateDivider(ts: number): string {
  const ms = ts < 1_000_000_000_000 ? ts * 1000 : ts;
  const date = new Date(ms);
  const now = new Date();
  if (dateKey(ts) === dateKey(now.getTime())) {
    return "Today";
  }
  const yesterday = new Date(now);
  yesterday.setDate(now.getDate() - 1);
  if (dateKey(ts) === dateKey(yesterday.getTime())) {
    return "Yesterday";
  }
  return date.toLocaleDateString([], {
    weekday: "short",
    month: "short",
    day: "numeric",
  });
}

function itemDisplayText(item: TimelineItem): string {
  if (item.kind === "redacted") {
    return "Message deleted";
  }
  if (item.kind === "text" || item.kind === "notice") {
    return item.body ?? "";
  }
  const label = item.kind.charAt(0).toUpperCase() + item.kind.slice(1);
  return item.body ? `[${label}] ${item.body}` : `[${label}]`;
}

function senderLabel(item: TimelineItem): string {
  if (item.sender_name && item.sender_name.trim().length > 0) {
    return item.sender_name;
  }
  return item.sender.replace(/^@/, "").split(":")[0] || item.sender;
}

const groupedItems = computed(() => {
  const result: { item: TimelineItem; showDate: boolean; dateLabel: string }[] = [];
  let prevKey = "";
  for (const item of props.items) {
    const key = dateKey(item.ts);
    const showDate = key !== prevKey;
    prevKey = key;
    result.push({
      item,
      showDate,
      dateLabel: showDate ? formatDateDivider(item.ts) : "",
    });
  }
  return result;
});

function scrollToBottom(): void {
  const el = scroller.value;
  if (!el) {
    return;
  }
  el.scrollTop = el.scrollHeight;
}

function onScroll(): void {
  const el = scroller.value;
  if (!el) {
    return;
  }
  const distanceFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
  pinnedToBottom = distanceFromBottom < 80;
}

watch(
  () => props.room?.room_id,
  () => {
    categoryMenuOpen.value = false;
    pinnedToBottom = true;
    void nextTick(() => scrollToBottom());
  },
);

watch(
  () => props.items.length,
  (nextLen, prevLen) => {
    if (nextLen > prevLen && pinnedToBottom) {
      void nextTick(() => scrollToBottom());
    }
  },
);

function handleSend(): void {
  const value = draft.value;
  if (!value.trim() || props.sending || !props.room) {
    return;
  }
  draft.value = "";
  pinnedToBottom = true;
  emit("send", value);
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === "Enter" && !event.shiftKey) {
    event.preventDefault();
    handleSend();
  }
}

function isRoomInFolder(folder: Folder): boolean {
  if (!props.room) {
    return false;
  }
  return folder.rooms.includes(props.room.room_id);
}
</script>

<template>
  <section class="chat-pane" @click="categoryMenuOpen = false">
    <div v-if="!room" class="chat-empty">
      <p class="chat-empty-title">Select a conversation</p>
      <p class="chat-empty-sub">Choose a WhatsApp or Telegram chat from the sidebar to read and reply.</p>
    </div>

    <template v-else>
      <header class="chat-header">
        <div class="chat-header-left">
          <button
            type="button"
            class="back-btn"
            aria-label="Back to chats"
            @click="emit('back')"
          >
            ‹ Back
          </button>
          <span class="network-badge" :data-network="room.network">
            {{ networkBadge(room.network) }}
          </span>
          <div class="chat-header-meta">
            <h2 class="chat-title">{{ room.name || room.room_id }}</h2>
            <span class="chat-subtitle">
              {{ networkLabel(room.network) }}
              <template v-if="room.is_pinned"> · Pinned</template>
              <template v-if="room.is_muted"> · Muted</template>
              <template v-if="room.is_archived"> · Archived</template>
            </span>
          </div>
        </div>

        <div class="chat-header-actions" @click.stop>
          <button
            type="button"
            class="action-btn"
            :class="{ active: room.is_pinned }"
            @click="emit('toggle-pin', room.room_id)"
          >
            {{ room.is_pinned ? "Unpin" : "Pin" }}
          </button>
          <button
            type="button"
            class="action-btn"
            :class="{ active: room.is_muted }"
            @click="emit('toggle-mute', room.room_id)"
          >
            {{ room.is_muted ? "Unmute" : "Mute" }}
          </button>
          <button
            type="button"
            class="action-btn"
            :class="{ active: room.is_archived }"
            @click="emit('toggle-archive', room.room_id)"
          >
            {{ room.is_archived ? "Unarchive" : "Archive" }}
          </button>

          <div class="popover-anchor">
            <button
              type="button"
              class="action-btn"
              @click="categoryMenuOpen = !categoryMenuOpen"
            >
              Category
            </button>
            <div v-if="categoryMenuOpen" class="category-popover">
              <div v-if="folders.length === 0" class="popover-empty">
                No categories yet
              </div>
              <label
                v-for="folder in folders"
                :key="folder.id"
                class="popover-item"
              >
                <input
                  type="checkbox"
                  :checked="isRoomInFolder(folder)"
                  @change="emit('toggle-folder', folder.id, room.room_id)"
                />
                <span>{{ folder.name }}</span>
              </label>
              <button
                type="button"
                class="popover-manage-btn"
                @click="
                  categoryMenuOpen = false;
                  emit('open-categories');
                "
              >
                + Manage categories
              </button>
            </div>
          </div>
        </div>
      </header>

      <div ref="scroller" class="timeline-scroll" @scroll="onScroll">
        <div v-if="loading && items.length === 0" class="timeline-status">
          Loading messages…
        </div>

        <template v-else>
          <div v-if="!reachedStart && items.length > 0" class="load-older-wrap">
            <button
              type="button"
              class="ghost-btn"
              :disabled="paginating"
              @click="emit('load-older')"
            >
              {{ paginating ? "Loading…" : "Load older messages" }}
            </button>
          </div>

          <div v-if="items.length === 0" class="timeline-status">
            No messages loaded yet.
          </div>

          <div class="messages-list">
            <template v-for="entry in groupedItems" :key="entry.item.event_id">
              <div v-if="entry.showDate" class="date-divider">
                <span>{{ entry.dateLabel }}</span>
              </div>

              <div
                class="message-row"
                :class="{ own: entry.item.is_own }"
              >
                <div
                  class="message-bubble"
                  :class="{
                    own: entry.item.is_own,
                    redacted: entry.item.kind === 'redacted',
                    media:
                      entry.item.kind !== 'text' &&
                      entry.item.kind !== 'notice' &&
                      entry.item.kind !== 'redacted',
                  }"
                >
                  <div
                    v-if="!entry.item.is_own && !room.is_dm"
                    class="message-sender"
                  >
                    {{ senderLabel(entry.item) }}
                  </div>
                  <div class="message-text">
                    {{ itemDisplayText(entry.item) }}
                  </div>
                  <div class="message-meta">
                    <span v-if="entry.item.edited" class="meta-tag">edited</span>
                    <span v-if="entry.item.send_state === 'sending'" class="meta-tag">sending…</span>
                    <span v-else-if="entry.item.send_state === 'failed'" class="meta-tag failed">failed</span>
                    <time>{{ formatTime(entry.item.ts) }}</time>
                  </div>
                </div>
              </div>
            </template>
          </div>
        </template>
      </div>

      <form class="composer" @submit.prevent="handleSend">
        <textarea
          v-model="draft"
          class="composer-input"
          rows="1"
          placeholder="Message…"
          :disabled="sending"
          @keydown="handleKeydown"
        ></textarea>
        <button
          type="submit"
          class="send-btn"
          :disabled="sending || !draft.trim()"
        >
          Send
        </button>
      </form>
    </template>
  </section>
</template>

<style scoped>
.chat-pane {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  background: var(--bg);
}

.chat-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 24px;
  text-align: center;
}

.chat-empty-title {
  margin: 0;
  font-size: 0.9375rem;
  font-weight: 600;
}

.chat-empty-sub {
  margin: 0;
  font-size: 0.8125rem;
  color: var(--text-muted);
}

.chat-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: calc(10px + env(safe-area-inset-top)) calc(16px + env(safe-area-inset-right)) 10px calc(16px + env(safe-area-inset-left));
  background: var(--surface);
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}

.back-btn {
  display: none;
  align-items: center;
  justify-content: center;
  height: 30px;
  padding: 0 9px 0 6px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: transparent;
  color: var(--accent);
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 500;
  cursor: pointer;
  flex-shrink: 0;
}

.back-btn:hover {
  background: var(--row-hover);
}

.chat-header-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.chat-header-meta {
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.chat-title {
  margin: 0;
  font-size: 0.9375rem;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chat-subtitle {
  font-size: 0.75rem;
  color: var(--text-muted);
}

.chat-header-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.action-btn {
  height: 28px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: transparent;
  color: var(--text);
  font: inherit;
  font-size: 0.75rem;
  font-weight: 500;
  cursor: pointer;
}

.action-btn:hover {
  background: var(--row-hover);
}

.action-btn.active {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-text);
}

.popover-anchor {
  position: relative;
}

.category-popover {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  min-width: 190px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 6px;
  box-shadow: 0 10px 28px rgba(0, 0, 0, 0.16);
  z-index: 20;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.popover-empty {
  padding: 6px 8px;
  font-size: 0.75rem;
  color: var(--text-muted);
}

.popover-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 6px;
  font-size: 0.8125rem;
  cursor: pointer;
}

.popover-item:hover {
  background: var(--row-hover);
}

.popover-manage-btn {
  margin-top: 4px;
  padding: 6px 8px;
  border: none;
  border-top: 1px solid var(--border);
  background: transparent;
  color: var(--accent);
  font: inherit;
  font-size: 0.75rem;
  font-weight: 500;
  text-align: left;
  cursor: pointer;
}

.timeline-scroll {
  flex: 1;
  overflow-y: auto;
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
}

.timeline-status {
  margin: auto;
  font-size: 0.8125rem;
  color: var(--text-muted);
}

.load-older-wrap {
  display: flex;
  justify-content: center;
  margin-bottom: 12px;
}

.messages-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.date-divider {
  display: flex;
  justify-content: center;
  margin: 10px 0 6px;
}

.date-divider span {
  padding: 2px 10px;
  border-radius: 999px;
  background: var(--surface);
  border: 1px solid var(--border);
  font-size: 0.6875rem;
  color: var(--text-muted);
}

.message-row {
  display: flex;
  justify-content: flex-start;
}

.message-row.own {
  justify-content: flex-end;
}

.message-bubble {
  max-width: min(74%, 560px);
  padding: 8px 11px;
  border-radius: 13px;
  background: var(--surface);
  border: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.message-bubble.own {
  background: var(--accent);
  border-color: transparent;
  color: var(--accent-text);
}

.message-bubble.redacted {
  opacity: 0.65;
  font-style: italic;
}

.message-bubble.media .message-text {
  font-style: italic;
}

.message-sender {
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--accent);
}

.message-text {
  font-size: 0.875rem;
  line-height: 1.4;
  white-space: pre-wrap;
  word-break: break-word;
}

.message-meta {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  font-size: 0.6875rem;
  opacity: 0.72;
  font-variant-numeric: tabular-nums;
}

.meta-tag.failed {
  color: var(--danger);
  opacity: 1;
}

.composer {
  display: flex;
  align-items: flex-end;
  gap: 8px;
  padding: 10px calc(14px + env(safe-area-inset-right)) calc(10px + env(safe-area-inset-bottom)) calc(14px + env(safe-area-inset-left));
  background: var(--surface);
  border-top: 1px solid var(--border);
  flex-shrink: 0;
}

.composer-input {
  flex: 1;
  min-height: 36px;
  max-height: 120px;
  padding: 8px 11px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--input-bg);
  color: var(--text);
  font: inherit;
  font-size: 0.875rem;
  line-height: 1.35;
  resize: none;
  outline: none;
}

.composer-input:focus {
  border-color: var(--accent);
}

.send-btn {
  height: 36px;
  padding: 0 14px;
  border: none;
  border-radius: 10px;
  background: var(--accent);
  color: var(--accent-text);
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 500;
  cursor: pointer;
  flex-shrink: 0;
}

.send-btn:disabled {
  opacity: 0.5;
  cursor: default;
}

@media (max-width: 720px) {
  .back-btn {
    display: inline-flex;
  }

  .chat-header {
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
    padding: calc(10px + env(safe-area-inset-top)) calc(12px + env(safe-area-inset-right)) 10px calc(12px + env(safe-area-inset-left));
  }

  .chat-header-left {
    gap: 8px;
  }

  .chat-header-actions {
    flex-wrap: wrap;
    gap: 6px;
  }

  .action-btn {
    padding: 0 9px;
  }

  .popover-anchor {
    margin-left: auto;
  }

  .category-popover {
    max-width: calc(100vw - 24px);
  }

  .timeline-scroll {
    padding: 12px 10px;
  }

  .message-bubble {
    max-width: 85%;
  }

  .composer {
    padding: 8px calc(10px + env(safe-area-inset-right)) calc(8px + env(safe-area-inset-bottom)) calc(10px + env(safe-area-inset-left));
  }
}
</style>
