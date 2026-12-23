<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted, ref, watch, type ComponentPublicInstance } from "vue";
import { useVirtualizer } from "@tanstack/vue-virtual";
import appIcon from "../../src-tauri/icons/icon.svg";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import ArrowDown01Icon from "@hugeicons/core-free-icons/ArrowDown01Icon";
import Attachment01Icon from "@hugeicons/core-free-icons/Attachment01Icon";
import type {
  Folder,
  MentionRange,
  RoomSummary,
  SyncStateEvent,
  TimelineItem,
  TypingUser,
} from "@/lib/ipc";
import {
  dateKey,
  formatDateDivider,
  isRemoteTimelineItem,
  networkLabel,
  toEpochMs,
} from "@/lib/format";
import { stripReplyFallback } from "@/lib/richtext";
const MediaLightbox = defineAsyncComponent(() => import("./MediaLightbox.vue"));
const ChatInfoDrawer = defineAsyncComponent(() => import("./chat/ChatInfoDrawer.vue"));
const ForwardModal = defineAsyncComponent(() => import("./chat/ForwardModal.vue"));
import { Button } from "./ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "./ui/dialog";
import ChatHeader from "./chat/ChatHeader.vue";
import InChatSearchBar from "./chat/InChatSearchBar.vue";
import MessageComposer from "./chat/MessageComposer.vue";
import MessageRow, { type GroupedTimelineEntry } from "./chat/MessageRow.vue";

interface ScrollAnchor {
  scrollHeight: number;
  scrollTop: number;
  firstEventId: string | null;
}

const CLUSTER_WINDOW_MS = 3 * 60 * 1000;

const props = defineProps<{
  room: RoomSummary | null;
  rooms: RoomSummary[];
  items: TimelineItem[];
  highlightEventId?: string | null;
  typingUsers: TypingUser[];
  syncState: SyncStateEvent;
  folders: Folder[];
  loading: boolean;
  paginating: boolean;
  reachedStart: boolean;
  sending: boolean;
  error?: string | null;
  searchActive?: boolean;
  showAccountBadge?: boolean;
  inChatSearchOpen?: boolean;
  inChatSearchFocusTick?: number;
}>();

const emit = defineEmits<{
  (e: "back"): void;
  (e: "send", body: string, replyTo?: string, mentions?: MentionRange[]): void;
  (e: "send-media", file: File, caption?: string, replyTo?: string): void;
  (e: "send-voice", filePath: string, durationMs: number, replyTo?: string): void;
  (e: "react", eventId: string, key: string): void;
  (e: "edit", eventId: string, body: string): void;
  (e: "delete", eventId: string): void;
  (e: "clear-highlight"): void;
  (e: "retry-send", localEchoId: string): void;
  (e: "cancel-send", localEchoId: string): void;
  (e: "typing", roomId: string, typing: boolean): void;
  (e: "mark-read", roomId: string): void;
  (e: "load-older"): void;
  (e: "jump-to-latest"): void;
  (e: "jump-to-event", eventId: string): void;
  (e: "toggle-pin", roomId: string): void;
  (e: "toggle-mute", roomId: string): void;
  (e: "toggle-archive", roomId: string): void;
  (e: "toggle-folder", folderId: string, roomId: string): void;
  (e: "open-categories"): void;
  (e: "open-accounts"): void;
  (e: "open-search"): void;
  (e: "update:inChatSearchOpen", open: boolean): void;
}>();

const scroller = ref<HTMLElement | null>(null);
const composerRef = ref<InstanceType<typeof MessageComposer> | null>(null);
const showJumpButton = ref(false);
const unseenWhileScrolled = ref(0);
const unreadDividerEventId = ref<string | null>(null);
const freshMessageIds = ref<Set<string>>(new Set());
const swipeOffsetX = ref(0);
const deleteTarget = ref<TimelineItem | null>(null);
const forwardTarget = ref<TimelineItem | null>(null);
const lightboxItem = ref<TimelineItem | null>(null);
const infoOpen = ref(false);
const activeVideoControls = ref<Record<string, boolean>>({});
const dragActive = ref(false);
const flashedEventId = ref<string | null>(null);
const reactionMotion = ref(new Map<string, "pop" | "bump">());
const searchHighlightQuery = ref("");

