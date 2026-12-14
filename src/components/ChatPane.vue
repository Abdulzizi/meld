<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch, type ComponentPublicInstance } from "vue";
import { useVirtualizer } from "@tanstack/vue-virtual";
import appIcon from "../../src-tauri/icons/icon.svg";
import { HugeiconsIcon, type IconSvgObject } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Archive01Icon from "@hugeicons/core-free-icons/Archive01Icon";
import ArrowDown01Icon from "@hugeicons/core-free-icons/ArrowDown01Icon";
import ArrowLeft01Icon from "@hugeicons/core-free-icons/ArrowLeft01Icon";
import ArrowTurnBackwardIcon from "@hugeicons/core-free-icons/ArrowTurnBackwardIcon";
import ArrowUp02Icon from "@hugeicons/core-free-icons/ArrowUp02Icon";
import Attachment01Icon from "@hugeicons/core-free-icons/Attachment01Icon";
import BubbleChatIcon from "@hugeicons/core-free-icons/BubbleChatIcon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import Clock01Icon from "@hugeicons/core-free-icons/Clock01Icon";
import CloudOffIcon from "@hugeicons/core-free-icons/CloudOffIcon";
import Copy01Icon from "@hugeicons/core-free-icons/Copy01Icon";
import Delete02Icon from "@hugeicons/core-free-icons/Delete02Icon";
import File01Icon from "@hugeicons/core-free-icons/File01Icon";
import Folder01Icon from "@hugeicons/core-free-icons/Folder01Icon";
import FolderAddIcon from "@hugeicons/core-free-icons/FolderAddIcon";
import Image01Icon from "@hugeicons/core-free-icons/Image01Icon";
import Mic01Icon from "@hugeicons/core-free-icons/Mic01Icon";
import MicOff01Icon from "@hugeicons/core-free-icons/MicOff01Icon";
import MoreHorizontalIcon from "@hugeicons/core-free-icons/MoreHorizontalIcon";
import Notification01Icon from "@hugeicons/core-free-icons/Notification01Icon";
import NotificationOff01Icon from "@hugeicons/core-free-icons/NotificationOff01Icon";
import PauseIcon from "@hugeicons/core-free-icons/PauseIcon";
import PencilEdit01Icon from "@hugeicons/core-free-icons/PencilEdit01Icon";
import PinIcon from "@hugeicons/core-free-icons/PinIcon";
import PinOffIcon from "@hugeicons/core-free-icons/PinOffIcon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import SmileIcon from "@hugeicons/core-free-icons/SmileIcon";
import Tick02Icon from "@hugeicons/core-free-icons/Tick02Icon";
import TickDouble02Icon from "@hugeicons/core-free-icons/TickDouble02Icon";
import Video01Icon from "@hugeicons/core-free-icons/Video01Icon";
import {
  checkPermission as checkMicPermission,
  getStatus as getRecorderStatus,
  pauseRecording,
  requestPermission as requestMicPermission,
  resumeRecording,
  startRecording,
  stopRecording,
} from "tauri-plugin-audio-recorder-api";
import {
  discardVoiceNote,
  getChatMembers,
  prepareVoiceRecording,
  type ChatMember,
  type Folder,
  type MentionRange,
  type ReplyTo,
  type RoomCapabilities,
  type RoomSummary,
  type SyncStateEvent,
  type TimelineItem,
  type TypingUser,
} from "@/lib/ipc";
import {
  dateKey,
  formatDateDivider,
  formatTime,
  isRemoteTimelineItem,
  networkIcon,
  networkLabel,
  parseNoticePresentation,
  senderLabel,
  toEpochMs,
} from "@/lib/format";
import {
  formatDuration,
  formatFileSize,
  inferMimeFromFile,
  MAX_UPLOAD_BYTES,
} from "@/lib/media";
import { threadsEnabled } from "@/lib/features";
import { renderRichMessage, stripReplyFallback } from "@/lib/richtext";
import {
  buildMentionRanges,
  filterMentionCandidates,
  findMentionQuery,
  mentionToken,
  type PendingMention,
} from "@/lib/mentions";
import { showToast, warnQuiet } from "@/lib/toast";
import { getDraft, setDraft } from "@/stores/session";
import MediaLightbox from "./MediaLightbox.vue";
import MediaMessage from "./MediaMessage.vue";
import RoomAvatar from "./RoomAvatar.vue";
import { Button } from "./ui/button";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "./ui/context-menu";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "./ui/dialog";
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
const QUICK_REACTIONS = ["👍", "❤️", "😂", "😮", "😢", "🙏"] as const;

const props = defineProps<{
  room: RoomSummary | null;
  capabilities?: RoomCapabilities | null;
  capabilitiesLoading?: boolean;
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
}>();

const emit = defineEmits<{
  (e: "back"): void;
  (e: "send", body: string, replyTo?: string, mentions?: MentionRange[]): void;
  (e: "send-media", file: File, caption?: string, replyTo?: string): void;
  (e: "send-voice", filePath: string, durationMs: number, replyTo?: string): void;
  (e: "react", eventId: string, key: string): void;
  (e: "edit", eventId: string, body: string): void;
  (e: "delete", eventId: string): void;
  (e: "open-thread", item: TimelineItem): void;
  (e: "clear-highlight"): void;
  (e: "retry-send", localEchoId: string): void;
  (e: "cancel-send", localEchoId: string): void;
  (e: "typing", roomId: string, typing: boolean): void;
  (e: "mark-read", roomId: string): void;
  (e: "load-older"): void;
  (e: "jump-to-latest"): void;
  (e: "toggle-pin", roomId: string): void;
  (e: "toggle-mute", roomId: string): void;
  (e: "toggle-archive", roomId: string): void;
  (e: "toggle-folder", folderId: string, roomId: string): void;
  (e: "open-categories"): void;
  (e: "open-accounts"): void;
}>();

const draft = ref(props.room ? getDraft(props.room.room_id) : "");
const mentionOpen = ref(false);
const mentionMembers = ref<ChatMember[]>([]);
const mentionCandidates = ref<ChatMember[]>([]);
const mentionIndex = ref(0);
const pendingMentions = ref<PendingMention[]>([]);
let mentionMembersRoomId: string | null = null;
let mentionLoading = false;
const scroller = ref<HTMLElement | null>(null);
const textareaRef = ref<HTMLTextAreaElement | null>(null);
const fileInputRef = ref<HTMLInputElement | null>(null);
const showJumpButton = ref(false);
const unseenWhileScrolled = ref(0);
const unreadDividerEventId = ref<string | null>(null);
const freshMessageIds = ref<Set<string>>(new Set());
const swipeOffsetX = ref(0);
const replyTarget = ref<TimelineItem | null>(null);
const editTarget = ref<TimelineItem | null>(null);
const deleteTarget = ref<TimelineItem | null>(null);
const lightboxItem = ref<TimelineItem | null>(null);
const activeVideoControls = ref<Record<string, boolean>>({});
const pendingFile = ref<File | null>(null);
const pendingPreviewUrl = ref<string | null>(null);
const pendingMime = ref("");
const attachmentError = ref<string | null>(null);
const recordingState = ref<"idle" | "recording" | "paused">("idle");
const recordingBusy = ref(false);
const recordingMs = ref(0);
const dragActive = ref(false);
const flashedEventId = ref<string | null>(null);
const reactionMotion = ref(new Map<string, "pop" | "bump">());

let recordingTimer: number | null = null;
let recordingStartedAt = 0;
let recordingAccumulatedMs = 0;
let recordingOutputBase: string | null = null;
let typingStopTimer: number | null = null;
let lastTypingSentAt = 0;
let typingActiveRoomId: string | null = null;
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

const composerAccountLabel = computed(() =>
  props.room && props.room.network === "whatsapp"
    ? props.room.account_label
    : "",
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

const readStatusMap = computed(() => {
  const readEventIds = new Set<string>();
  let latestReadOwnId: string | null = null;
  let latestReaders: string[] = [];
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
      isRemoteEvent(item)
    ) {
      readEventIds.add(item.event_id);
      if (latestReadOwnId === null) {
        latestReadOwnId = item.event_id;
      }
    }
  }

  return { readEventIds, latestReadOwnId, latestReaders };
});

