<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import {
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from "reka-ui";
import { HugeiconsIcon } from "@hugeicons/vue";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import ViewOffIcon from "@hugeicons/core-free-icons/ViewOffIcon";
import File01Icon from "@hugeicons/core-free-icons/File01Icon";
import Mic01Icon from "@hugeicons/core-free-icons/Mic01Icon";
import PlayIcon from "@hugeicons/core-free-icons/PlayIcon";
import { peekRoom, type RoomSummary, type TimelineItem } from "@/lib/ipc";
import { networkLabel, formatTime, toEpochMs } from "@/lib/format";
import { sidebarWidth } from "@/lib/prefs";
import { renderRichMessage } from "@/lib/richtext";
import {
  formatDuration,
  formatFileSize,
  getCachedMediaUrl,
  loadMediaUrl,
} from "@/lib/media";
import RoomAvatar from "@/components/RoomAvatar.vue";

const props = defineProps<{ room: RoomSummary | null }>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "open", roomId: string): void;
}>();

const items = ref<TimelineItem[]>([]);
const loading = ref(false);
const errorText = ref<string | null>(null);
const thumbs = ref<Record<string, string>>({});
const scroller = ref<HTMLElement | null>(null);
let loadToken = 0;

const previewItems = computed(() => items.value);

async function loadPreview(room: RoomSummary | null): Promise<void> {
  loadToken += 1;
  const token = loadToken;
  thumbs.value = {};
  errorText.value = null;
  if (!room) {
    items.value = [];
    return;
  }
  loading.value = true;
  try {
    const next = await peekRoom(room.room_id, 20);
    if (token === loadToken) {
      items.value = next;
      void loadThumbs(next);
    }
  } catch (err) {
    if (token === loadToken) {
      items.value = [];
      errorText.value =
        err instanceof Error ? err.message : String(err ?? "Could not load preview");
    }
  } finally {
    if (token === loadToken) {
      loading.value = false;
      await nextTick();
      if (token === loadToken && scroller.value) {
        scroller.value.scrollTop = scroller.value.scrollHeight;
      }
    }
  }
}

function scrollToBottomIfNear(): void {
  const el = scroller.value;
  if (!el) {
    return;
  }
  if (el.scrollHeight - el.scrollTop - el.clientHeight <= 48) {
    void nextTick(() => {
      if (scroller.value) {
        scroller.value.scrollTop = scroller.value.scrollHeight;
      }
    });
  }
}

function loadThumbs(list: TimelineItem[]): void {
  for (const item of list) {
    if (item.kind !== "image" && item.kind !== "sticker") {
      continue;
    }
    const source = item.media?.thumbnail_source;
    if (!source) {
      continue;
    }
    const cached = getCachedMediaUrl(source, { mode: "file" });
    if (cached) {
      thumbs.value = { ...thumbs.value, [item.event_id]: cached };
      continue;
    }
    void loadMediaUrl(source, item.media?.thumbnail_mime ?? "image/webp", {
      mode: "file",
    })
      .then((url) => {
        const el = scroller.value;
        const nearBottom =
          !el || el.scrollHeight - el.scrollTop - el.clientHeight <= 48;
        thumbs.value = { ...thumbs.value, [item.event_id]: url };
        if (nearBottom) {
          void nextTick(() => {
            if (scroller.value) {
              scroller.value.scrollTop = scroller.value.scrollHeight;
            }
          });
        }
      })
      .catch(() => {});
  }
}

function mediaLabel(item: TimelineItem): string {
  const media = item.media;
  const parts: string[] = [];
  if (media?.is_voice) {
    parts.push("Voice note");
  } else if (item.kind === "video") {
    parts.push("Video");
  } else if (item.kind === "audio") {
    parts.push("Audio");
  } else {
    parts.push(media?.filename || "File");
  }
  if (media?.duration_ms) {
    parts.push(formatDuration(media.duration_ms));
  }
  if (media?.size) {
    parts.push(formatFileSize(media.size));
  }
  return parts.join(" · ");
}

function mediaIcon(item: TimelineItem) {
  if (item.kind === "video") {
    return PlayIcon;
  }
  if (item.media?.is_voice || item.kind === "audio") {
    return Mic01Icon;
  }
  return File01Icon;
}

watch(
  () => props.room?.room_id,
  () => {
    void loadPreview(props.room);
  },
  { immediate: true },
);
</script>