let lastMarkedEventId: string | null = null;
let pinnedToBottom = true;
let pendingAnchor: ScrollAnchor | null = null;
let flashTimer: number | null = null;
let reactionSnapshot = new Map<string, number>();
let reactionSnapshotEvents = new Set<string>();
let reactionSnapshotRoomId: string | null = null;
let reactionMotionTimer: number | null = null;
let dragDepth = 0;
let autoPaginateBlockedUntil = 0;
let swipeStartX = 0;
let swipeStartY = 0;
let swipeTracking = false;
let swipeAxis: "none" | "x" | "y" = "none";
let swipeStartedAt = 0;
let prevTailEventId: string | null = null;
let prevObservedRoomId: string | null = null;
let initialUnreadSnapshot = 0;

const roomTitle = computed(() =>
  props.room ? props.room.name || props.room.room_id : "",
);

function formatUserLabel(userId: string, displayName?: string): string {
  const trimmed = displayName?.trim();
  if (trimmed) {
    return trimmed;
  }
  const stripped = userId.startsWith("@") ? userId.slice(1) : userId;
  const colon = stripped.indexOf(":");
  return colon > 0 ? stripped.slice(0, colon) : stripped || "Someone";
}

const typingSubtitle = computed(() => {
  const list = props.typingUsers;
  if (!list || list.length === 0) {
    return "";
  }
  if (props.room?.is_dm && list.length === 1) {
    return "typing…";
  }
  const names = list.map((u) => formatUserLabel(u.user_id, u.display_name));
  if (names.length === 1) {
    return `${names[0]} is typing…`;
  }
  if (names.length === 2) {
    return `${names[0]} and ${names[1]} are typing…`;
  }
  return `${names.length} people are typing…`;
});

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

const readStatusMap = computed(() => {
  const readEventIds = new Set<string>();
  let latestReadOwnId: string | null = null;
  const latestReaders: string[] = [];
  const seenReaderIds = new Set<string>();

  for (let i = props.items.length - 1; i >= 0; i -= 1) {
    const item = props.items[i];
    if (!item) continue;
    for (const receipt of item.read_by ?? []) {
      if (!seenReaderIds.has(receipt.user_id)) {
        seenReaderIds.add(receipt.user_id);
        latestReaders.push(formatUserLabel(receipt.user_id, receipt.display_name));
      }
    }
    if (
      seenReaderIds.size > 0 &&
      item.is_own &&
      item.kind !== "redacted" &&
      isRemoteTimelineItem(item)
    ) {
      readEventIds.add(item.event_id);
      if (latestReadOwnId === null) {
        latestReadOwnId = item.event_id;
      }
    }
  }

  return { readEventIds, latestReadOwnId, latestReaders };
});

