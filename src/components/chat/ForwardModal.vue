<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Search01Icon from "@hugeicons/core-free-icons/Search01Icon";
import RoomAvatar from "@/components/RoomAvatar.vue";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { networkLabel } from "@/lib/format";
import { forwardMessage, type RoomSummary, type TimelineItem } from "@/lib/ipc";
import { stripReplyFallback } from "@/lib/richtext";
import { showToast } from "@/lib/toast";

const props = defineProps<{
  item: TimelineItem | null;
  sourceRoomId: string | null;
  rooms: RoomSummary[];
  showAccountBadge?: boolean;
}>();

const emit = defineEmits<{
  (e: "close"): void;
}>();

const query = ref("");
const activeIndex = ref(0);
const sending = ref(false);
const errorText = ref<string | null>(null);
const inputRef = ref<HTMLInputElement | null>(null);
const listRef = ref<HTMLElement | null>(null);

const isOpen = computed(() => Boolean(props.item && props.sourceRoomId));

const previewText = computed(() => {
  const item = props.item;
  if (!item) {
    return "";
  }
  if (item.kind === "text") {
    const raw = item.body ?? "";
    return (item.reply_to ? stripReplyFallback(raw) : raw).replace(/\s+/g, " ").trim();
  }
  const label =
    item.kind === "image"
      ? item.media?.is_gif
        ? "GIF"
        : "Photo"
      : item.kind === "video"
        ? item.media?.is_gif
          ? "GIF"
          : "Video"
        : item.kind === "audio"
          ? "Audio"
          : item.kind === "file"
            ? item.media?.filename?.trim() || "File"
            : "Message";
  const caption = item.body?.replace(/\s+/g, " ").trim();
  return caption && item.kind !== "file" ? `${label}: ${caption}` : caption ? `${label} · ${caption}` : label;
});

const filteredRooms = computed<RoomSummary[]>(() => {
  const q = query.value.trim().toLowerCase();
  const matches = (room: RoomSummary) => {
    if (!q) return true;
    return (
      room.name.toLowerCase().includes(q) ||
      room.room_id.toLowerCase().includes(q) ||
      (room.account_label?.toLowerCase().includes(q) ?? false)
    );
  };

  const activeOther = props.rooms.filter(
    (room) => !room.is_archived && room.room_id !== props.sourceRoomId && matches(room),
  );
  const current = props.rooms.filter(
    (room) => room.room_id === props.sourceRoomId && matches(room),
  );
  if (!q) {
    return [...activeOther, ...current.filter((room) => !room.is_archived)];
  }
  const archivedOther = props.rooms.filter(
    (room) => room.is_archived && room.room_id !== props.sourceRoomId && matches(room),
  );
  return [...activeOther, ...archivedOther, ...current];
});

function scrollActiveIntoView(): void {
  void nextTick(() => {
    const container = listRef.value;
    if (!container) return;
    const row = container.querySelector<HTMLElement>(`[data-forward-index="${activeIndex.value}"]`);
    row?.scrollIntoView({ block: "nearest" });
  });
}

function accountSuffix(room: RoomSummary): string {
  if (
    props.showAccountBadge &&
    room.network === "whatsapp" &&
    room.account_label?.trim()
  ) {
    return ` · ${room.account_label.trim()}`;
  }
  return "";
}

async function selectTarget(target: RoomSummary): Promise<void> {
  if (!props.item || !props.sourceRoomId || sending.value) {
    return;
  }
  sending.value = true;
  errorText.value = null;
  try {
    await forwardMessage(props.sourceRoomId, props.item.event_id, target.room_id);
    showToast(`Forwarded to ${target.name || target.room_id}`);
    emit("close");
  } catch (err) {
    errorText.value =
      err instanceof Error ? err.message : String(err ?? "Could not forward message");
  } finally {
    sending.value = false;
  }
}

function onInputKeydown(event: KeyboardEvent): void {
  const list = filteredRooms.value;
  if (event.key === "ArrowDown") {
    if (list.length === 0) return;
    event.preventDefault();
    activeIndex.value = (activeIndex.value + 1) % list.length;
    scrollActiveIntoView();
  } else if (event.key === "ArrowUp") {
    if (list.length === 0) return;
    event.preventDefault();
    activeIndex.value = (activeIndex.value - 1 + list.length) % list.length;
    scrollActiveIntoView();
  } else if (event.key === "Enter") {
    const target = list[activeIndex.value];
    if (!target) return;
    event.preventDefault();
    void selectTarget(target);
  }
}