watch(
  () => {
    const last = props.items[props.items.length - 1];
    return [
      props.room?.room_id ?? null,
      last?.event_id ?? null,
      last?.is_own ?? true,
      last ? isRemoteEvent(last) : false,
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

function readReceiptLabel(readers: string[]): string {
  if (props.room?.is_dm || readers.length <= 1) {
    return props.room?.is_dm || readers.length === 0
      ? "Read"
      : `Read by ${readers[0]}`;
  }
  return `Read by ${readers.length}`;
}

function clearTypingNotice(): void {
  if (typingStopTimer !== null) {
    window.clearTimeout(typingStopTimer);
    typingStopTimer = null;
  }
  if (typingActiveRoomId) {
    const prevRoom = typingActiveRoomId;
    typingActiveRoomId = null;
    lastTypingSentAt = 0;
    emit("typing", prevRoom, false);
  }
}

function handleComposerTyping(): void {
  const roomId = props.room?.room_id;
  if (!roomId || editTarget.value) {
    clearTypingNotice();
    return;
  }
  if (draft.value.trim().length === 0) {
    clearTypingNotice();
    return;
  }
  const now = Date.now();
  if (typingActiveRoomId !== roomId || now - lastTypingSentAt > 4000) {
    typingActiveRoomId = roomId;
    lastTypingSentAt = now;
    emit("typing", roomId, true);
  }
  if (typingStopTimer !== null) {
    window.clearTimeout(typingStopTimer);
  }
  typingStopTimer = window.setTimeout(() => {
    clearTypingNotice();
  }, 4500);
}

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

const canSendMessages = computed(
  () => props.capabilities?.can_send_messages ?? true,
);

const voiceUnsupportedReason = computed<string | null>(() => {
  if (!props.capabilities) {
    return null;
  }
  if (!props.capabilities.can_send_voice) {
    return (
      props.capabilities.voice_unsupported_reason ||
      "Voice notes are not supported in this chat."
    );
  }
  return null;
});

const canSend = computed(
  () =>
    canSendMessages.value &&
    !(props.sending && pendingFile.value !== null) &&
    (draft.value.trim().length > 0 || pendingFile.value !== null),
);

const showMicButton = computed(
  () =>
    recordingState.value === "idle" &&
    !editTarget.value &&
    !pendingFile.value &&
    draft.value.trim().length === 0,
);

const recordingLabel = computed(
  () => formatDuration(recordingMs.value) || "0:00",
);

function stopRecordingClock(): void {
  if (recordingTimer !== null) {
    window.clearInterval(recordingTimer);
    recordingTimer = null;
  }
}

function startRecordingClock(): void {
  stopRecordingClock();
  recordingTimer = window.setInterval(() => {
    if (recordingState.value === "recording") {
      recordingMs.value = recordingAccumulatedMs + (Date.now() - recordingStartedAt);
      void getRecorderStatus()
        .then((status) => {
          if (status.state === "recording" && status.durationMs > 0) {
            recordingMs.value = status.durationMs;
          }
        })
        .catch(warnQuiet("recorder status"));
    }
  }, 250);
}

async function beginVoiceRecording(): Promise<void> {
  if (recordingBusy.value || recordingState.value !== "idle" || props.sending || !props.room) {
    return;
  }
  if (voiceUnsupportedReason.value) {
    attachmentError.value = voiceUnsupportedReason.value;
    return;
  }
  if (props.capabilitiesLoading) {
    return;
  }
  recordingBusy.value = true;
  attachmentError.value = null;
  try {
    let perm = await checkMicPermission();
    if (!perm.granted) {
      if (!perm.canRequest) {
        attachmentError.value =
          "Microphone access is blocked. Enable microphone permission for Meld in system settings.";
        return;
      }
      perm = await requestMicPermission();
      if (!perm.granted) {
        attachmentError.value = "Microphone permission is required to record voice notes.";
        return;
      }
    }
    const outputPath = await prepareVoiceRecording();
    recordingOutputBase = outputPath;
    await startRecording({
      outputPath,
      quality: "medium",
      maxDuration: props.capabilities?.max_voice_duration_secs ?? 300,
    });
    recordingAccumulatedMs = 0;
    recordingStartedAt = Date.now();
    recordingMs.value = 0;
    recordingState.value = "recording";
    startRecordingClock();
  } catch (err) {
    recordingOutputBase = null;
    recordingState.value = "idle";
    attachmentError.value =
      err instanceof Error ? err.message : typeof err === "string" ? err : "Could not start microphone recording.";
  } finally {
    recordingBusy.value = false;
  }
}

async function toggleVoicePause(): Promise<void> {
  if (recordingBusy.value || recordingState.value === "idle") {
    return;
  }
  recordingBusy.value = true;
  try {
    if (recordingState.value === "recording") {
      await pauseRecording();
      recordingAccumulatedMs = recordingMs.value;
      recordingState.value = "paused";
      stopRecordingClock();
    } else {
      await resumeRecording();
      recordingStartedAt = Date.now();
      recordingState.value = "recording";
      startRecordingClock();
    }
  } catch (err) {
    attachmentError.value =
      err instanceof Error ? err.message : "Could not update recording state.";
  } finally {
    recordingBusy.value = false;
  }
}

async function discardVoiceRecording(): Promise<void> {
  if (recordingState.value === "idle" && !recordingOutputBase) {
    return;
  }
  stopRecordingClock();
  const prevState = recordingState.value;
  const fallbackBase = recordingOutputBase;
  recordingState.value = "idle";
  recordingMs.value = 0;
  recordingAccumulatedMs = 0;
  recordingOutputBase = null;
  if (prevState !== "idle") {
    try {
      const result = await stopRecording();
      if (result.filePath) {
        await discardVoiceNote(result.filePath);
      }
    } catch {
      if (fallbackBase) {
        void discardVoiceNote(`${fallbackBase}.wav`).catch(warnQuiet("discard voice note"));
        void discardVoiceNote(`${fallbackBase}.m4a`).catch(warnQuiet("discard voice note"));
      }
    }
  }
}

async function finishVoiceRecording(): Promise<void> {
  if (recordingBusy.value || recordingState.value === "idle" || !props.room) {
    return;
  }
  recordingBusy.value = true;
  stopRecordingClock();
  const elapsedFallback = recordingMs.value;
  const replyId = replyTarget.value?.event_id;
  try {
    const result = await stopRecording();
    recordingState.value = "idle";
    recordingMs.value = 0;
    recordingAccumulatedMs = 0;
    recordingOutputBase = null;
    if (!result.filePath || result.fileSize === 0) {
      attachmentError.value = "Voice recording was empty.";
      return;
    }
    const duration = result.durationMs > 0 ? result.durationMs : elapsedFallback;
    if (duration < 300) {
      await discardVoiceNote(result.filePath);
      attachmentError.value = "Hold or record a little longer before sending.";
      return;
    }
    replyTarget.value = null;
    pinnedToBottom = true;
    showJumpButton.value = false;
    emit("send-voice", result.filePath, duration, replyId);
    void nextTick(() => scrollToBottom(false));
  } catch (err) {
    recordingState.value = "idle";
    recordingMs.value = 0;
    recordingAccumulatedMs = 0;
    recordingOutputBase = null;
    attachmentError.value =
      err instanceof Error ? err.message : typeof err === "string" ? err : "Could not finish voice recording.";
  } finally {
    recordingBusy.value = false;
  }
}

onUnmounted(() => {
  clearTypingNotice();
  void discardVoiceRecording();
});

function isRemoteEvent(item: TimelineItem): boolean {
  return isRemoteTimelineItem(item);
}

function canActOn(item: TimelineItem): boolean {
  return item.kind !== "redacted" && isRemoteEvent(item);
}

function canEdit(item: TimelineItem): boolean {
  return item.is_own && item.kind === "text" && isRemoteEvent(item);
}

function canDelete(item: TimelineItem): boolean {
  return item.is_own && item.kind !== "redacted" && isRemoteEvent(item);
}

function canCopy(item: TimelineItem): boolean {
  if (item.kind === "redacted" || item.kind === "sticker") {
    return false;
  }
  return Boolean(item.body && item.body.trim().length > 0);
}

function hasAnyMenuAction(item: TimelineItem): boolean {
  return canActOn(item) || canCopy(item);
}

function hasReacted(item: TimelineItem, key: string): boolean {
  return item.reactions.some((r) => r.key === key && r.mine);
}

function replySenderLabel(reply: ReplyTo): string {
  const named = reply.sender_name?.trim();
  if (named) {
    return named;
  }
  if (reply.sender) {
    const localpart = reply.sender.replace(/^@/, "").split(":")[0];
    if (localpart) {
      return localpart;
    }
  }
  return "Message";
}

function previewForItem(item: TimelineItem): string {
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
  if (item.kind === "image" && item.media?.is_gif) {
    return item.body?.trim() ? `GIF: ${item.body.trim()}` : "GIF";
  }
  if (item.kind === "video" && item.media?.is_gif) {
    return item.body?.trim() ? `GIF: ${item.body.trim()}` : "GIF";
  }
  const desc = mediaDescriptor(item.kind);
  const caption = item.body?.trim();
  if (caption) {
    return `${desc.label}: ${caption}`;
  }
  if (item.kind === "file" && item.media?.filename?.trim()) {
    return item.media.filename.trim();
  }
  return desc.label;
}

function isFramedVisual(item: TimelineItem): boolean {
  return (item.kind === "image" || item.kind === "video") && Boolean(item.media);
}

function isStandaloneVisual(item: TimelineItem): boolean {
  return (
    isFramedVisual(item) &&
    !hasMediaCaption(item) &&
    !item.reply_to
  );
}

function hasMediaCaption(item: TimelineItem): boolean {
  return (
    (item.kind === "image" ||
      item.kind === "video" ||
      item.kind === "audio" ||
      item.kind === "file") &&
    Boolean(item.body && item.body.trim().length > 0)
  );
}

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

function showInlineMeta(entry: GroupedTimelineEntry): boolean {
  if (
    isStandaloneVisual(entry.item) &&
    activeVideoControls.value[entry.item.event_id]
  ) {
    return false;
  }
  return (
    entry.isLast ||
    entry.item.edited ||
    entry.item.send_state === "queued" ||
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
  if (item.kind === "sticker") {
    return "bg-transparent p-0";
  }
  if (item.kind === "redacted") {
    return "bg-sidebar border border-border text-muted-foreground px-3.5 py-2";
  }
  if (isStandaloneVisual(item)) {
    return "relative overflow-hidden p-0 bg-transparent border border-border";
  }
  if (isFramedVisual(item)) {
    const surface = item.is_own
      ? "bg-primary text-primary-foreground"
      : "bg-bubble-in text-bubble-in-foreground";
    return `w-min overflow-hidden p-0 ${surface}`;
  }
  if (item.is_own) {
    return "bg-primary text-primary-foreground px-3.5 py-2";
  }
  return "bg-bubble-in text-bubble-in-foreground px-3.5 py-2";
}

function noticeSurfaceClass(tone: "default" | "warning" | "error" | "success"): string {
  if (tone === "error") {
    return "border-destructive/25 bg-destructive-subtle text-destructive";
  }
  return "border-border bg-sidebar text-muted-foreground";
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

function prefersReducedMotion(): boolean {
  return (
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  );
}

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
  if (threadsEnabled && item.thread_summary && item.thread_summary.reply_count > 0) {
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

function jumpToEvent(eventId: string): void {
  if (!eventId) {
    return;
  }
  const idx = groupedItems.value.findIndex(
    (entry) => entry.item.event_id === eventId,
  );
  if (idx < 0) {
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

function focusComposer(): void {
  void nextTick(() => {
    resizeComposer();
    textareaRef.value?.focus();
  });
}

function closeMention(): void {
  mentionOpen.value = false;
  mentionCandidates.value = [];
  mentionIndex.value = 0;
}

const canMention = computed(
  () =>
    props.room?.is_dm === false &&
    !editTarget.value &&
    !pendingFile.value,
);

async function loadMentionMembers(): Promise<void> {
  const roomId = props.room?.room_id;
  if (
    !roomId ||
    mentionLoading ||
    props.room?.is_dm !== false ||
    mentionMembersRoomId === roomId
  ) {
    return;
  }
  mentionLoading = true;
  try {
    const members = await getChatMembers(roomId);
    if (props.room?.room_id !== roomId) {
      return;
    }
    mentionMembers.value = members;
    mentionMembersRoomId = roomId;
    updateMentionState();
  } catch {
    closeMention();
  } finally {
    mentionLoading = false;
  }
}

function updateMentionState(): void {
  const el = textareaRef.value;
  if (!canMention.value || !el || el.disabled) {
    closeMention();
    return;
  }
  const found = findMentionQuery(draft.value, el.selectionStart ?? draft.value.length);
  if (!found) {
    closeMention();
    return;
  }
  if (mentionMembersRoomId !== props.room?.room_id) {
    mentionCandidates.value = [];
    mentionOpen.value = false;
    void loadMentionMembers();
    return;
  }
  mentionCandidates.value = filterMentionCandidates(
    mentionMembers.value,
    found.query,
  );
  mentionIndex.value = 0;
  mentionOpen.value = mentionCandidates.value.length > 0;
}

function moveMention(delta: number): void {
  if (!mentionOpen.value || mentionCandidates.value.length === 0) {
    return;
  }
  const count = mentionCandidates.value.length;
  mentionIndex.value = (mentionIndex.value + delta + count) % count;
}

function selectMention(member: ChatMember): void {
  const el = textareaRef.value;
  if (!el) {
    return;
  }
  const caret = el.selectionStart ?? draft.value.length;
  const found = findMentionQuery(draft.value, caret);
  if (!found) {
    closeMention();
    return;
  }
  const token = mentionToken(member);
  const start = found.start;
  const next = `${draft.value.slice(0, start)}${token} ${draft.value.slice(caret)}`;
  draft.value = next;
  pendingMentions.value.push({ id: member.id, token });
  const nextCaret = start + token.length + 1;
  closeMention();
  void nextTick(() => {
    el.focus();
    el.setSelectionRange(nextCaret, nextCaret);
    resizeComposer();
  });
}

function takeMentionRanges(text: string): MentionRange[] {
  if (pendingMentions.value.length === 0) {
    return [];
  }
  const ranges = buildMentionRanges(text, pendingMentions.value);
  pendingMentions.value = [];
  return ranges;
}

function startReply(item: TimelineItem): void {
  editTarget.value = null;
  replyTarget.value = item;
  focusComposer();
}

function startEdit(item: TimelineItem): void {
  clearPendingFile();
  closeMention();
  pendingMentions.value = [];
  replyTarget.value = null;
  editTarget.value = item;
  const raw = item.body ?? "";
  draft.value = item.reply_to ? stripReplyFallback(raw) : raw;
  focusComposer();
}

function clearPendingFile(): void {
  if (pendingPreviewUrl.value) {
    URL.revokeObjectURL(pendingPreviewUrl.value);
    pendingPreviewUrl.value = null;
  }
  pendingFile.value = null;
  pendingMime.value = "";
  attachmentError.value = null;
  if (fileInputRef.value) {
    fileInputRef.value.value = "";
  }
}

function stageFile(file: File): void {
  attachmentError.value = null;
  if (file.size === 0) {
    attachmentError.value = "Selected file is empty.";
    return;
  }
  if (file.size > MAX_UPLOAD_BYTES) {
    attachmentError.value = "File exceeds the 24 MB limit.";
    return;
  }
  if (editTarget.value !== null) {
    editTarget.value = null;
    draft.value = "";
  }
  if (pendingPreviewUrl.value) {
    URL.revokeObjectURL(pendingPreviewUrl.value);
    pendingPreviewUrl.value = null;
  }
  const mime = inferMimeFromFile(file);
  pendingFile.value = file;
  pendingMime.value = mime;
  if (mime.startsWith("image/") || mime.startsWith("video/")) {
    pendingPreviewUrl.value = URL.createObjectURL(file);
  }
  focusComposer();
}

function openFilePicker(): void {
  if (props.sending || !props.room) {
    return;
  }
  fileInputRef.value?.click();
}

function onFileInputChange(event: Event): void {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (file) {
    stageFile(file);
  }
}

function handlePaste(event: ClipboardEvent): void {
  if (props.sending || !props.room || editTarget.value) {
    return;
  }
  const items = event.clipboardData?.items;
  if (!items) {
    return;
  }
  for (const item of Array.from(items)) {
    if (item.kind === "file") {
      const file = item.getAsFile();
      if (file) {
        event.preventDefault();
        stageFile(file);
        return;
      }
    }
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
  const file = event.dataTransfer?.files?.[0];
  if (file) {
    event.preventDefault();
    stageFile(file);
  }
}

function pendingFileIcon(): IconSvgObject {
  if (pendingMime.value.startsWith("image/")) {
    return Image01Icon;
  }
  if (pendingMime.value.startsWith("video/")) {
    return Video01Icon;
  }
  if (pendingMime.value.startsWith("audio/")) {
    return Mic01Icon;
  }
  return File01Icon;
}

function cancelComposerMode(): void {
  const wasEditing = editTarget.value !== null;
  replyTarget.value = null;
  editTarget.value = null;
  if (wasEditing) {
    draft.value = "";
    resetComposerHeight();
  }
}

function copyItemText(item: TimelineItem): void {
  const raw = item.body;
  if (!raw) {
    return;
  }
  const text = item.reply_to ? stripReplyFallback(raw) : raw;
  void navigator.clipboard
    ?.writeText(text)
    .then(() => showToast("Copied"))
    .catch(() => showToast("Could not copy"));
}

function confirmDelete(): void {
  const target = deleteTarget.value;
  if (!target) {
    return;
  }
  deleteTarget.value = null;
  if (replyTarget.value?.event_id === target.event_id) {
    replyTarget.value = null;
  }
  if (editTarget.value?.event_id === target.event_id) {
    cancelComposerMode();
  }
  emit("delete", target.event_id);
}

function handleSend(): void {
  if (!props.room) {
    return;
  }

  if (pendingFile.value) {
    if (props.sending) {
      return;
    }
    const file = pendingFile.value;
    const caption = draft.value.trim() ? draft.value : undefined;
    const replyId = replyTarget.value?.event_id;
    clearPendingFile();
    closeMention();
    pendingMentions.value = [];
    replyTarget.value = null;
    draft.value = "";
    resetComposerHeight();
    pinnedToBottom = true;
    showJumpButton.value = false;
    emit("send-media", file, caption, replyId);
    void nextTick(() => scrollToBottom(false));
    return;
  }

  const value = draft.value;
  if (!value.trim()) {
    return;
  }

  if (editTarget.value) {
    const target = editTarget.value;
    const original = target.reply_to
      ? stripReplyFallback(target.body ?? "")
      : (target.body ?? "");
    editTarget.value = null;
    closeMention();
    pendingMentions.value = [];
    draft.value = "";
    resetComposerHeight();
    if (value.trim() !== original.trim()) {
      emit("edit", target.event_id, value);
    }
    return;
  }

  const replyId = replyTarget.value?.event_id;
  const mentions = takeMentionRanges(value);
  closeMention();
  clearTypingNotice();
  replyTarget.value = null;
  draft.value = "";
  resetComposerHeight();
  pinnedToBottom = true;
  showJumpButton.value = false;
  emit("send", value, replyId, mentions.length > 0 ? mentions : undefined);
  void nextTick(() => scrollToBottom(false));
}

function handleKeydown(event: KeyboardEvent): void {
  if (mentionOpen.value && mentionCandidates.value.length > 0) {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      moveMention(1);
      return;
    }
    if (event.key === "ArrowUp") {
      event.preventDefault();
      moveMention(-1);
      return;
    }
    if (
      (event.key === "Enter" || event.key === "Tab") &&
      !event.shiftKey &&
      !event.isComposing
    ) {
      event.preventDefault();
      const member = mentionCandidates.value[mentionIndex.value];
      if (member) {
        selectMention(member);
      }
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      closeMention();
      return;
    }
  }
  if (
    event.key === "Escape" &&
    (replyTarget.value || editTarget.value || pendingFile.value)
  ) {
    event.preventDefault();
    if (pendingFile.value) {
      clearPendingFile();
    } else {
      cancelComposerMode();
    }
    return;
  }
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

onUnmounted(() => {
  if (flashTimer !== null) {
    window.clearTimeout(flashTimer);
    flashTimer = null;
  }
  if (reactionMotionTimer !== null) {
    window.clearTimeout(reactionMotionTimer);
    reactionMotionTimer = null;
  }
  if (pendingPreviewUrl.value) {
    URL.revokeObjectURL(pendingPreviewUrl.value);
    pendingPreviewUrl.value = null;
  }
});

watch(
  () => props.room?.room_id,
  (roomId) => {
    pendingAnchor = null;
    showJumpButton.value = false;
    unseenWhileScrolled.value = 0;
    unreadDividerEventId.value = null;
    initialUnreadSnapshot = props.room?.unread_count ?? 0;
    freshMessageIds.value = new Set();
    swipeOffsetX.value = 0;
    swipeTracking = false;
    prevObservedRoomId = roomId ?? null;
    prevTailEventId = props.items[props.items.length - 1]?.event_id ?? null;
    pinnedToBottom = true;
    replyTarget.value = null;
    clearTypingNotice();
    clearPendingFile();
    closeMention();
    pendingMentions.value = [];
    mentionMembers.value = [];
    mentionMembersRoomId = null;
    void discardVoiceRecording();
    lastMarkedEventId = null;
    lightboxItem.value = null;
    activeVideoControls.value = {};
    dragDepth = 0;
    dragActive.value = false;
    if (editTarget.value !== null) {
      editTarget.value = null;
      draft.value = "";
    }
    deleteTarget.value = null;
    flashedEventId.value = null;
    autoPaginateBlockedUntil = Date.now() + 600;
    draft.value = roomId ? getDraft(roomId) : "";
    void nextTick(() => {
      if (draft.value.length > 0) {
        resizeComposer();
      } else {
        resetComposerHeight();
      }
      settleBottomScroll();
    });
  },
);

watch(draft, (value) => {
  const roomId = props.room?.room_id;
  if (roomId && !editTarget.value) {
    setDraft(roomId, value);
  }
});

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
        Up to 24 MB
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
      <Button
        type="button"
        variant="outline"
        size="sm"
        class="mt-1"
        @click="emit('open-accounts')"
      >
        Manage accounts
      </Button>
    </div>

    <template v-else>
      <div class="relative flex-1 min-h-0 flex flex-col">
        <div class="pointer-events-none absolute inset-x-0 top-0 z-10 flex flex-col">
          <header
            data-tauri-drag-region
            class="pointer-events-auto surface-glass h-[calc(56px+env(safe-area-inset-top))] pt-[env(safe-area-inset-top)] pl-[calc(0.5rem+env(safe-area-inset-left))] pr-[calc(0.5rem+env(safe-area-inset-right))] md:h-14 md:pt-0 md:px-4 border-b border-border flex items-center justify-between gap-3 shrink-0"
          >
            <div data-tauri-drag-region class="flex items-center gap-2.5 md:gap-3 min-w-0 flex-1">
              <button
                type="button"
                class="md:hidden inline-flex h-11 w-11 items-center justify-center rounded-[10px] text-accent-text hover:bg-row-hover transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 shrink-0"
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
                <span
                  class="text-[0.75rem] truncate leading-tight"
                  :class="typingSubtitle ? 'text-accent-text font-medium' : 'text-muted-foreground'"
                >
                  {{ typingSubtitle || roomSubtitle }}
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
          class="flex-1 overflow-y-auto overflow-x-hidden overscroll-y-contain pt-[calc(56px+env(safe-area-inset-top)+16px)] scroll-pt-[calc(56px+env(safe-area-inset-top)+16px)] md:pt-[72px] md:scroll-pt-[72px] pb-4 px-3 md:px-6 flex flex-col"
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
                v-if="searchActive"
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
                    <div v-if="entry.showDate" class="my-4 first:mt-1 flex justify-center">
                      <span
                        class="px-2 py-0.5 text-[0.75rem] font-medium leading-none tracking-[-0.005em] text-muted-foreground tabular-nums select-none"
                      >
                        {{ entry.dateLabel }}
                      </span>
                    </div>

                    <div
                      v-if="unreadDividerEventId === entry.item.event_id"
                      class="my-3 flex items-center gap-3 px-2 select-none"
                    >
                      <span class="h-px flex-1 bg-primary/35" />
                      <span class="text-[0.6875rem] font-semibold tracking-[0.01em] text-accent-text">
                        New messages
                      </span>
                      <span class="h-px flex-1 bg-primary/35" />
                    </div>

                  <div
                    v-if="entry.item.kind === 'notice'"
                    :data-event-id="entry.item.event_id"
                    class="max-w-[min(86%,520px)] mx-auto my-2 flex items-start gap-2 rounded-[14px] border px-3.5 py-2 text-[0.8125rem] leading-[1.4]"
                    :class="[
                      noticeSurfaceClass(parseNoticePresentation(entry.item.body, entry.item.formatted_body).tone),
                      flashedEventId === entry.item.event_id ? 'reply-flash' : undefined,
                    ]"
                  >
                    <HugeiconsIcon
                      v-if="parseNoticePresentation(entry.item.body, entry.item.formatted_body).icon"
                      :icon="parseNoticePresentation(entry.item.body, entry.item.formatted_body).icon!"
                      :size="15"
                      :stroke-width="1.8"
                      class="mt-0.5 shrink-0"
                      aria-hidden="true"
                    />
                    <div
                      class="rich-body min-w-0"
                      v-html="
                        renderRichMessage(
                          parseNoticePresentation(entry.item.body, entry.item.formatted_body).text,
                          parseNoticePresentation(entry.item.body, entry.item.formatted_body).html,
                          false,
                        )
                      "
                    />
                  </div>

                  <div
                    v-else
                    :data-event-id="entry.item.event_id"
                    class="flex flex-col"
                    :class="[
                      entry.item.is_own ? 'items-end' : 'items-start',
                      freshMessageIds.has(entry.item.event_id) ? 'meld-msg-settle' : undefined,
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
                      class="group/msg flex items-end gap-1 w-full"
                      :class="entry.item.is_own ? 'justify-end' : 'justify-start'"
                    >
                      <template v-if="entry.item.is_own && hasAnyMenuAction(entry.item)">
                        <div class="md:hidden [@media(hover:none)]:inline-flex items-center shrink-0">
                          <DropdownMenu>
                            <DropdownMenuTrigger as-child>
                              <button
                                type="button"
                                aria-label="Message actions"
                                class="relative inline-flex h-9 w-9 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground before:content-[''] before:absolute before:-inset-1 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                              >
                                <HugeiconsIcon
                                  :icon="MoreHorizontalIcon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                              </button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="start" class="w-56">
                              <div
                                v-if="canActOn(entry.item)"
                                class="flex items-center justify-between gap-0.5 px-1 py-1"
                              >
                                <DropdownMenuItem
                                  v-for="emoji in QUICK_REACTIONS"
                                  :key="emoji"
                                  :aria-label="`React with ${emoji}`"
                                  class="min-h-0 h-9 w-9 justify-center p-0 text-[1rem] rounded-[8px] transition-transform duration-150 motion-safe:hover:scale-110 motion-safe:active:scale-125"
                                  :class="hasReacted(entry.item, emoji) ? 'bg-accent' : undefined"
                                  @select="emit('react', entry.item.event_id, emoji)"
                                >
                                  {{ emoji }}
                                </DropdownMenuItem>
                              </div>
                              <DropdownMenuSeparator v-if="canActOn(entry.item)" />
                              <DropdownMenuItem
                                v-if="canActOn(entry.item)"
                                @select="startReply(entry.item)"
                              >
                                <HugeiconsIcon
                                  :icon="ArrowTurnBackwardIcon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Reply</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem
                                v-if="threadsEnabled && canActOn(entry.item)"
                                @select="emit('open-thread', entry.item)"
                              >
                                <HugeiconsIcon
                                  :icon="BubbleChatIcon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Reply in thread</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem
                                v-if="canCopy(entry.item)"
                                @select="copyItemText(entry.item)"
                              >
                                <HugeiconsIcon
                                  :icon="Copy01Icon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Copy text</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem
                                v-if="canEdit(entry.item)"
                                @select="startEdit(entry.item)"
                              >
                                <HugeiconsIcon
                                  :icon="PencilEdit01Icon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Edit</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem
                                v-if="canDelete(entry.item)"
                                variant="destructive"
                                @select="deleteTarget = entry.item"
                              >
                                <HugeiconsIcon
                                  :icon="Delete02Icon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Delete</span>
                              </DropdownMenuItem>
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </div>

                        <div
                          class="hidden md:flex [@media(hover:none)]:hidden items-center gap-0.5 shrink-0 pb-1 opacity-0 group-hover/msg:opacity-100 group-focus-within/msg:opacity-100 group-has-[[data-state=open]]/msg:opacity-100 transition-opacity duration-150"
                        >
                          <time
                            v-if="!showInlineMeta(entry)"
                            :datetime="toIsoString(entry.item.ts)"
                            class="text-[0.6875rem] text-muted-foreground tabular-nums pr-1 select-none"
                          >
                            {{ formatTime(entry.item.ts) }}
                          </time>

                          <DropdownMenu>
                            <DropdownMenuTrigger as-child>
                              <button
                                type="button"
                                aria-label="Message actions"
                                class="inline-flex h-7 w-7 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                              >
                                <HugeiconsIcon
                                  :icon="MoreHorizontalIcon"
                                  :size="15"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                              </button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end" class="w-44">
                              <DropdownMenuItem
                                v-if="canCopy(entry.item)"
                                @select="copyItemText(entry.item)"
                              >
                                <HugeiconsIcon
                                  :icon="Copy01Icon"
                                  :size="15"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Copy text</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem
                                v-if="canEdit(entry.item)"
                                @select="startEdit(entry.item)"
                              >
                                <HugeiconsIcon
                                  :icon="PencilEdit01Icon"
                                  :size="15"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Edit</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem
                                v-if="canDelete(entry.item)"
                                variant="destructive"
                                @select="deleteTarget = entry.item"
                              >
                                <HugeiconsIcon
                                  :icon="Delete02Icon"
                                  :size="15"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Delete</span>
                              </DropdownMenuItem>
                            </DropdownMenuContent>
                          </DropdownMenu>

                          <button
                            v-if="canActOn(entry.item)"
                            type="button"
                            aria-label="Reply to message"
                            class="inline-flex h-7 w-7 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                            @click="startReply(entry.item)"
                          >
                            <HugeiconsIcon
                              :icon="ArrowTurnBackwardIcon"
                              :size="15"
                              :stroke-width="1.75"
                              aria-hidden="true"
                            />
                          </button>

                          <DropdownMenu v-if="canActOn(entry.item)">
                            <DropdownMenuTrigger as-child>
                              <button
                                type="button"
                                aria-label="Add reaction"
                                class="inline-flex h-7 w-7 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                              >
                                <HugeiconsIcon
                                  :icon="SmileIcon"
                                  :size="15"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                              </button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent
                              align="end"
                              side="top"
                              class="min-w-0 w-auto p-1 rounded-full"
                            >
                              <div class="flex items-center gap-0.5">
                                <DropdownMenuItem
                                  v-for="emoji in QUICK_REACTIONS"
                                  :key="emoji"
                                  :aria-label="`React with ${emoji}`"
                                  class="min-h-0 h-8 w-8 justify-center p-0 text-[1rem] rounded-full transition-transform duration-150 motion-safe:hover:scale-110 motion-safe:active:scale-125"
                                  :class="hasReacted(entry.item, emoji) ? 'bg-accent' : undefined"
                                  @select="emit('react', entry.item.event_id, emoji)"
                                >
                                  {{ emoji }}
                                </DropdownMenuItem>
                              </div>
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </div>
                      </template>
                      <time
                        v-else-if="entry.item.is_own && !showInlineMeta(entry)"
                        :datetime="toIsoString(entry.item.ts)"
                        class="hidden md:inline-block opacity-0 group-hover/msg:opacity-100 transition-opacity duration-150 text-[0.6875rem] text-muted-foreground tabular-nums px-1.5 pb-1.5 select-none shrink-0"
                      >
                        {{ formatTime(entry.item.ts) }}
                      </time>

                      <ContextMenu>
                        <ContextMenuTrigger
                          as-child
                          :disabled="!hasAnyMenuAction(entry.item)"
                        >
                          <div
                            class="max-w-[76%] md:max-w-[min(68%,560px)] min-w-0 flex flex-col transition-shadow duration-150"
                            :class="[
                              bubbleRadiusClass(entry),
                              bubbleSurfaceClass(entry.item),
                              flashedEventId === entry.item.event_id ? 'reply-flash' : undefined,
                            ]"
                            :title="!showInlineMeta(entry) ? formatTime(entry.item.ts) : undefined"
                          >
                            <button
                              v-if="entry.item.reply_to && entry.item.kind !== 'redacted'"
                              type="button"
                              class="min-w-0 text-left rounded-[10px] border-l-2 px-2.5 py-1.5 transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                              :class="[
                                isFramedVisual(entry.item) ? 'mx-2.5 mt-2 mb-2' : 'w-full mb-1.5',
                                entry.item.kind === 'sticker'
                                  ? 'bg-sidebar hover:bg-row-hover border-primary text-foreground border border-border'
                                  : entry.item.is_own
                                    ? 'bg-primary-foreground/15 hover:bg-primary-foreground/20 border-primary-foreground/80 text-primary-foreground'
                                    : 'bg-background/70 hover:bg-background border-primary text-foreground',
                              ]"
                              @click="jumpToEvent(entry.item.reply_to.event_id)"
                            >
                              <span class="block text-[0.75rem] font-semibold leading-tight truncate">
                                {{ replySenderLabel(entry.item.reply_to) }}
                              </span>
                              <span
                                class="mt-0.5 block text-[0.75rem] leading-[1.35] line-clamp-2 [overflow-wrap:anywhere]"
                                :class="
                                  entry.item.is_own && entry.item.kind !== 'sticker'
                                    ? 'text-bubble-out-meta'
                                    : 'text-muted-foreground'
                                "
                              >
                                {{ stripReplyFallback(entry.item.reply_to.preview) }}
                              </span>
                            </button>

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
                              class="rich-body text-[0.9375rem] md:text-[0.875rem] leading-[1.42]"
                              :class="entry.item.is_own ? 'rich-body-own' : undefined"
                              v-html="
                                renderRichMessage(
                                  entry.item.body,
                                  entry.item.formatted_body,
                                  Boolean(entry.item.reply_to),
                                )
                              "
                            />

                            <template v-else>
                              <MediaMessage
                                :item="entry.item"
                                @open-lightbox="lightboxItem = $event"
                                @video-controls="setVideoControls(entry.item.event_id, $event)"
                              />
                              <div
                                v-if="hasMediaCaption(entry.item)"
                                class="rich-body text-[0.9375rem] md:text-[0.875rem] leading-[1.42]"
                                :class="[
                                  entry.item.is_own ? 'rich-body-own' : undefined,
                                  isFramedVisual(entry.item) ? 'px-3 pt-2' : 'mt-1.5',
                                ]"
                                v-html="
                                  renderRichMessage(
                                    entry.item.body,
                                    entry.item.formatted_body,
                                    Boolean(entry.item.reply_to),
                                  )
                                "
                              />
                            </template>

                            <div
                              v-if="showInlineMeta(entry)"
                              class="flex items-center justify-end gap-1.5 text-[0.6875rem] leading-none tabular-nums"
                              :class="[
                                isStandaloneVisual(entry.item)
                                  ? 'pointer-events-none absolute bottom-2 right-2 rounded-full bg-black/65 px-2 py-1 text-white'
                                  : entry.item.kind === 'sticker'
                                    ? 'mt-1 px-1 text-muted-foreground'
                                    : entry.item.is_own && entry.item.kind !== 'redacted'
                                      ? isFramedVisual(entry.item)
                                        ? 'mt-1 px-3 pb-2 text-bubble-out-meta'
                                        : 'mt-1 text-bubble-out-meta'
                                      : isFramedVisual(entry.item)
                                        ? 'mt-1 px-3 pb-2 text-muted-foreground'
                                        : 'mt-1 text-muted-foreground',
                              ]"
                            >
                              <span v-if="entry.item.edited">edited</span>
                              <span
                                v-if="entry.item.send_state === 'queued'"
                                :title="entry.item.send_error || 'Queued until back online'"
                                class="meld-fade-in inline-flex items-center gap-0.5"
                              >
                                <HugeiconsIcon
                                  :icon="Clock01Icon"
                                  :size="11"
                                  :stroke-width="2"
                                  aria-hidden="true"
                                />
                                <span>Queued</span>
                              </span>
                              <button
                                v-else-if="
                                  entry.item.send_state === 'sending' &&
                                  entry.item.send_error &&
                                  entry.item.local_echo_id
                                "
                                type="button"
                                :title="entry.item.send_error"
                                class="meld-fade-in inline-flex items-center gap-0.5 rounded-md px-1 py-0.5 font-medium hover:bg-row-hover focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                                @click="emit('retry-send', entry.item.local_echo_id)"
                              >
                                <HugeiconsIcon
                                  :icon="RefreshIcon"
                                  :size="11"
                                  :stroke-width="2"
                                  aria-hidden="true"
                                />
                                <span>Retry now</span>
                              </button>
                              <span
                                v-else-if="entry.item.send_state === 'sending'"
                                :title="entry.item.send_error || 'Sending'"
                                class="meld-fade-in inline-flex items-center gap-0.5"
                              >
                                <HugeiconsIcon
                                  :icon="Clock01Icon"
                                  :size="11"
                                  :stroke-width="2"
                                  aria-hidden="true"
                                />
                                <span>{{ entry.item.send_error ? "Reconnecting…" : "Sending" }}</span>
                              </span>
                              <time :datetime="toIsoString(entry.item.ts)">
                                {{ formatTime(entry.item.ts) }}
                              </time>
                              <HugeiconsIcon
                                v-if="
                                  entry.item.is_own &&
                                  entry.item.kind !== 'redacted' &&
                                  isRemoteEvent(entry.item)
                                "
                                :key="readStatusMap.readEventIds.has(entry.item.event_id) ? 'read' : 'sent'"
                                class="meld-fade-in"
                                :icon="
                                  readStatusMap.readEventIds.has(entry.item.event_id)
                                    ? TickDouble02Icon
                                    : Tick02Icon
                                "
                                :size="13"
                                :stroke-width="2"
                                aria-hidden="true"
                              />
                            </div>
                          </div>
                        </ContextMenuTrigger>

                        <ContextMenuContent
                          v-if="hasAnyMenuAction(entry.item)"
                          class="w-56"
                        >
                          <div
                            v-if="canActOn(entry.item)"
                            class="flex items-center justify-between gap-0.5 px-1 py-1"
                          >
                            <ContextMenuItem
                              v-for="emoji in QUICK_REACTIONS"
                              :key="emoji"
                              :aria-label="`React with ${emoji}`"
                              class="min-h-0 h-8 w-8 justify-center p-0 text-[1rem] rounded-[8px] transition-transform duration-150 motion-safe:hover:scale-110 motion-safe:active:scale-125"
                              :class="hasReacted(entry.item, emoji) ? 'bg-accent' : undefined"
                              @select="emit('react', entry.item.event_id, emoji)"
                            >
                              {{ emoji }}
                            </ContextMenuItem>
                          </div>
                          <ContextMenuSeparator v-if="canActOn(entry.item)" />
                          <ContextMenuItem
                            v-if="canActOn(entry.item)"
                            @select="startReply(entry.item)"
                          >
                            <HugeiconsIcon
                              :icon="ArrowTurnBackwardIcon"
                              :size="16"
                              :stroke-width="1.75"
                              aria-hidden="true"
                            />
                            <span>Reply</span>
                          </ContextMenuItem>
                          <ContextMenuItem
                            v-if="threadsEnabled && canActOn(entry.item)"
                            @select="emit('open-thread', entry.item)"
                          >
                            <HugeiconsIcon
                              :icon="BubbleChatIcon"
                              :size="16"
                              :stroke-width="1.75"
                              aria-hidden="true"
                            />
                            <span>Reply in thread</span>
                          </ContextMenuItem>
                          <ContextMenuItem
                            v-if="canCopy(entry.item)"
                            @select="copyItemText(entry.item)"
                          >
                            <HugeiconsIcon
                              :icon="Copy01Icon"
                              :size="16"
                              :stroke-width="1.75"
                              aria-hidden="true"
                            />
                            <span>Copy text</span>
                          </ContextMenuItem>
                          <ContextMenuItem
                            v-if="canEdit(entry.item)"
                            @select="startEdit(entry.item)"
                          >
                            <HugeiconsIcon
                              :icon="PencilEdit01Icon"
                              :size="16"
                              :stroke-width="1.75"
                              aria-hidden="true"
                            />
                            <span>Edit</span>
                          </ContextMenuItem>
                          <ContextMenuItem
                            v-if="canDelete(entry.item)"
                            variant="destructive"
                            @select="deleteTarget = entry.item"
                          >
                            <HugeiconsIcon
                              :icon="Delete02Icon"
                              :size="16"
                              :stroke-width="1.75"
                              aria-hidden="true"
                            />
                            <span>Delete</span>
                          </ContextMenuItem>
                        </ContextMenuContent>
                      </ContextMenu>

                      <template v-if="!entry.item.is_own && hasAnyMenuAction(entry.item)">
                        <div class="md:hidden [@media(hover:none)]:inline-flex items-center shrink-0">
                          <DropdownMenu>
                            <DropdownMenuTrigger as-child>
                              <button
                                type="button"
                                aria-label="Message actions"
                                class="relative inline-flex h-9 w-9 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground before:content-[''] before:absolute before:-inset-1 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                              >
                                <HugeiconsIcon
                                  :icon="MoreHorizontalIcon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                              </button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end" class="w-56">
                              <div
                                v-if="canActOn(entry.item)"
                                class="flex items-center justify-between gap-0.5 px-1 py-1"
                              >
                                <DropdownMenuItem
                                  v-for="emoji in QUICK_REACTIONS"
                                  :key="emoji"
                                  :aria-label="`React with ${emoji}`"
                                  class="min-h-0 h-9 w-9 justify-center p-0 text-[1rem] rounded-[8px] transition-transform duration-150 motion-safe:hover:scale-110 motion-safe:active:scale-125"
                                  :class="hasReacted(entry.item, emoji) ? 'bg-accent' : undefined"
                                  @select="emit('react', entry.item.event_id, emoji)"
                                >
                                  {{ emoji }}
                                </DropdownMenuItem>
                              </div>
                              <DropdownMenuSeparator v-if="canActOn(entry.item)" />
                              <DropdownMenuItem
                                v-if="canActOn(entry.item)"
                                @select="startReply(entry.item)"
                              >
                                <HugeiconsIcon
                                  :icon="ArrowTurnBackwardIcon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Reply</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem
                                v-if="threadsEnabled && canActOn(entry.item)"
                                @select="emit('open-thread', entry.item)"
                              >
                                <HugeiconsIcon
                                  :icon="BubbleChatIcon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Reply in thread</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem
                                v-if="canCopy(entry.item)"
                                @select="copyItemText(entry.item)"
                              >
                                <HugeiconsIcon
                                  :icon="Copy01Icon"
                                  :size="16"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Copy text</span>
                              </DropdownMenuItem>
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </div>

                        <div
                          class="hidden md:flex [@media(hover:none)]:hidden items-center gap-0.5 shrink-0 pb-1 opacity-0 group-hover/msg:opacity-100 group-focus-within/msg:opacity-100 group-has-[[data-state=open]]/msg:opacity-100 transition-opacity duration-150"
                        >
                          <DropdownMenu v-if="canActOn(entry.item)">
                            <DropdownMenuTrigger as-child>
                              <button
                                type="button"
                                aria-label="Add reaction"
                                class="inline-flex h-7 w-7 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                              >
                                <HugeiconsIcon
                                  :icon="SmileIcon"
                                  :size="15"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                              </button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent
                              align="start"
                              side="top"
                              class="min-w-0 w-auto p-1 rounded-full"
                            >
                              <div class="flex items-center gap-0.5">
                                <DropdownMenuItem
                                  v-for="emoji in QUICK_REACTIONS"
                                  :key="emoji"
                                  :aria-label="`React with ${emoji}`"
                                  class="min-h-0 h-8 w-8 justify-center p-0 text-[1rem] rounded-full transition-transform duration-150 motion-safe:hover:scale-110 motion-safe:active:scale-125"
                                  :class="hasReacted(entry.item, emoji) ? 'bg-accent' : undefined"
                                  @select="emit('react', entry.item.event_id, emoji)"
                                >
                                  {{ emoji }}
                                </DropdownMenuItem>
                              </div>
                            </DropdownMenuContent>
                          </DropdownMenu>

                          <button
                            v-if="canActOn(entry.item)"
                            type="button"
                            aria-label="Reply to message"
                            class="inline-flex h-7 w-7 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                            @click="startReply(entry.item)"
                          >
                            <HugeiconsIcon
                              :icon="ArrowTurnBackwardIcon"
                              :size="15"
                              :stroke-width="1.75"
                              aria-hidden="true"
                            />
                          </button>

                          <DropdownMenu v-if="canCopy(entry.item)">
                            <DropdownMenuTrigger as-child>
                              <button
                                type="button"
                                aria-label="Message actions"
                                class="inline-flex h-7 w-7 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                              >
                                <HugeiconsIcon
                                  :icon="MoreHorizontalIcon"
                                  :size="15"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                              </button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="start" class="w-40">
                              <DropdownMenuItem @select="copyItemText(entry.item)">
                                <HugeiconsIcon
                                  :icon="Copy01Icon"
                                  :size="15"
                                  :stroke-width="1.75"
                                  aria-hidden="true"
                                />
                                <span>Copy text</span>
                              </DropdownMenuItem>
                            </DropdownMenuContent>
                          </DropdownMenu>

                          <time
                            v-if="!showInlineMeta(entry)"
                            :datetime="toIsoString(entry.item.ts)"
                            class="text-[0.6875rem] text-muted-foreground tabular-nums pl-1 select-none"
                          >
                            {{ formatTime(entry.item.ts) }}
                          </time>
                        </div>
                      </template>
                      <time
                        v-else-if="!entry.item.is_own && !showInlineMeta(entry)"
                        :datetime="toIsoString(entry.item.ts)"
                        class="hidden md:inline-block opacity-0 group-hover/msg:opacity-100 transition-opacity duration-150 text-[0.6875rem] text-muted-foreground tabular-nums px-1.5 pb-1.5 select-none shrink-0"
                      >
                        {{ formatTime(entry.item.ts) }}
                      </time>
                    </div>

                    <div
                      v-if="entry.item.reactions.length > 0"
                      class="mt-1 mb-0.5 flex flex-wrap gap-1 max-w-[82%] md:max-w-[min(68%,560px)]"
                      :class="entry.item.is_own ? 'justify-end' : 'justify-start'"
                    >
                      <button
                        v-for="reaction in entry.item.reactions"
                        :key="reaction.key"
                        type="button"
                        :aria-pressed="reaction.mine"
                        :aria-label="`Toggle ${reaction.key} reaction, ${reaction.count}`"
                        :disabled="!isRemoteEvent(entry.item)"
                        class="relative inline-flex items-center gap-1 h-7 md:h-6 px-2 rounded-full border text-[0.75rem] leading-none tabular-nums transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 before:content-[''] before:absolute before:-inset-y-2 before:inset-x-0 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                        :class="[
                          reaction.mine
                            ? 'bg-accent border-ring/50 text-foreground font-semibold'
                            : 'bg-sidebar border-border text-muted-foreground hover:bg-row-hover hover:text-foreground',
                          reactionMotion.get(`${entry.item.event_id}|${reaction.key}`) === 'pop' ? 'meld-react-pop' : undefined,
                        ]"
                        @click="emit('react', entry.item.event_id, reaction.key)"
                      >
                        <span>{{ reaction.key }}</span>
                        <span
                          class="inline-block"
                          :class="reactionMotion.get(`${entry.item.event_id}|${reaction.key}`) === 'bump' ? 'meld-react-bump' : undefined"
                        >{{ reaction.count }}</span>
                      </button>
                    </div>

                    <button
                      v-if="threadsEnabled && entry.item.thread_summary && entry.item.thread_summary.reply_count > 0"
                      type="button"
                      class="mt-1 inline-flex max-w-[78%] items-center gap-1.5 rounded-[10px] border border-border bg-sidebar px-2.5 py-1 text-[0.75rem] font-medium text-accent-text transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                      @click="emit('open-thread', entry.item)"
                    >
                      <HugeiconsIcon
                        :icon="BubbleChatIcon"
                        :size="13"
                        :stroke-width="1.8"
                        class="shrink-0"
                        aria-hidden="true"
                      />
                      <span class="shrink-0 tabular-nums">
                        {{ entry.item.thread_summary.reply_count }}
                        {{ entry.item.thread_summary.reply_count === 1 ? "reply" : "replies" }}
                      </span>
                      <span
                        v-if="entry.item.thread_summary.latest_preview"
                        class="truncate font-normal text-muted-foreground"
                      >
                        {{ entry.item.thread_summary.latest_preview }}
                      </span>
                    </button>

                    <div
                      v-if="entry.item.is_own && entry.item.send_state === 'failed'"
                      role="alert"
                      class="mt-1 flex items-center justify-end gap-2 px-1 text-[0.75rem] text-destructive"
                    >
                      <span
                        class="inline-flex items-center gap-1 font-medium"
                        :title="entry.item.send_error || 'Message could not be delivered'"
                      >
                        <HugeiconsIcon
                          :icon="AlertCircleIcon"
                          :size="13"
                          :stroke-width="1.9"
                          aria-hidden="true"
                        />
                        <span>Not delivered</span>
                      </span>
                      <button
                        v-if="entry.item.local_echo_id"
                        type="button"
                        class="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 font-medium text-foreground hover:bg-row-hover focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                        @click="emit('retry-send', entry.item.local_echo_id)"
                      >
                        <HugeiconsIcon
                          :icon="RefreshIcon"
                          :size="12"
                          :stroke-width="2"
                          aria-hidden="true"
                        />
                        <span>Retry</span>
                      </button>
                      <button
                        v-if="entry.item.local_echo_id"
                        type="button"
                        class="rounded-md px-1.5 py-0.5 text-muted-foreground hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                        @click="emit('cancel-send', entry.item.local_echo_id)"
                      >
                        Discard
                      </button>
                    </div>

                    <div
                      v-else-if="
                        entry.item.is_own &&
                        entry.item.send_state === 'queued' &&
                        syncState.state === 'running' &&
                        entry.item.local_echo_id
                      "
                      class="mt-1 flex items-center justify-end gap-2 px-1 text-[0.6875rem] text-muted-foreground"
                    >
                      <span :title="entry.item.send_error || 'Pending retry'">
                        Waiting to send
                      </span>
                      <button
                        type="button"
                        class="font-medium text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                        @click="emit('retry-send', entry.item.local_echo_id)"
                      >
                        Retry now
                      </button>
                    </div>

                    <div
                      v-else-if="
                        entry.item.is_own &&
                        readStatusMap.latestReadOwnId === entry.item.event_id
                      "
                      :title="readStatusMap.latestReaders.join(', ')"
                      class="mt-0.5 px-1 text-right text-[0.6875rem] font-medium leading-tight text-muted-foreground"
                    >
                      {{ readReceiptLabel(readStatusMap.latestReaders) }}
                    </div>
                  </div>
                  </div>
                </template>
              </div>
            </div>
          </template>
        </div>

        <Transition name="meld-pop">
          <button
            v-if="showJumpButton"
            type="button"
            aria-label="Scroll to latest messages"
            class="absolute bottom-3 right-3 md:right-6 z-10 inline-flex h-11 min-w-11 md:h-9 md:min-w-9 items-center justify-center gap-1.5 rounded-full surface-glass border border-border text-foreground shadow-float hover:bg-row-hover transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            :class="unseenWhileScrolled > 0 ? 'px-3' : 'w-11 md:w-9'"
            @click="scrollToBottom(true)"
          >
            <span
              v-if="unseenWhileScrolled > 0"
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

      <form
        class="shrink-0 border-t border-border bg-background pt-2.5 pb-[calc(0.625rem+env(safe-area-inset-bottom))] pl-[calc(0.75rem+env(safe-area-inset-left))] pr-[calc(0.75rem+env(safe-area-inset-right))] md:px-6 md:py-3"
        @submit.prevent="handleSend"
      >
        <div class="relative mx-auto w-full max-w-[820px]">
          <div
            v-if="mentionOpen"
            role="listbox"
            aria-label="Tag a member"
            class="absolute bottom-full left-0 right-0 z-20 mb-2 max-h-72 overflow-y-auto rounded-[14px] border border-border bg-popover p-1 shadow-float"
          >
            <div class="px-2 pb-1 pt-1 text-[0.75rem] font-medium text-muted-foreground">
              Tag a member
            </div>
            <button
              v-for="(member, index) in mentionCandidates"
              :key="member.id"
              type="button"
              role="option"
              :aria-selected="index === mentionIndex"
              class="flex w-full items-center gap-2.5 rounded-[9px] px-2 py-1.5 text-left transition-colors"
              :class="index === mentionIndex ? 'bg-row-hover' : ''"
              @mousedown.prevent="selectMention(member)"
              @mouseenter="mentionIndex = index"
            >
              <span
                class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-accent text-[0.75rem] font-semibold text-accent-text"
              >
                {{ member.name.trim().slice(0, 1).toUpperCase() || "?" }}
              </span>
              <span class="min-w-0 flex-1">
                <span class="block truncate text-[0.8125rem] font-medium text-foreground">{{ member.name }}</span>
                <span v-if="member.username" class="block truncate text-[0.75rem] text-muted-foreground">@{{ member.username }}</span>
              </span>
            </button>
          </div>
          <Transition name="meld-bar">
            <div
              v-if="replyTarget || editTarget"
              class="mb-2 flex items-center justify-between gap-2.5 rounded-[12px] border border-border bg-sidebar px-3 py-2"
            >
            <HugeiconsIcon
              :icon="editTarget ? PencilEdit01Icon : ArrowTurnBackwardIcon"
              :size="16"
              :stroke-width="1.75"
              class="text-accent-text shrink-0"
              aria-hidden="true"
            />
            <div class="min-w-0 flex-1 flex flex-col gap-0.5">
              <span class="text-[0.75rem] font-semibold leading-tight text-foreground truncate">
                <template v-if="editTarget">Editing message</template>
                <template v-else-if="replyTarget">
                  Replying to {{ replyTarget.is_own ? "yourself" : senderLabel(replyTarget) }}
                </template>
              </span>
              <span class="text-[0.75rem] leading-tight text-muted-foreground truncate">
                {{ previewForItem((editTarget ?? replyTarget)!) }}
              </span>
            </div>
            <button
              type="button"
              :aria-label="editTarget ? 'Cancel edit' : 'Cancel reply'"
              class="relative inline-flex h-8 w-8 md:h-6 md:w-6 shrink-0 items-center justify-center rounded-[8px] text-muted-foreground hover:bg-row-hover hover:text-foreground before:content-[''] before:absolute before:-inset-1.5 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              @click="cancelComposerMode"
            >
              <HugeiconsIcon
                :icon="Cancel01Icon"
                :size="15"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>
            </div>
          </Transition>

          <Transition name="meld-bar">
            <div
              v-if="syncState.state !== 'running'"
            role="status"
            class="mb-2 flex items-center gap-2 rounded-[10px] border border-border bg-sidebar px-3 py-1.5 text-[0.75rem] text-muted-foreground"
          >
            <HugeiconsIcon
              :icon="CloudOffIcon"
              :size="14"
              :stroke-width="1.75"
              class="shrink-0"
              aria-hidden="true"
            />
            <span class="min-w-0 truncate">
              {{
                syncState.state === "offline"
                  ? "Offline. Messages will send when you reconnect."
                  : syncState.detail || "Reconnecting. Messages stay queued."
              }}
            </span>
            </div>
          </Transition>

          <Transition name="meld-bar">
            <div
              v-if="attachmentError"
            role="alert"
            class="mb-2 flex items-center justify-between gap-2 rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] text-destructive"
          >
            <span class="min-w-0 [overflow-wrap:anywhere]">{{ attachmentError }}</span>
            <button
              type="button"
              aria-label="Dismiss attachment error"
              class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[6px] hover:bg-black/5"
              @click="attachmentError = null"
            >
              <HugeiconsIcon
                :icon="Cancel01Icon"
                :size="14"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>
            </div>
          </Transition>

          <Transition name="meld-bar">
            <div
              v-if="pendingFile"
            class="mb-2 flex items-center justify-between gap-2.5 rounded-[12px] border border-border bg-sidebar px-3 py-2"
          >
            <img
              v-if="pendingPreviewUrl && pendingMime.startsWith('image/')"
              :src="pendingPreviewUrl"
              alt=""
              width="44"
              height="44"
              class="h-11 w-11 shrink-0 rounded-[8px] object-cover border border-border"
            />
            <video
              v-else-if="pendingPreviewUrl && pendingMime.startsWith('video/')"
              :src="pendingPreviewUrl"
              width="44"
              height="44"
              muted
              playsinline
              preload="metadata"
              class="h-11 w-11 shrink-0 rounded-[8px] object-cover border border-border bg-black"
            />
            <span
              v-else
              class="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-[8px] border border-border bg-background text-muted-foreground"
            >
              <HugeiconsIcon
                :icon="pendingFileIcon()"
                :size="18"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </span>
            <div class="min-w-0 flex-1 flex flex-col gap-0.5">
              <span class="text-[0.8125rem] font-medium leading-tight text-foreground truncate">
                {{ pendingFile.name }}
              </span>
              <span class="text-[0.75rem] leading-tight text-muted-foreground tabular-nums">
                {{ sending ? "Uploading…" : formatFileSize(pendingFile.size) }}
              </span>
            </div>
            <button
              type="button"
              aria-label="Remove attachment"
              :disabled="sending"
              class="relative inline-flex h-8 w-8 md:h-6 md:w-6 shrink-0 items-center justify-center rounded-[8px] text-muted-foreground hover:bg-row-hover hover:text-foreground before:content-[''] before:absolute before:-inset-1.5 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              @click="clearPendingFile"
            >
              <HugeiconsIcon
                :icon="Cancel01Icon"
                :size="15"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>
            </div>
          </Transition>

          <input
            ref="fileInputRef"
            type="file"
            accept="image/*,video/*,audio/*,*/*"
            class="sr-only"
            tabindex="-1"
            @change="onFileInputChange"
          />

          <label for="chat-composer" class="sr-only">
            {{
              editTarget
                ? "Edit message"
                : pendingFile
                  ? "Add an optional caption"
                  : `Message ${roomTitle}`
            }}
          </label>
          <div
            v-if="composerAccountLabel"
            class="mb-1.5 flex items-center gap-1.5 px-1"
          >
            <span
              class="network-chip inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full"
              data-network="whatsapp"
              aria-hidden="true"
            >
              <HugeiconsIcon
                :icon="networkIcon('whatsapp')"
                :size="10"
                :stroke-width="1.85"
              />
            </span>
            <span class="min-w-0 truncate text-[0.6875rem] leading-none text-muted-foreground">
              Sending as {{ composerAccountLabel }}
            </span>
          </div>
          <div
            v-if="!canSendMessages"
            role="status"
            class="flex items-center justify-center gap-2 rounded-[18px] border border-border bg-sidebar px-3.5 py-2.5 text-[0.8125rem] text-muted-foreground"
          >
            <HugeiconsIcon
              :icon="AlertCircleIcon"
              :size="15"
              :stroke-width="1.75"
              class="shrink-0"
              aria-hidden="true"
            />
            <span>{{ voiceUnsupportedReason || "You cannot send messages in this chat." }}</span>
          </div>

          <div
            v-else-if="recordingState !== 'idle'"
            class="flex items-center gap-2 rounded-[22px] border border-destructive/40 bg-background px-1.5 py-1.5"
          >
            <button
              type="button"
              aria-label="Discard voice note"
              title="Discard"
              :disabled="recordingBusy"
              class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full text-destructive transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-destructive-subtle before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              @click="discardVoiceRecording"
            >
              <HugeiconsIcon
                :icon="Delete02Icon"
                :size="17"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>

            <div class="flex min-w-0 flex-1 items-center gap-2.5 px-1.5" role="status" aria-live="off">
              <span
                class="h-2.5 w-2.5 shrink-0 rounded-full"
                :class="recordingState === 'recording' ? 'bg-destructive' : 'bg-status-idle'"
                aria-hidden="true"
              />
              <span class="text-[0.875rem] font-semibold text-foreground tabular-nums">
                {{ recordingLabel }}
              </span>
              <span class="truncate text-[0.8125rem] text-muted-foreground">
                {{ recordingState === "paused" ? "Paused" : "Recording voice note" }}
              </span>
            </div>

            <button
              type="button"
              :aria-label="recordingState === 'paused' ? 'Resume recording' : 'Pause recording'"
              :title="recordingState === 'paused' ? 'Resume' : 'Pause'"
              :disabled="recordingBusy"
              class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              @click="toggleVoicePause"
            >
              <HugeiconsIcon
                :icon="recordingState === 'paused' ? Mic01Icon : PauseIcon"
                :size="17"
                :stroke-width="1.85"
                aria-hidden="true"
              />
            </button>

            <button
              type="button"
              aria-label="Send voice note"
              title="Send voice note"
              :disabled="recordingBusy || sending"
              class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:brightness-95 active:brightness-90 disabled:opacity-60 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              @click="finishVoiceRecording"
            >
              <HugeiconsIcon
                :icon="ArrowUp02Icon"
                :size="18"
                :stroke-width="2"
                aria-hidden="true"
              />
            </button>
          </div>

          <div
            v-else
            class="flex items-end gap-2 rounded-[22px] border border-input bg-background pl-1.5 pr-1.5 py-1.5 transition-colors duration-150 has-[textarea:focus-visible]:border-ring has-[textarea:focus-visible]:outline-2 has-[textarea:focus-visible]:outline-offset-2 has-[textarea:focus-visible]:outline-ring"
          >
            <button
              v-if="!editTarget"
              type="button"
              aria-label="Attach photo, video, or file"
              :disabled="sending"
              class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              @click="openFilePicker"
            >
              <HugeiconsIcon
                :icon="Attachment01Icon"
                :size="18"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>
            <textarea
              id="chat-composer"
              ref="textareaRef"
              v-model="draft"
              rows="1"
              :placeholder="
                editTarget
                  ? 'Edit message'
                  : pendingFile
                    ? 'Add a caption (optional)'
                    : 'Message'
              "
              :disabled="sending && pendingFile !== null"
              class="flex-1 min-w-0 min-h-[36px] md:min-h-[32px] max-h-[120px] resize-none bg-transparent py-[7px] md:py-[6px] text-[0.9375rem] md:text-[0.875rem] leading-[22px] md:leading-[20px] text-foreground placeholder:text-muted-foreground overflow-y-auto focus-visible:outline-none"
              :class="editTarget ? 'pl-2.5' : undefined"
              @input="resizeComposer(); handleComposerTyping(); updateMentionState()"
              @keydown="handleKeydown"
              @click="updateMentionState"
              @blur="closeMention"
              @paste="handlePaste"
            ></textarea>
            <Tooltip v-if="showMicButton">
              <TooltipTrigger as-child>
                <button
                  type="button"
                  :aria-label="voiceUnsupportedReason || 'Record voice note'"
                  :aria-disabled="voiceUnsupportedReason ? 'true' : undefined"
                  :disabled="sending || recordingBusy || Boolean(capabilitiesLoading)"
                  class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,opacity,transform] duration-150 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:opacity-50"
                  :class="
                    voiceUnsupportedReason
                      ? 'opacity-45 hover:bg-row-hover/60'
                      : 'motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground'
                  "
                  @click="beginVoiceRecording"
                >
                  <HugeiconsIcon
                    :icon="voiceUnsupportedReason ? MicOff01Icon : Mic01Icon"
                    :size="18"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                </button>
              </TooltipTrigger>
              <TooltipContent side="top">
                {{ voiceUnsupportedReason || "Record voice note" }}
              </TooltipContent>
            </Tooltip>
            <button
              v-else
              type="submit"
              :aria-label="
                editTarget
                  ? 'Save edit'
                  : pendingFile
                    ? 'Send attachment'
                    : 'Send message'
              "
              :disabled="!canSend"
              class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              :class="
                canSend
                  ? 'bg-primary text-primary-foreground hover:brightness-95 active:brightness-90'
                  : 'bg-muted text-muted-foreground'
              "
            >
              <HugeiconsIcon
                :icon="editTarget ? Tick02Icon : ArrowUp02Icon"
                :size="18"
                :stroke-width="2"
                aria-hidden="true"
              />
            </button>
          </div>
        </div>
      </form>
    </template>

    <MediaLightbox
      :item="lightboxItem"
      :gallery="lightboxGallery"
      @select="lightboxItem = $event"
      @close="lightboxItem = null"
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
            This removes the message from this chat and synced bridges where supported.
          </DialogDescription>
        </DialogHeader>

        <p
          v-if="deleteTarget"
          class="rounded-[10px] border border-border bg-sidebar px-3 py-2 text-[0.8125rem] leading-[1.4] text-muted-foreground line-clamp-3 [overflow-wrap:anywhere]"
        >
          {{ previewForItem(deleteTarget) }}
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