function canCluster(a: TimelineItem, b: TimelineItem): boolean {
  if (
    a.kind === "notice" ||
    b.kind === "notice" ||
    a.kind === "sticker" ||
    b.kind === "sticker"
  ) {
    return false;
  }
  if (a.reactions.length > 0) {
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
    if (!item) {
      continue;
    }
    const key = dateKey(item.ts);
    const showDate = key !== prevKey;
    prevKey = key;

    const prev = i > 0 ? (list[i - 1] ?? null) : null;
    const next = i < list.length - 1 ? (list[i + 1] ?? null) : null;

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

function estimateEntryHeight(entry?: GroupedTimelineEntry): number {
  if (!entry) {
    return 64;
  }
  const { item, showDate } = entry;
  let base = 54;
  if (item.kind === "image" || item.kind === "video") {
    base = 248;
  } else if (item.kind === "sticker") {
    base = 176;
  } else if (item.kind === "audio" || item.kind === "file") {
    base = 92;
  } else if (item.kind === "notice") {
    base = 56;
  } else if (item.body && item.body.length > 140) {
    base = 96;
  }
  if (item.reply_to) {
    base += 48;
  }
  if (item.reactions.length > 0) {
    base += 30;
  }
  if (showDate) {
    base += 42;
  }
  return base;
}

const virtualizerOptions = computed(() => ({
  count: groupedItems.value.length,
  getScrollElement: () => scroller.value,
  estimateSize: (index: number) => estimateEntryHeight(groupedItems.value[index]),
  getItemKey: (index: number) =>
    groupedItems.value[index]?.item.event_id ?? index,
  overscan: 10,
}));

const rowVirtualizer = useVirtualizer(virtualizerOptions);
const virtualRows = computed(() => rowVirtualizer.value.getVirtualItems());
const totalVirtualHeight = computed(() => rowVirtualizer.value.getTotalSize());

function measureVirtualRow(el: Element | ComponentPublicInstance | null): void {
  if (el instanceof Element) {
    rowVirtualizer.value.measureElement(el);
  }
}

const lightboxGallery = computed(() =>
  props.items.filter((it) => it.kind === "image" && Boolean(it.media?.source)),
);

function setVideoControls(eventId: string, active: boolean): void {
  if (active) {
    activeVideoControls.value = {
      ...activeVideoControls.value,
      [eventId]: true,
    };
    return;
  }
  if (!activeVideoControls.value[eventId]) {
    return;
  }
  const next = { ...activeVideoControls.value };
  delete next[eventId];
  activeVideoControls.value = next;
}

function previewForDelete(item: TimelineItem): string {
  if (item.kind === "redacted") {
    return "Message deleted";
  }
  if (item.kind === "sticker") {
    return "Sticker";
  }
  if (item.kind === "text" || item.kind === "notice") {
    const raw = item.body ?? "";
    return item.reply_to ? stripReplyFallback(raw) : raw;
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
            ? "File"
            : "Unsupported message";
  const caption = item.body?.trim();
  if (caption) {
    return `${label}: ${caption}`;
  }
  if (item.kind === "file" && item.media?.filename?.trim()) {
    return item.media.filename.trim();
  }
  return label;
}

function prefersReducedMotion(): boolean {
  return (
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  );
}

function scrollToBottom(smooth = false): void {
  const el = scroller.value;
  if (!el) {
    return;
  }
  const count = groupedItems.value.length;
  if (count > 0) {
    rowVirtualizer.value.scrollToIndex(count - 1, {
      align: "end",
      behavior: smooth && !prefersReducedMotion() ? "smooth" : "auto",
    });
  }
  if (smooth && !prefersReducedMotion()) {
    el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
  } else {
    el.scrollTop = el.scrollHeight;
  }
  pinnedToBottom = true;
  showJumpButton.value = false;
  unseenWhileScrolled.value = 0;
}

function onScrolledSend(): void {
  pinnedToBottom = true;
  showJumpButton.value = false;
  void nextTick(() => scrollToBottom(false));
}

function jumpToEvent(eventId: string): void {
  if (!eventId) {
    return;
  }
  const idx = groupedItems.value.findIndex(
    (entry) => entry.item.event_id === eventId,
  );
  if (idx < 0) {
    emit("jump-to-event", eventId);
    return;
  }
  rowVirtualizer.value.scrollToIndex(idx, {
    align: "center",
    behavior: prefersReducedMotion() ? "auto" : "smooth",
  });
  flashedEventId.value = eventId;
  if (flashTimer !== null) {
    window.clearTimeout(flashTimer);
  }
  flashTimer = window.setTimeout(() => {
    flashedEventId.value = null;
    flashTimer = null;
  }, 1500);
}

function scrollToUnreadDivider(eventId: string): void {
  const idx = groupedItems.value.findIndex(
    (entry) => entry.item.event_id === eventId,
  );
  if (idx < 0) {
    scrollToBottom(false);
    return;
  }
  const align = () =>
    rowVirtualizer.value.scrollToIndex(idx, { align: "start", behavior: "auto" });
  pinnedToBottom = false;
  autoPaginateBlockedUntil = Date.now() + 600;
  align();
  window.requestAnimationFrame(() => {
    align();
    onScroll();
  });
}

function settleBottomScroll(): void {
  void nextTick(() => {
    scrollToBottom(false);
    window.requestAnimationFrame(() => {
      if (pinnedToBottom) {
        scrollToBottom(false);
      }
    });
  });
}

function onScroll(): void {
  const el = scroller.value;
  if (!el) {
    return;
  }
  const distanceFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
  pinnedToBottom = distanceFromBottom < 80;
  showJumpButton.value = distanceFromBottom > 240;
  if (pinnedToBottom) {
    unseenWhileScrolled.value = 0;
  }

  if (
    el.scrollTop < 140 &&
    distanceFromBottom > 120 &&
    !props.loading &&
    !props.paginating &&
    !props.reachedStart &&
    !props.searchActive &&
    props.items.length > 0 &&
    Date.now() > autoPaginateBlockedUntil
  ) {
    autoPaginateBlockedUntil = Date.now() + 450;
    requestLoadOlder();
  }
}

function requestLoadOlder(): void {
  if (props.paginating || props.reachedStart || props.searchActive) {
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

function onTouchStartPane(event: TouchEvent): void {
  if (!props.room || event.touches.length !== 1) {
    return;
  }
  const touch = event.touches[0];
  if (!touch || touch.clientX > 26 || window.innerWidth >= 768) {
    return;
  }
  swipeTracking = true;
  swipeAxis = "none";
  swipeStartX = touch.clientX;
  swipeStartY = touch.clientY;
  swipeStartedAt = Date.now();
  swipeOffsetX.value = 0;
}

function onTouchMovePane(event: TouchEvent): void {
  if (!swipeTracking || event.touches.length !== 1) {
    return;
  }
  const touch = event.touches[0];
  if (!touch) {
    return;
  }
  const dx = touch.clientX - swipeStartX;
  const dy = touch.clientY - swipeStartY;
  if (swipeAxis === "none") {
    if (Math.abs(dx) < 8 && Math.abs(dy) < 8) {
      return;
    }
    swipeAxis = Math.abs(dx) > Math.abs(dy) && dx > 0 ? "x" : "y";
  }
  if (swipeAxis === "x") {
    swipeOffsetX.value = Math.max(0, Math.min(dx, window.innerWidth));
  }
}

function onTouchEndPane(): void {
  if (!swipeTracking) {
    return;
  }
  const dx = swipeOffsetX.value;
  const dt = Math.max(1, Date.now() - swipeStartedAt);
  const velocity = dx / dt;
  swipeTracking = false;
  swipeAxis = "none";
  swipeOffsetX.value = 0;
  if (dx > 84 || (dx > 40 && velocity > 0.45)) {
    emit("back");
  }
}

function onDragEnter(event: DragEvent): void {
  if (!props.room || !event.dataTransfer?.types.includes("Files")) {
    return;
  }
  event.preventDefault();
  dragDepth += 1;
  dragActive.value = true;
}

function onDragOver(event: DragEvent): void {
  if (!props.room || !event.dataTransfer?.types.includes("Files")) {
    return;
  }
  event.preventDefault();
}

function onDragLeave(event: DragEvent): void {
  if (!dragActive.value) {
    return;
  }
  event.preventDefault();
  dragDepth = Math.max(0, dragDepth - 1);
  if (dragDepth === 0) {
    dragActive.value = false;
  }
}

function onDrop(event: DragEvent): void {
  dragDepth = 0;
  dragActive.value = false;
  if (!props.room || props.sending) {
    return;
  }
  const files = event.dataTransfer?.files
    ? Array.from(event.dataTransfer.files)
    : [];
  if (files.length > 0) {
    event.preventDefault();
    for (const file of files) {
      composerRef.value?.stageFile(file);
    }
  }
}

function confirmDelete(): void {
  const target = deleteTarget.value;
  if (!target) {
    return;
  }
  deleteTarget.value = null;
  composerRef.value?.clearIfTargetDeleted(target.event_id);
  emit("delete", target.event_id);
}

watch(
  () => {
    const last = props.items[props.items.length - 1];
    return [
      props.room?.room_id ?? null,
      last?.event_id ?? null,
      last?.is_own ?? true,
      last ? isRemoteTimelineItem(last) : false,
    ] as const;
  },
  ([roomId, eventId, isOwn, isRemote]) => {
    if (
      !roomId ||
      !eventId ||
      isOwn ||
      !isRemote ||
      !pinnedToBottom ||
      eventId === lastMarkedEventId
    ) {
      return;
    }
    if (typeof document !== "undefined" && document.hidden) {
      return;
    }
    lastMarkedEventId = eventId;
    emit("mark-read", roomId);
  },
);

watch(
  () => props.room?.room_id,
  () => {
    pendingAnchor = null;
    showJumpButton.value = false;
    unseenWhileScrolled.value = 0;
    unreadDividerEventId.value = null;
    initialUnreadSnapshot = props.room?.unread_count ?? 0;
    freshMessageIds.value = new Set();
    swipeOffsetX.value = 0;
    swipeTracking = false;
    prevObservedRoomId = props.room?.room_id ?? null;
    prevTailEventId = props.items[props.items.length - 1]?.event_id ?? null;
    pinnedToBottom = true;
    lastMarkedEventId = null;
    lightboxItem.value = null;
    activeVideoControls.value = {};
    dragDepth = 0;
    dragActive.value = false;
    deleteTarget.value = null;
    forwardTarget.value = null;
    infoOpen.value = false;
    flashedEventId.value = null;
    searchHighlightQuery.value = "";
    autoPaginateBlockedUntil = Date.now() + 600;
    settleBottomScroll();
  },
);

watch(
  () => props.items,
  (items) => {
    const counts = new Map<string, number>();
    const events = new Set<string>();
    for (const item of items) {
      if (!item.event_id) continue;
      events.add(item.event_id);
      for (const reaction of item.reactions) {
        counts.set(`${item.event_id}|${reaction.key}`, reaction.count);
      }
    }
    const roomId = props.room?.room_id ?? null;
    if (roomId === reactionSnapshotRoomId) {
      const motion = new Map<string, "pop" | "bump">();
      for (const [key, count] of counts) {
        const prev = reactionSnapshot.get(key);
        if (prev === undefined) {
          if (reactionSnapshotEvents.has(key.slice(0, key.indexOf("|")))) {
            motion.set(key, "pop");
          }
        } else if (prev !== count) {
          motion.set(key, "bump");
        }
      }
      if (motion.size > 0) {
        reactionMotion.value = motion;
        if (reactionMotionTimer !== null) {
          window.clearTimeout(reactionMotionTimer);
        }
        reactionMotionTimer = window.setTimeout(() => {
          reactionMotion.value = new Map();
          reactionMotionTimer = null;
        }, 400);
      }
    }
    reactionSnapshot = counts;
    reactionSnapshotEvents = events;
    reactionSnapshotRoomId = roomId;
  },
  { immediate: true },
);

watch(
  () => props.highlightEventId,
  (targetId) => {
    if (!targetId) {
      return;
    }
    void nextTick(() => {
      jumpToEvent(targetId);
      emit("clear-highlight");
    });
  },
  { immediate: true },
);

watch(
  () => [
    props.items.length,
    props.items[0]?.event_id ?? null,
    props.items[props.items.length - 1]?.event_id ?? null,
  ] as const,
  ([nextLen, nextFirstId, nextTailId], [prevLen]) => {
    const anchor = pendingAnchor;
    if (anchor && nextFirstId !== anchor.firstEventId) {
      pendingAnchor = null;
      const anchorIndex = anchor.firstEventId
        ? groupedItems.value.findIndex(
            (entry) => entry.item.event_id === anchor.firstEventId,
          )
        : -1;
      void nextTick(() => {
        if (anchorIndex >= 0) {
          rowVirtualizer.value.scrollToIndex(anchorIndex, {
            align: "start",
            behavior: "auto",
          });
        } else {
          const el = scroller.value;
          if (el) {
            el.scrollTop =
              anchor.scrollTop + (el.scrollHeight - anchor.scrollHeight);
          }
        }
        onScroll();
      });
      return;
    }

    const sameRoom = prevObservedRoomId === (props.room?.room_id ?? null);
    const tailAppended =
      sameRoom &&
      prevLen > 0 &&
      nextLen > prevLen &&
      nextTailId !== null &&
      nextTailId !== prevTailEventId;

    if (tailAppended) {
      const added = Math.min(nextLen - prevLen, 5);
      const nextFresh = new Set(freshMessageIds.value);
      let incomingCount = 0;
      for (let i = nextLen - added; i < nextLen; i += 1) {
        const it = props.items[i];
        if (!it) continue;
        nextFresh.add(it.event_id);
        if (!it.is_own) {
          incomingCount += 1;
        }
        const idToClear = it.event_id;
        window.setTimeout(() => {
          if (freshMessageIds.value.has(idToClear)) {
            const copy = new Set(freshMessageIds.value);
            copy.delete(idToClear);
            freshMessageIds.value = copy;
          }
        }, 260);
      }
      freshMessageIds.value = nextFresh;
      if (!pinnedToBottom && incomingCount > 0) {
        unseenWhileScrolled.value += incomingCount;
      }
    }

    prevObservedRoomId = props.room?.room_id ?? null;
    prevTailEventId = nextTailId;
    let jumpToDividerId: string | null = null;

    if (
      initialUnreadSnapshot > 0 &&
      unreadDividerEventId.value === null &&
      nextLen > 0
    ) {
      let remaining = initialUnreadSnapshot;
      let boundary: string | null = null;
      for (let i = props.items.length - 1; i >= 0; i -= 1) {
        const it = props.items[i];
        if (!it || it.is_own) continue;
        boundary = it.event_id;
        remaining -= 1;
        if (remaining <= 0) break;
      }
      if (boundary && boundary !== props.items[0]?.event_id) {
        unreadDividerEventId.value = boundary;
        jumpToDividerId = boundary;
      }
      initialUnreadSnapshot = 0;
    }

    if (jumpToDividerId) {
      const target = jumpToDividerId;
      void nextTick(() => scrollToUnreadDivider(target));
      return;
    }

    if (nextLen > prevLen && pinnedToBottom) {
      settleBottomScroll();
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

onMounted(() => {
  if (props.room && props.items.length > 0) {
    void nextTick(() => scrollToBottom(false));
  }
});

onUnmounted(() => {
  if (flashTimer !== null) {
    window.clearTimeout(flashTimer);
    flashTimer = null;
  }
  if (reactionMotionTimer !== null) {
    window.clearTimeout(reactionMotionTimer);
    reactionMotionTimer = null;
  }
});
</script>

<template>
  <section
    class="relative flex-1 min-w-0 min-h-0 flex flex-col bg-background overflow-hidden"
    :style="
      swipeOffsetX > 0
        ? { transform: `translate3d(${swipeOffsetX}px, 0, 0)` }
        : undefined
    "
    :aria-label="room ? roomTitle : 'Conversation'"
    @touchstart.passive="onTouchStartPane"
    @touchmove.passive="onTouchMovePane"
    @touchend="onTouchEndPane"
    @touchcancel="onTouchEndPane"
    @dragenter="onDragEnter"
    @dragover="onDragOver"
    @dragleave="onDragLeave"
    @drop="onDrop"
  >
    <div
      v-if="dragActive && room"
      class="pointer-events-none absolute inset-3 z-30 flex flex-col items-center justify-center gap-2 rounded-[14px] border-2 border-dashed border-primary bg-background/95 text-center"
    >
      <HugeiconsIcon
        :icon="Attachment01Icon"
        :size="24"
        :stroke-width="1.75"
        class="text-accent-text"
        aria-hidden="true"
      />
      <p class="text-[0.9375rem] font-semibold text-foreground">
        Drop photo, video, or file to attach
      </p>
      <p class="text-[0.75rem] text-muted-foreground">
        Up to 64 MB
      </p>
    </div>

    <div
      v-if="!room"
      class="flex-1 flex flex-col items-center justify-center gap-3 p-8 text-center bg-background"
    >
      <img
        :src="appIcon"
        alt=""
        class="h-12 w-12"
        aria-hidden="true"
      />
      <div class="flex flex-col items-center gap-1">
        <p class="text-[0.9375rem] font-semibold tracking-[-0.015em] text-foreground">
          No conversation selected
        </p>
        <p class="text-[0.8125rem] text-muted-foreground max-w-[280px] leading-[1.45]">
          Choose a chat from the sidebar to read and reply, or link another number.
        </p>
      </div>
      <div class="mt-1 flex flex-wrap items-center justify-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          @click="emit('open-accounts')"
        >
          Manage accounts
        </Button>
      </div>
      <div class="mt-2 hidden md:flex items-center gap-3 text-[0.75rem] text-muted-foreground">
        <button
          type="button"
          class="inline-flex items-center gap-1.5 rounded-[7px] px-1.5 py-1 hover:bg-row-hover hover:text-foreground transition-colors"
          @click="emit('open-search')"
        >
          <kbd class="rounded-[5px] border border-border bg-sidebar px-1.5 py-0.5 font-sans text-[0.6875rem] font-medium text-foreground">⌘K</kbd>
          <span>Quick switcher</span>
        </button>
        <span class="inline-flex items-center gap-1.5">
          <kbd class="rounded-[5px] border border-border bg-sidebar px-1.5 py-0.5 font-sans text-[0.6875rem] font-medium text-foreground">⌘⇧U</kbd>
          <span>Next unread</span>
        </span>
      </div>
    </div>

    <template v-else>
      <div class="relative flex-1 min-w-0 min-h-0 flex flex-row overflow-hidden">
        <div class="relative flex-1 min-w-0 min-h-0 flex flex-col">
      <div class="relative flex-1 min-h-0 flex flex-col">
        <div class="pointer-events-none absolute inset-x-0 top-0 z-10 flex flex-col">
          <ChatHeader
            :room="room"
            :typing-subtitle="typingSubtitle"
            :room-subtitle="roomSubtitle"
            :folders="folders"
            :search-open="Boolean(inChatSearchOpen)"
            :info-open="infoOpen"
            @back="emit('back')"
            @toggle-search="emit('update:inChatSearchOpen', !inChatSearchOpen)"
            @toggle-info="infoOpen = !infoOpen"
            @toggle-pin="emit('toggle-pin', room.room_id)"
            @toggle-mute="emit('toggle-mute', room.room_id)"
            @toggle-archive="emit('toggle-archive', room.room_id)"
            @toggle-folder="(folderId) => emit('toggle-folder', folderId, room!.room_id)"
            @open-categories="emit('open-categories')"
          />

          <InChatSearchBar
            :open="Boolean(inChatSearchOpen)"
            :room-id="room.room_id"
            :focus-tick="inChatSearchFocusTick ?? 0"
            @update:query="searchHighlightQuery = $event"
            @jump="jumpToEvent"
            @close="emit('update:inChatSearchOpen', false)"
          />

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
          class="flex-1 overflow-y-auto overflow-x-hidden overscroll-y-contain pb-4 px-3 md:px-6 flex flex-col"
          :class="
            inChatSearchOpen
              ? 'pt-[calc(56px+env(safe-area-inset-top)+60px)] scroll-pt-[calc(56px+env(safe-area-inset-top)+60px)] md:pt-[122px] md:scroll-pt-[122px]'
              : 'pt-[calc(56px+env(safe-area-inset-top)+16px)] scroll-pt-[calc(56px+env(safe-area-inset-top)+16px)] md:pt-[72px] md:scroll-pt-[72px]'
          "
          @scroll="onScroll"
        >
          <div
            v-if="loading && items.length === 0"
            role="status"
            aria-label="Loading messages"
            class="mx-auto mt-auto flex w-full max-w-[820px] flex-col gap-3 py-4"
          >
            <div class="h-10 w-[56%] max-w-[280px] rounded-[18px] bg-bubble-in/70" />
            <div class="h-14 w-[64%] max-w-[340px] self-end rounded-[18px] bg-primary/18" />
            <div class="h-9 w-[42%] max-w-[220px] rounded-[18px] bg-bubble-in/70" />
            <div class="h-12 w-[50%] max-w-[260px] self-end rounded-[18px] bg-primary/18" />
            <span class="sr-only">Loading messages…</span>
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
                v-if="searchActive && !inChatSearchOpen"
                role="status"
                class="mb-3 flex shrink-0 items-center justify-between gap-3 rounded-[10px] border border-border bg-sidebar px-3 py-2 text-[0.75rem]"
              >
                <span class="text-muted-foreground">Showing a search result</span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  @click="emit('jump-to-latest')"
                >
                  Jump to latest
                </Button>
              </div>

              <div
                v-if="!reachedStart && !searchActive"
                class="flex justify-center pb-4 shrink-0"
              >
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  :disabled="paginating"
                  @click="requestLoadOlder"
                >
                  {{ paginating ? "Loading older messages…" : "Load older messages" }}
                </Button>
              </div>

              <div
                class="relative mt-auto w-full"
                :style="{ height: `${totalVirtualHeight}px` }"
              >
                <template v-for="vRow in virtualRows" :key="String(vRow.key)">
                  <div
                    v-for="entry in groupedItems[vRow.index] ? [groupedItems[vRow.index]!] : []"
                    :key="entry.item.event_id"
                    :ref="measureVirtualRow"
                    :data-index="vRow.index"
                    class="absolute left-0 top-0 w-full flow-root"
                    :style="{ transform: `translateY(${vRow.start}px)` }"
                  >
                    <MessageRow
                      :entry="entry"
                      :is-dm="room.is_dm"
                      :unread-divider="unreadDividerEventId === entry.item.event_id"
                      :flashed="flashedEventId === entry.item.event_id"
                      :fresh="freshMessageIds.has(entry.item.event_id)"
                      :search-query="searchHighlightQuery"
                      :active-video-controls="Boolean(activeVideoControls[entry.item.event_id])"
                      :read-event-ids="readStatusMap.readEventIds"
                      :latest-read-own-id="readStatusMap.latestReadOwnId"
                      :latest-readers="readStatusMap.latestReaders"
                      :reaction-motion="reactionMotion"
                      @react="(eventId, key) => emit('react', eventId, key)"
                      @reply="(item) => composerRef?.startReply(item)"
                      @forward="(item) => { forwardTarget = item; }"
                      @edit="(item) => composerRef?.startEdit(item)"
                      @delete="(item) => { deleteTarget = item; }"
                      @retry-send="(id) => emit('retry-send', id)"
                      @cancel-send="(id) => emit('cancel-send', id)"
                      @jump-to-event="jumpToEvent"
                      @open-lightbox="(item) => { lightboxItem = item; }"
                      @video-controls="setVideoControls"
                    />
                  </div>
                </template>
              </div>
            </div>
          </template>
        </div>

        <Transition name="meld-pop">
          <button
            v-if="showJumpButton || searchActive"
            type="button"
            :aria-label="searchActive ? 'Jump to latest messages' : 'Scroll to latest messages'"
            class="absolute bottom-3 right-3 md:right-6 z-10 inline-flex h-11 min-w-11 md:h-9 md:min-w-9 items-center justify-center gap-1.5 rounded-full surface-glass border border-border text-foreground shadow-float hover:bg-row-hover transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            :class="searchActive || unseenWhileScrolled > 0 ? 'px-3' : 'w-11 md:w-9'"
            @click="searchActive ? emit('jump-to-latest') : scrollToBottom(true)"
          >
            <span
              v-if="searchActive"
              class="text-[0.75rem] font-medium leading-none"
            >
              Latest
            </span>
            <span
              v-else-if="unseenWhileScrolled > 0"
              class="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-primary px-1.5 text-[0.6875rem] font-semibold leading-none text-primary-foreground tabular-nums"
            >
              {{ unseenWhileScrolled }}
            </span>
            <HugeiconsIcon
              :icon="ArrowDown01Icon"
              :size="18"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </button>
        </Transition>
      </div>

      <MessageComposer
        ref="composerRef"
        :room="room"
        :items="items"
        :sync-state="syncState"
        :sending="sending"
        :show-account-badge="showAccountBadge"
        @send="(body, replyTo, mentions) => emit('send', body, replyTo, mentions)"
        @send-media="(file, caption, replyTo) => emit('send-media', file, caption, replyTo)"
        @send-voice="(filePath, durationMs, replyTo) => emit('send-voice', filePath, durationMs, replyTo)"
        @edit="(eventId, body) => emit('edit', eventId, body)"
        @typing="(roomId, typing) => emit('typing', roomId, typing)"
        @scrolled-send="onScrolledSend"
      />
        </div>

        <ChatInfoDrawer
          :open="infoOpen"
          :room="room"
          :show-account-badge="showAccountBadge"
          @close="infoOpen = false"
          @toggle-pin="emit('toggle-pin', room.room_id)"
          @toggle-mute="emit('toggle-mute', room.room_id)"
          @toggle-archive="emit('toggle-archive', room.room_id)"
          @open-search="infoOpen = false; emit('update:inChatSearchOpen', true)"
          @open-lightbox="(item) => { lightboxItem = item; }"
          @jump-to-event="jumpToEvent"
        />
      </div>
    </template>

    <MediaLightbox
      :item="lightboxItem"
      :gallery="lightboxGallery"
      @select="lightboxItem = $event"
      @close="lightboxItem = null"
    />

    <ForwardModal
      :item="forwardTarget"
      :source-room-id="room?.room_id ?? null"
      :rooms="rooms"
      :show-account-badge="showAccountBadge"
      @close="forwardTarget = null"
    />

    <Dialog
      :open="Boolean(deleteTarget)"
      @update:open="(open) => { if (!open) deleteTarget = null; }"
    >
      <DialogContent class="max-w-[400px] gap-4 p-5 sm:p-6">
        <DialogHeader class="pr-8">
          <DialogTitle class="text-[1.0625rem] font-semibold tracking-[-0.02em]">
            Delete message?
          </DialogTitle>
          <DialogDescription class="text-[0.8125rem] leading-[1.45] text-muted-foreground">
            This removes the message from this chat on this device and the network where supported.
          </DialogDescription>
        </DialogHeader>

        <p
          v-if="deleteTarget"
          class="rounded-[10px] border border-border bg-sidebar px-3 py-2 text-[0.8125rem] leading-[1.4] text-muted-foreground line-clamp-3 [overflow-wrap:anywhere]"
        >
          {{ previewForDelete(deleteTarget) }}
        </p>

        <DialogFooter class="flex justify-end gap-2 pt-1">
          <Button
            type="button"
            variant="secondary"
            class="h-11 md:h-9 px-4"
            @click="deleteTarget = null"
          >
            Cancel
          </Button>
          <Button
            type="button"
            variant="destructive"
            class="h-11 md:h-9 px-4 bg-destructive-subtle text-destructive hover:brightness-95"
            @click="confirmDelete"
          >
            Delete
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </section>
</template>