<template>
  <DialogRoot
    :open="Boolean(room)"
    @update:open="(open) => { if (!open) emit('close'); }"
  >
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-40 bg-transparent" />
      <DialogContent
        :style="{ '--peek-left': `${sidebarWidth + 12}px` }"
        class="fixed bottom-4 left-4 top-4 z-50 flex w-[min(360px,calc(100vw-2rem))] flex-col overflow-hidden rounded-[14px] border border-border bg-background shadow-float outline-none md:left-[var(--peek-left)]"
      >
        <DialogTitle class="sr-only">
          Preview of {{ room?.name || room?.room_id || "chat" }}
        </DialogTitle>
        <DialogDescription class="sr-only">
          Read-only preview. It does not mark the chat read.
        </DialogDescription>

        <header
          v-if="room"
          class="flex shrink-0 items-center gap-2.5 border-b border-border px-3 py-2.5"
        >
          <RoomAvatar
            :name="room.name || room.room_id"
            :room-id="room.room_id"
            :network="room.network"
            :avatar-url="room.avatar_url"
            :is-dm="room.is_dm"
            size="sm"
            cutout="canvas"
          />
          <div class="min-w-0 flex-1">
            <p class="truncate text-[0.875rem] font-semibold leading-tight text-foreground">
              {{ room.name || room.room_id }}
            </p>
            <p class="truncate text-[0.6875rem] text-muted-foreground">
              {{ networkLabel(room.network) }}
              <span v-if="room.unread_count > 0"> · {{ room.unread_count }} unread</span>
            </p>
          </div>
          <button
            type="button"
            class="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
            aria-label="Close preview"
            @click="emit('close')"
          >
            <HugeiconsIcon :icon="Cancel01Icon" :size="15" :stroke-width="1.75" aria-hidden="true" />
          </button>
        </header>

        <div ref="scroller" class="min-h-0 flex-1 overflow-y-auto px-3 py-3">
          <p v-if="loading" class="py-6 text-center text-[0.8125rem] text-muted-foreground" role="status">
            Loading preview…
          </p>
          <p v-else-if="errorText" class="py-6 text-center text-[0.8125rem] text-destructive">
            {{ errorText }}
          </p>
          <p v-else-if="previewItems.length === 0" class="py-6 text-center text-[0.8125rem] text-muted-foreground">
            No messages yet
          </p>
          <ul v-else class="flex flex-col gap-2">
            <li
              v-for="item in previewItems"
              :key="item.event_id"
              class="flex flex-col gap-0.5"
              :class="item.is_own ? 'items-end' : 'items-start'"
            >
              <span
                v-if="!item.is_own && !room?.is_dm && item.sender_name"
                class="px-1 text-[0.6875rem] font-medium text-muted-foreground"
              >
                {{ item.sender_name }}
              </span>
              <div
                class="max-w-[85%] rounded-[12px] px-2.5 py-1.5 text-[0.8125rem] leading-[1.35]"
                :class="
                  item.kind === 'redacted'
                    ? 'bg-sidebar border border-border text-muted-foreground'
                    : item.is_own
                      ? 'bg-primary text-primary-foreground'
                      : 'bg-bubble-in text-bubble-in-foreground'
                "
              >
                <template v-if="thumbs[item.event_id]">
                  <div
                    :style="
                      item.media?.width && item.media?.height
                        ? { aspectRatio: `${item.media.width} / ${item.media.height}` }
                        : undefined
                    "
                    class="max-h-40 max-w-[240px] overflow-hidden rounded-[8px]"
                  >
                    <img
                      :src="thumbs[item.event_id]"
                      :width="item.media?.width || 240"
                      :height="item.media?.height || 180"
                      alt=""
                      class="max-h-40 max-w-[240px] w-auto rounded-[8px] object-cover"
                      @load="scrollToBottomIfNear"
                    />
                  </div>
                  <div
                    v-if="item.body"
                    class="mt-1 rich-body [overflow-wrap:anywhere]"
                    :class="item.is_own ? 'rich-body-own' : undefined"
                    v-html="renderRichMessage(item.body, Boolean(item.reply_to))"
                  />
                </template>
                <template
                  v-else-if="item.kind === 'video' || item.kind === 'audio' || item.kind === 'file'"
                >
                  <span
                    class="flex items-center gap-1.5 text-[0.75rem]"
                    :class="item.is_own ? 'text-bubble-out-meta' : 'text-muted-foreground'"
                  >
                    <HugeiconsIcon
                      :icon="mediaIcon(item)"
                      :size="14"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                    <span class="truncate">{{ mediaLabel(item) }}</span>
                  </span>
                  <div
                    v-if="item.body"
                    class="mt-1 rich-body [overflow-wrap:anywhere]"
                    :class="item.is_own ? 'rich-body-own' : undefined"
                    v-html="renderRichMessage(item.body, Boolean(item.reply_to))"
                  />
                </template>
                <template v-else-if="item.kind === 'image' || item.kind === 'sticker'">
                  <span
                    class="text-[0.75rem]"
                    :class="item.is_own ? 'text-bubble-out-meta' : 'text-muted-foreground'"
                  >
                    Image
                  </span>
                  <div
                    v-if="item.body"
                    class="mt-1 rich-body [overflow-wrap:anywhere]"
                    :class="item.is_own ? 'rich-body-own' : undefined"
                    v-html="renderRichMessage(item.body, Boolean(item.reply_to))"
                  />
                </template>
                <span v-else-if="item.kind === 'redacted'" class="italic">
                  Message deleted
                </span>
                <div
                  v-else
                  class="rich-body [overflow-wrap:anywhere]"
                  :class="item.is_own ? 'rich-body-own' : undefined"
                  v-html="renderRichMessage(item.body || item.kind, Boolean(item.reply_to))"
                />
              </div>
              <time class="px-1 text-[0.625rem] tabular-nums text-muted-foreground" :datetime="new Date(toEpochMs(item.ts)).toISOString()">
                {{ formatTime(item.ts) }}
              </time>
            </li>
          </ul>
        </div>

        <footer
          v-if="room"
          class="flex shrink-0 flex-col gap-2 border-t border-border px-3 py-2.5"
        >
          <p class="flex items-center gap-1.5 text-[0.6875rem] text-muted-foreground">
            <HugeiconsIcon :icon="ViewOffIcon" :size="11" :stroke-width="1.75" aria-hidden="true" />
            Meld won't mark this chat read.
          </p>
          <div class="flex items-center justify-between gap-2">
            <span class="text-[0.625rem] text-muted-foreground">Esc to close</span>
            <button
              type="button"
              class="inline-flex h-8 items-center justify-center rounded-[8px] bg-primary px-3 text-[0.75rem] font-semibold text-primary-foreground transition-colors hover:bg-primary/90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              @click="emit('open', room.room_id)"
            >
              Open chat
            </button>
          </div>
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
