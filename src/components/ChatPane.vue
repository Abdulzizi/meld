<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue";
import { HugeiconsIcon, type IconSvgObject } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Archive01Icon from "@hugeicons/core-free-icons/Archive01Icon";
import ArrowDown01Icon from "@hugeicons/core-free-icons/ArrowDown01Icon";
import ArrowLeft01Icon from "@hugeicons/core-free-icons/ArrowLeft01Icon";
import ArrowUp02Icon from "@hugeicons/core-free-icons/ArrowUp02Icon";
import BubbleChatIcon from "@hugeicons/core-free-icons/BubbleChatIcon";
import Delete02Icon from "@hugeicons/core-free-icons/Delete02Icon";
import File01Icon from "@hugeicons/core-free-icons/File01Icon";
import Folder01Icon from "@hugeicons/core-free-icons/Folder01Icon";
import FolderAddIcon from "@hugeicons/core-free-icons/FolderAddIcon";
import Image01Icon from "@hugeicons/core-free-icons/Image01Icon";
import Mic01Icon from "@hugeicons/core-free-icons/Mic01Icon";
import MoreHorizontalIcon from "@hugeicons/core-free-icons/MoreHorizontalIcon";
import Notification01Icon from "@hugeicons/core-free-icons/Notification01Icon";
import NotificationOff01Icon from "@hugeicons/core-free-icons/NotificationOff01Icon";
import PinIcon from "@hugeicons/core-free-icons/PinIcon";
import PinOffIcon from "@hugeicons/core-free-icons/PinOffIcon";
import Video01Icon from "@hugeicons/core-free-icons/Video01Icon";
import type { Folder, RoomSummary, TimelineItem } from "@/lib/ipc";
import {
  dateKey,
  formatDateDivider,
  formatTime,
  networkLabel,
  senderLabel,
  toEpochMs,
} from "@/lib/format";
import RoomAvatar from "./RoomAvatar.vue";
import { Button } from "./ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "./ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "./ui/tooltip";

interface ScrollAnchor {
  scrollHeight: number;
  scrollTop: number;
  firstEventId: string | null;
}

interface GroupedTimelineEntry {
  item: TimelineItem;
  showDate: boolean;
  dateLabel: string;
  isFirst: boolean;
  isLast: boolean;
}

interface MediaDescriptor {
  icon: IconSvgObject;
  label: string;
}

const CLUSTER_WINDOW_MS = 3 * 60 * 1000;