watch(isOpen, (open) => {
  if (open) {
    query.value = "";
    activeIndex.value = 0;
    errorText.value = null;
    sending.value = false;
    void nextTick(() => {
      inputRef.value?.focus();
    });
  }
});

watch(filteredRooms, (list) => {
  if (list.length === 0) {
    activeIndex.value = 0;
  } else if (activeIndex.value >= list.length) {
    activeIndex.value = list.length - 1;
  }
});
</script>

<template>
  <Dialog
    :open="isOpen"
    @update:open="(open) => { if (!open) emit('close'); }"
  >
    <DialogContent class="max-w-[440px] gap-0 p-0 overflow-hidden">
      <DialogHeader class="px-5 pt-5 pb-3 pr-12">
        <DialogTitle class="text-[1.0625rem] font-semibold tracking-[-0.02em]">
          Forward message
        </DialogTitle>
        <DialogDescription class="sr-only">
          Choose a chat to forward this message to.
        </DialogDescription>
      </DialogHeader>

      <div v-if="previewText" class="px-5 pb-3">
        <p class="rounded-[10px] border border-border bg-sidebar px-3 py-2 text-[0.8125rem] text-muted-foreground truncate">
          {{ previewText }}
        </p>
      </div>

      <div class="px-5 pb-3">
        <div class="relative flex items-center">
          <HugeiconsIcon
            :icon="Search01Icon"
            :size="16"
            :stroke-width="1.75"
            class="pointer-events-none absolute left-3 text-muted-foreground"
            aria-hidden="true"
          />
          <input
            ref="inputRef"
            v-model="query"
            type="text"
            placeholder="Filter chats…"
            aria-label="Filter chats"
            :disabled="sending"
            class="h-10 w-full rounded-[10px] border border-border bg-background pl-9 pr-3 text-[0.875rem] text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-ring"
            @keydown="onInputKeydown"
          />
        </div>
      </div>

      <div
        v-if="errorText"
        role="alert"
        class="mx-5 mb-3 flex items-start gap-2 rounded-[10px] border border-border bg-destructive-subtle px-3 py-2 text-[0.8125rem] text-destructive"
      >
        <HugeiconsIcon
          :icon="AlertCircleIcon"
          :size="16"
          :stroke-width="1.75"
          class="shrink-0 mt-0.5"
          aria-hidden="true"
        />
        <span class="min-w-0 [overflow-wrap:anywhere]">{{ errorText }}</span>
      </div>

      <div
        ref="listRef"
        role="listbox"
        aria-label="Chats"
        class="max-h-[320px] overflow-y-auto border-t border-border px-2 py-2"
      >
        <div
          v-if="filteredRooms.length === 0"
          class="py-8 text-center text-[0.8125rem] text-muted-foreground"
        >
          No matching chats
        </div>

        <button
          v-for="(target, index) in filteredRooms"
          :key="target.room_id"
          type="button"
          role="option"
          :aria-selected="index === activeIndex"
          :data-forward-index="index"
          :disabled="sending"
          class="flex w-full items-center gap-3 rounded-[10px] px-2.5 py-2 text-left transition-colors disabled:opacity-60 focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-ring"
          :class="index === activeIndex ? 'bg-accent text-foreground' : 'hover:bg-row-hover text-foreground'"
          @mouseenter="activeIndex = index"
          @click="selectTarget(target)"
        >
          <RoomAvatar
            :name="target.name || target.room_id"
            :room-id="target.room_id"
            :network="target.network"
            :avatar-url="target.avatar_url"
            :is-dm="target.is_dm"
            size="sm"
            cutout="canvas"
          />
          <div class="min-w-0 flex-1 flex flex-col">
            <div class="flex items-center gap-1.5 min-w-0">
              <span class="text-[0.875rem] font-medium truncate">
                {{ target.name || target.room_id }}
              </span>
              <span
                v-if="target.room_id === sourceRoomId"
                class="shrink-0 text-[0.6875rem] font-medium text-muted-foreground"
              >
                (Current)
              </span>
              <span
                v-if="target.is_archived"
                class="shrink-0 rounded-full border border-border bg-sidebar px-1.5 py-0.5 text-[0.625rem] font-medium leading-none text-muted-foreground"
              >
                Archived
              </span>
            </div>
            <span class="text-[0.75rem] text-muted-foreground truncate">
              {{ networkLabel(target.network) }}{{ accountSuffix(target) }}
            </span>
          </div>
        </button>
      </div>
    </DialogContent>
  </Dialog>
</template>