const props = defineProps<{
  room: RoomSummary | null;
  items: TimelineItem[];
  folders: Folder[];
  loading: boolean;
  paginating: boolean;
  reachedStart: boolean;
  sending: boolean;
  error?: string | null;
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
const textareaRef = ref<HTMLTextAreaElement | null>(null);
const showJumpButton = ref(false);

let pinnedToBottom = true;
let pendingAnchor: ScrollAnchor | null = null;

const roomTitle = computed(() =>
  props.room ? props.room.name || props.room.room_id : "",
);

const roomSubtitle = computed(() => {
  if (!props.room) {
    return "";
  }
  const parts = [networkLabel(props.room.network)];
  if (props.room.is_pinned) {
    parts.push("Pinned");
  }
  if (props.room.is_muted) {
    parts.push("Muted");
  }
  if (props.room.is_archived) {
    parts.push("Archived");
  }
  return parts.join(" · ");
});

const canSend = computed(
  () => !props.sending && draft.value.trim().length > 0,
);

function canCluster(a: TimelineItem, b: TimelineItem): boolean {
  if (a.kind === "notice" || b.kind === "notice") {
    return false;
  }
  if (a.sender !== b.sender || a.is_own !== b.is_own) {
    return false;
  }
  if (dateKey(a.ts) !== dateKey(b.ts)) {
    return false;
  }
  return Math.abs(toEpochMs(b.ts) - toEpochMs(a.ts)) <= CLUSTER_WINDOW_MS;
}

const groupedItems = computed<GroupedTimelineEntry[]>(() => {
  const list = props.items;
  const result: GroupedTimelineEntry[] = [];
  let prevKey = "";
  for (let i = 0; i < list.length; i += 1) {
    const item = list[i];
    const key = dateKey(item.ts);
    const showDate = key !== prevKey;
    prevKey = key;

    const prev = i > 0 ? list[i - 1] : null;
    const next = i < list.length - 1 ? list[i + 1] : null;

    result.push({
      item,
      showDate,
      dateLabel: showDate ? formatDateDivider(item.ts) : "",
      isFirst: !prev || !canCluster(prev, item),
      isLast: !next || !canCluster(item, next),
    });
  }
  return result;
});

function showInlineMeta(entry: GroupedTimelineEntry): boolean {
  return (
    entry.isLast ||
    entry.item.edited ||
    entry.item.send_state === "sending" ||
    entry.item.send_state === "failed"
  );
}

function bubbleRadiusClass(entry: GroupedTimelineEntry): string {
  const { isFirst, isLast, item } = entry;
  if (isFirst && isLast) {
    return "rounded-[18px]";
  }
  if (item.is_own) {
    if (isFirst) {
      return "rounded-[18px] rounded-br-[5px]";
    }
    if (isLast) {
      return "rounded-[18px] rounded-tr-[5px]";
    }
    return "rounded-[18px] rounded-r-[5px]";
  }
  if (isFirst) {
    return "rounded-[18px] rounded-bl-[5px]";
  }
  if (isLast) {
    return "rounded-[18px] rounded-tl-[5px]";
  }
  return "rounded-[18px] rounded-l-[5px]";
}

function bubbleSurfaceClass(item: TimelineItem): string {
  if (item.kind === "redacted") {
    return "bg-sidebar border border-border text-muted-foreground";
  }
  if (item.is_own) {
    return "bg-primary text-primary-foreground";
  }
  return "bg-bubble-in text-bubble-in-foreground";
}

function mediaDescriptor(kind: TimelineItem["kind"]): MediaDescriptor {
  switch (kind) {
    case "image":
      return { icon: Image01Icon, label: "Photo" };
    case "video":
      return { icon: Video01Icon, label: "Video" };
    case "audio":
      return { icon: Mic01Icon, label: "Audio" };
    case "file":
      return { icon: File01Icon, label: "File" };
    default:
      return { icon: AlertCircleIcon, label: "Unsupported message" };
  }
}

function toIsoString(ts: number): string | undefined {
  const date = new Date(toEpochMs(ts));
  if (Number.isNaN(date.getTime())) {
    return undefined;
  }
  return date.toISOString();
}

function scrollToBottom(smooth = false): void {
  const el = scroller.value;
  if (!el) {
    return;
  }
  const reduced =
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (smooth && !reduced) {
    el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
  } else {
    el.scrollTop = el.scrollHeight;
  }
  pinnedToBottom = true;
  showJumpButton.value = false;
}

function onScroll(): void {
  const el = scroller.value;
  if (!el) {
    return;
  }
  const distanceFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
  pinnedToBottom = distanceFromBottom < 80;
  showJumpButton.value = distanceFromBottom > 240;
}

function requestLoadOlder(): void {
  if (props.paginating || props.reachedStart) {
    return;
  }
  const el = scroller.value;
  if (el) {
    pendingAnchor = {
      scrollHeight: el.scrollHeight,
      scrollTop: el.scrollTop,
      firstEventId: props.items[0]?.event_id ?? null,
    };
  }
  emit("load-older");
}

function resizeComposer(): void {
  const el = textareaRef.value;
  if (!el) {
    return;
  }
  el.style.height = "auto";
  el.style.height = `${Math.min(el.scrollHeight, 120)}px`;
}

function resetComposerHeight(): void {
  const el = textareaRef.value;
  if (!el) {
    return;
  }
  el.style.height = "";
}

function handleSend(): void {
  const value = draft.value;
  if (!value.trim() || props.sending || !props.room) {
    return;
  }
  draft.value = "";
  resetComposerHeight();
  pinnedToBottom = true;
  showJumpButton.value = false;
  emit("send", value);
  void nextTick(() => scrollToBottom(false));
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === "Enter" && !event.shiftKey && !event.isComposing) {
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

function onTogglePin(): void {
  if (props.room) {
    emit("toggle-pin", props.room.room_id);
  }
}

function onToggleMute(): void {
  if (props.room) {
    emit("toggle-mute", props.room.room_id);
  }
}

function onToggleArchive(): void {
  if (props.room) {
    emit("toggle-archive", props.room.room_id);
  }
}

function onToggleFolder(folderId: string): void {
  if (props.room) {
    emit("toggle-folder", folderId, props.room.room_id);
  }
}

onMounted(() => {
  if (props.room && props.items.length > 0) {
    void nextTick(() => scrollToBottom(false));
  }
});

watch(
  () => props.room?.room_id,
  () => {
    pendingAnchor = null;
    showJumpButton.value = false;
    pinnedToBottom = true;
    void nextTick(() => {
      if (draft.value.length > 0) {
        resizeComposer();
      } else {
        resetComposerHeight();
      }
      scrollToBottom(false);
    });
  },
);

watch(
  () => [props.items.length, props.items[0]?.event_id ?? null] as const,
  ([nextLen, nextFirstId], [prevLen]) => {
    const anchor = pendingAnchor;
    if (anchor && nextFirstId !== anchor.firstEventId) {
      pendingAnchor = null;
      void nextTick(() => {
        const el = scroller.value;
        if (!el) {
          return;
        }
        el.scrollTop = anchor.scrollTop + (el.scrollHeight - anchor.scrollHeight);
        onScroll();
      });
      return;
    }
    if (nextLen > prevLen && pinnedToBottom) {
      void nextTick(() => scrollToBottom(false));
    }
  },
);

watch(
  () => props.paginating,
  (isPaginating, wasPaginating) => {
    if (wasPaginating && !isPaginating && pendingAnchor) {
      void nextTick(() => {
        pendingAnchor = null;
      });
    }
  },
);
</script>

<template>
  <section
    class="relative flex-1 min-w-0 min-h-0 flex flex-col bg-background overflow-hidden"
    :aria-label="room ? roomTitle : 'Conversation'"
  >
    <div
      v-if="!room"
      class="flex-1 flex flex-col items-center justify-center gap-3 p-8 text-center bg-background"
    >
      <span
        class="inline-flex h-11 w-11 items-center justify-center rounded-full border border-border bg-sidebar text-muted-foreground"
        aria-hidden="true"
      >
        <HugeiconsIcon
          :icon="BubbleChatIcon"
          :size="20"
          :stroke-width="1.75"
          aria-hidden="true"
        />
      </span>
      <div class="flex flex-col items-center gap-1">
        <p class="text-[0.9375rem] font-semibold text-foreground">
          Select a chat to start messaging
        </p>
        <p class="text-[0.8125rem] text-muted-foreground max-w-[280px] leading-[1.4]">
          Choose a conversation from the sidebar to read and reply.
        </p>
      </div>
    </div>

    <template v-else>
      <div class="relative flex-1 min-h-0 flex flex-col">
        <div class="pointer-events-none absolute inset-x-0 top-0 z-10 flex flex-col">
          <header
            class="pointer-events-auto surface-glass h-[calc(56px+env(safe-area-inset-top))] pt-[env(safe-area-inset-top)] pl-[calc(0.5rem+env(safe-area-inset-left))] pr-[calc(0.5rem+env(safe-area-inset-right))] md:h-14 md:pt-0 md:px-4 border-b border-border flex items-center justify-between gap-3 shrink-0"
          >
            <div class="flex items-center gap-2.5 md:gap-3 min-w-0 flex-1">
              <button
                type="button"
                class="md:hidden inline-flex h-11 w-11 items-center justify-center rounded-[10px] text-accent-text hover:bg-row-hover transition-colors duration-150 shrink-0"
                aria-label="Back to chats"
                @click="emit('back')"
              >
                <HugeiconsIcon
                  :icon="ArrowLeft01Icon"
                  :size="20"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </button>

              <RoomAvatar
                :name="roomTitle"
                :room-id="room.room_id"
                :network="room.network"
                :avatar-url="room.avatar_url"
                :is-dm="room.is_dm"
                size="sm"
                cutout="canvas"
              />

              <div class="min-w-0 flex flex-col gap-0.5">
                <h2 class="text-[0.9375rem] font-semibold tracking-[-0.01em] text-foreground truncate leading-tight">
                  {{ roomTitle }}
                </h2>
                <span class="text-[0.75rem] text-muted-foreground truncate leading-tight">
                  {{ roomSubtitle }}
                </span>
              </div>
            </div>

            <div class="flex items-center gap-1 shrink-0">
              <div class="hidden md:flex items-center gap-1">
                <Tooltip>
                  <TooltipTrigger as-child>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      :aria-label="room.is_pinned ? 'Unpin chat' : 'Pin chat'"
                      :aria-pressed="room.is_pinned"
                      :class="room.is_pinned ? 'bg-accent text-accent-text' : undefined"
                      @click="onTogglePin"
                    >
                      <HugeiconsIcon
                        :icon="PinIcon"
                        :size="18"
                        :stroke-width="1.75"
                        aria-hidden="true"
                      />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent side="bottom">
                    {{ room.is_pinned ? "Unpin chat" : "Pin chat" }}
                  </TooltipContent>
                </Tooltip>

                <Tooltip>
                  <TooltipTrigger as-child>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      :aria-label="room.is_muted ? 'Unmute chat' : 'Mute chat'"
                      :aria-pressed="room.is_muted"
                      :class="room.is_muted ? 'bg-accent text-accent-text' : undefined"
                      @click="onToggleMute"
                    >
                      <HugeiconsIcon
                        :icon="room.is_muted ? NotificationOff01Icon : Notification01Icon"
                        :size="18"
                        :stroke-width="1.75"
                        aria-hidden="true"
                      />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent side="bottom">
                    {{ room.is_muted ? "Unmute chat" : "Mute chat" }}
                  </TooltipContent>
                </Tooltip>
              </div>

              <div class="hidden lg:flex items-center gap-1">
                <Tooltip>
                  <TooltipTrigger as-child>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      :aria-label="room.is_archived ? 'Unarchive chat' : 'Archive chat'"
                      :aria-pressed="room.is_archived"
                      :class="room.is_archived ? 'bg-accent text-accent-text' : undefined"
                      @click="onToggleArchive"
                    >
                      <HugeiconsIcon
                        :icon="Archive01Icon"
                        :size="18"
                        :stroke-width="1.75"
                        aria-hidden="true"
                      />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent side="bottom">
                    {{ room.is_archived ? "Unarchive chat" : "Archive chat" }}
                  </TooltipContent>
                </Tooltip>

                <DropdownMenu>
                  <Tooltip>
                    <TooltipTrigger as-child>
                      <DropdownMenuTrigger as-child>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          aria-label="Assign categories"
                        >
                          <HugeiconsIcon
                            :icon="Folder01Icon"
                            :size="18"
                            :stroke-width="1.75"
                            aria-hidden="true"
                          />
                        </Button>
                      </DropdownMenuTrigger>
                    </TooltipTrigger>
                    <TooltipContent side="bottom">Assign categories</TooltipContent>
                  </Tooltip>

                  <DropdownMenuContent align="end" class="w-52">
                    <DropdownMenuLabel>Categories</DropdownMenuLabel>
                    <div
                      v-if="folders.length === 0"
                      role="presentation"
                      class="px-2.5 py-1.5 text-[0.75rem] text-muted-foreground"
                    >
                      No categories yet
                    </div>
                    <DropdownMenuCheckboxItem
                      v-for="folder in folders"
                      :key="folder.id"
                      :model-value="isRoomInFolder(folder)"
                      @select.prevent
                      @update:model-value="onToggleFolder(folder.id)"
                    >
                      <span class="truncate">{{ folder.name }}</span>
                    </DropdownMenuCheckboxItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      variant="accent"
                      @select="emit('open-categories')"
                    >
                      <HugeiconsIcon
                        :icon="FolderAddIcon"
                        :size="16"
                        :stroke-width="1.75"
                        aria-hidden="true"
                      />
                      <span>Manage categories</span>
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>

              <div class="lg:hidden">
                <DropdownMenu>
                  <Tooltip>
                    <TooltipTrigger as-child>
                      <DropdownMenuTrigger as-child>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          aria-label="Chat actions"
                        >
                          <HugeiconsIcon
                            :icon="MoreHorizontalIcon"
                            :size="20"
                            :stroke-width="1.75"
                            aria-hidden="true"
                          />
                        </Button>
                      </DropdownMenuTrigger>
                    </TooltipTrigger>
                    <TooltipContent side="bottom">More actions</TooltipContent>
                  </Tooltip>

                  <DropdownMenuContent align="end" class="w-56">
                    <DropdownMenuItem class="md:hidden" @select="onTogglePin">
                      <HugeiconsIcon
                        :icon="room.is_pinned ? PinOffIcon : PinIcon"
                        :size="16"
                        :stroke-width="1.75"
                        aria-hidden="true"
                      />
                      <span>{{ room.is_pinned ? "Unpin chat" : "Pin chat" }}</span>
                    </DropdownMenuItem>
                    <DropdownMenuItem class="md:hidden" @select="onToggleMute">
                      <HugeiconsIcon
                        :icon="room.is_muted ? Notification01Icon : NotificationOff01Icon"
                        :size="16"
                        :stroke-width="1.75"
                        aria-hidden="true"
                      />
                      <span>{{ room.is_muted ? "Unmute chat" : "Mute chat" }}</span>
                    </DropdownMenuItem>
                    <DropdownMenuItem @select="onToggleArchive">
                      <HugeiconsIcon
                        :icon="Archive01Icon"
                        :size="16"
                        :stroke-width="1.75"
                        aria-hidden="true"
                      />
                      <span>{{ room.is_archived ? "Unarchive chat" : "Archive chat" }}</span>
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuLabel>Categories</DropdownMenuLabel>
                    <div
                      v-if="folders.length === 0"
                      role="presentation"
                      class="px-2.5 py-1.5 text-[0.75rem] text-muted-foreground"
                    >
                      No categories yet
                    </div>
                    <DropdownMenuCheckboxItem
                      v-for="folder in folders"
                      :key="folder.id"
                      :model-value="isRoomInFolder(folder)"
                      @select.prevent
                      @update:model-value="onToggleFolder(folder.id)"
                    >
                      <span class="truncate">{{ folder.name }}</span>
                    </DropdownMenuCheckboxItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      variant="accent"
                      @select="emit('open-categories')"
                    >
                      <HugeiconsIcon
                        :icon="FolderAddIcon"
                        :size="16"
                        :stroke-width="1.75"
                        aria-hidden="true"
                      />
                      <span>Manage categories</span>
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
            </div>
          </header>

          <div
            v-if="error"
            role="alert"
            class="pointer-events-auto md:hidden mx-3 mt-2 rounded-[10px] border border-border bg-destructive-subtle px-3 py-2 text-[0.8125rem] leading-[1.4] text-destructive flex items-start gap-2 shadow-float"
          >
            <HugeiconsIcon
              :icon="AlertCircleIcon"
              :size="16"
              :stroke-width="1.75"
              class="shrink-0 mt-0.5"
              aria-hidden="true"
            />
            <span class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</span>
          </div>
        </div>

        <div
          ref="scroller"
          class="flex-1 overflow-y-auto overflow-x-hidden pt-[calc(56px+env(safe-area-inset-top)+16px)] scroll-pt-[calc(56px+env(safe-area-inset-top)+16px)] md:pt-[72px] md:scroll-pt-[72px] pb-4 px-3 md:px-6 flex flex-col"
          @scroll="onScroll"
        >
          <div
            v-if="loading && items.length === 0"
            role="status"
            class="m-auto text-[0.8125rem] text-muted-foreground"
          >
            Loading messages...
          </div>

          <template v-else>
            <div
              v-if="items.length === 0"
              class="m-auto flex flex-col items-center gap-1 px-6 text-center"
            >
              <p class="text-[0.875rem] font-semibold text-foreground">
                No messages yet
              </p>
              <p class="text-[0.8125rem] text-muted-foreground max-w-[260px] leading-[1.4]">
                Send a message below to start the conversation.
              </p>
            </div>

            <div v-else class="mx-auto flex w-full max-w-[820px] flex-1 flex-col">
              <div
                v-if="!reachedStart"
                class="flex justify-center pb-4 shrink-0"
              >
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  :disabled="paginating"
                  @click="requestLoadOlder"
                >
                  {{ paginating ? "Loading older messages..." : "Load older messages" }}
                </Button>
              </div>

              <div class="mt-auto flex flex-col">
                <template v-for="entry in groupedItems" :key="entry.item.event_id">
                  <div v-if="entry.showDate" class="my-3.5 first:mt-0 flex justify-center">
                    <span
                      class="rounded-full border border-border bg-sidebar px-3 py-1 text-[0.75rem] font-medium leading-none text-muted-foreground tabular-nums"
                    >
                      {{ entry.dateLabel }}
                    </span>
                  </div>

                  <div
                    v-if="entry.item.kind === 'notice'"
                    class="max-w-[min(86%,520px)] mx-auto my-2 rounded-[14px] border border-border bg-sidebar px-3.5 py-2 text-[0.8125rem] leading-[1.4] text-muted-foreground whitespace-pre-wrap [overflow-wrap:anywhere]"
                  >
                    {{ entry.item.body ?? "" }}
                  </div>

                  <div
                    v-else
                    class="flex flex-col"
                    :class="[
                      entry.item.is_own ? 'items-end' : 'items-start',
                      entry.showDate
                        ? 'mt-0'
                        : entry.isFirst
                          ? 'mt-[10px]'
                          : 'mt-[2px]',
                    ]"
                  >
                    <span
                      v-if="!entry.item.is_own && !room.is_dm && entry.isFirst"
                      class="mb-1 ml-3 text-[0.75rem] font-medium text-muted-foreground"
                    >
                      {{ senderLabel(entry.item) }}
                    </span>

                    <div
                      class="group/msg flex items-end w-full"
                      :class="entry.item.is_own ? 'justify-end' : 'justify-start'"
                    >
                      <time
                        v-if="entry.item.is_own && !showInlineMeta(entry)"
                        :datetime="toIsoString(entry.item.ts)"
                        class="hidden md:inline-block opacity-0 group-hover/msg:opacity-100 transition-opacity duration-150 text-[0.6875rem] text-muted-foreground tabular-nums px-2 pb-1.5 select-none shrink-0"
                      >
                        {{ formatTime(entry.item.ts) }}
                      </time>

                      <div
                        class="max-w-[82%] md:max-w-[min(72%,560px)] min-w-0 px-3.5 py-2 flex flex-col"
                        :class="[
                          bubbleRadiusClass(entry),
                          bubbleSurfaceClass(entry.item),
                        ]"
                        :title="!showInlineMeta(entry) ? formatTime(entry.item.ts) : undefined"
                      >
                        <div
                          v-if="entry.item.kind === 'redacted'"
                          class="flex items-center gap-1.5 text-[0.875rem] md:text-[0.8125rem] leading-[1.42]"
                        >
                          <HugeiconsIcon
                            :icon="Delete02Icon"
                            :size="14"
                            :stroke-width="1.75"
                            class="shrink-0"
                            aria-hidden="true"
                          />
                          <span>Message deleted</span>
                        </div>

                        <div
                          v-else-if="entry.item.kind === 'text'"
                          class="text-[0.9375rem] md:text-[0.875rem] leading-[1.42] whitespace-pre-wrap [overflow-wrap:anywhere]"
                        >
                          {{ entry.item.body ?? "" }}
                        </div>

                        <div v-else class="flex items-center gap-2.5 min-w-0">
                          <span
                            class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full"
                            :class="
                              entry.item.is_own
                                ? 'bg-primary-foreground/15 text-primary-foreground'
                                : 'bg-background text-foreground'
                            "
                          >
                            <HugeiconsIcon
                              :icon="mediaDescriptor(entry.item.kind).icon"
                              :size="16"
                              :stroke-width="1.75"
                              aria-hidden="true"
                            />
                          </span>
                          <div class="min-w-0 flex flex-col gap-0.5">
                            <span
                              class="text-[0.9375rem] md:text-[0.875rem] font-medium leading-[1.35]"
                            >
                              {{ mediaDescriptor(entry.item.kind).label }}
                            </span>
                            <span
                              v-if="entry.item.body && entry.item.body.trim().length > 0"
                              class="text-[0.8125rem] leading-[1.35] whitespace-pre-wrap [overflow-wrap:anywhere]"
                              :class="
                                entry.item.is_own
                                  ? 'text-bubble-out-meta'
                                  : 'text-muted-foreground'
                              "
                            >
                              {{ entry.item.body }}
                            </span>
                          </div>
                        </div>

                        <div
                          v-if="showInlineMeta(entry)"
                          class="mt-1 flex items-center justify-end gap-1.5 text-[0.6875rem] leading-none tabular-nums"
                          :class="
                            entry.item.is_own && entry.item.kind !== 'redacted'
                              ? 'text-bubble-out-meta'
                              : 'text-muted-foreground'
                          "
                        >
                          <span v-if="entry.item.edited">edited</span>
                          <span v-if="entry.item.send_state === 'sending'">sending...</span>
                          <span
                            v-else-if="entry.item.send_state === 'failed'"
                            class="rounded px-1.5 py-0.5 text-[0.6875rem] font-semibold bg-destructive-subtle text-destructive"
                          >
                            Failed
                          </span>
                          <time :datetime="toIsoString(entry.item.ts)">
                            {{ formatTime(entry.item.ts) }}
                          </time>
                        </div>
                      </div>

                      <time
                        v-if="!entry.item.is_own && !showInlineMeta(entry)"
                        :datetime="toIsoString(entry.item.ts)"
                        class="hidden md:inline-block opacity-0 group-hover/msg:opacity-100 transition-opacity duration-150 text-[0.6875rem] text-muted-foreground tabular-nums px-2 pb-1.5 select-none shrink-0"
                      >
                        {{ formatTime(entry.item.ts) }}
                      </time>
                    </div>
                  </div>
                </template>
              </div>
            </div>
          </template>
        </div>

        <button
          v-if="showJumpButton"
          type="button"
          aria-label="Scroll to latest messages"
          class="absolute bottom-3 right-3 md:right-6 z-10 inline-flex h-11 w-11 md:h-9 md:w-9 items-center justify-center rounded-full surface-glass border border-border text-foreground shadow-float hover:bg-row-hover transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          @click="scrollToBottom(true)"
        >
          <HugeiconsIcon
            :icon="ArrowDown01Icon"
            :size="18"
            :stroke-width="1.75"
            aria-hidden="true"
          />
        </button>
      </div>

      <form
        class="shrink-0 border-t border-border bg-background pt-2.5 pb-[calc(0.625rem+env(safe-area-inset-bottom))] pl-[calc(0.75rem+env(safe-area-inset-left))] pr-[calc(0.75rem+env(safe-area-inset-right))] md:px-6 md:py-3"
        @submit.prevent="handleSend"
      >
        <div class="mx-auto w-full max-w-[820px]">
          <label for="chat-composer" class="sr-only">
            Message {{ roomTitle }}
          </label>
          <div
            class="flex items-end gap-2 rounded-[22px] border border-input bg-background pl-4 pr-1.5 py-1.5 transition-colors duration-150 has-[textarea:focus-visible]:border-ring has-[textarea:focus-visible]:outline-2 has-[textarea:focus-visible]:outline-offset-2 has-[textarea:focus-visible]:outline-ring"
          >
            <textarea
              id="chat-composer"
              ref="textareaRef"
              v-model="draft"
              rows="1"
              placeholder="Message"
              :disabled="sending"
              class="flex-1 min-w-0 min-h-[36px] md:min-h-[32px] max-h-[120px] resize-none bg-transparent py-[7px] md:py-[6px] text-[0.9375rem] md:text-[0.875rem] leading-[22px] md:leading-[20px] text-foreground placeholder:text-muted-foreground overflow-y-auto focus-visible:outline-none"
              @input="resizeComposer"
              @keydown="handleKeydown"
            ></textarea>
            <button
              type="submit"
              aria-label="Send message"
              :disabled="!canSend"
              class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full transition-colors duration-150 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              :class="
                canSend
                  ? 'bg-primary text-primary-foreground hover:brightness-95 active:brightness-90'
                  : 'bg-muted text-muted-foreground'
              "
            >
              <HugeiconsIcon
                :icon="ArrowUp02Icon"
                :size="18"
                :stroke-width="2"
                aria-hidden="true"
              />
            </button>
          </div>
        </div>
      </form>
    </template>
  </section>
</template>
