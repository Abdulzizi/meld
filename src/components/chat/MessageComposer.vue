<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from "vue";
import { HugeiconsIcon, type IconSvgObject } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import ArrowTurnBackwardIcon from "@hugeicons/core-free-icons/ArrowTurnBackwardIcon";
import ArrowUp02Icon from "@hugeicons/core-free-icons/ArrowUp02Icon";
import Attachment01Icon from "@hugeicons/core-free-icons/Attachment01Icon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import CloudOffIcon from "@hugeicons/core-free-icons/CloudOffIcon";
import File01Icon from "@hugeicons/core-free-icons/File01Icon";
import Image01Icon from "@hugeicons/core-free-icons/Image01Icon";
import Mic01Icon from "@hugeicons/core-free-icons/Mic01Icon";
import PencilEdit01Icon from "@hugeicons/core-free-icons/PencilEdit01Icon";
import PlusSignIcon from "@hugeicons/core-free-icons/PlusSignIcon";
import Tick02Icon from "@hugeicons/core-free-icons/Tick02Icon";
import Video01Icon from "@hugeicons/core-free-icons/Video01Icon";
import {
  getChatMembers,
  type ChatMember,
  type MentionRange,
  type RoomSummary,
  type SyncStateEvent,
  type TimelineItem,
} from "@/lib/ipc";
import { isRemoteTimelineItem, networkIcon, senderLabel } from "@/lib/format";
import { formatFileSize, inferMimeFromFile, MAX_UPLOAD_BYTES } from "@/lib/media";
import { stripReplyFallback } from "@/lib/richtext";
import {
  buildMentionRanges,
  filterMentionCandidates,
  findMentionQuery,
  mentionToken,
  type PendingMention,
} from "@/lib/mentions";
import { getDraft, setDraft } from "@/stores/session";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";
import EmojiPickerPopover from "./EmojiPickerPopover.vue";
import VoiceRecorderBar from "./VoiceRecorderBar.vue";

const props = defineProps<{
  room: RoomSummary;
  items: TimelineItem[];
  syncState: SyncStateEvent;
  sending: boolean;
  showAccountBadge?: boolean;
}>();

const emit = defineEmits<{
  (e: "send", body: string, replyTo?: string, mentions?: MentionRange[]): void;
  (e: "send-media", file: File, caption?: string, replyTo?: string): void;
  (e: "send-voice", filePath: string, durationMs: number, replyTo?: string): void;
  (e: "edit", eventId: string, body: string): void;
  (e: "typing", roomId: string, typing: boolean): void;
  (e: "scrolled-send"): void;
}>();

const draft = ref(getDraft(props.room.room_id));
const mentionOpen = ref(false);
const mentionMembers = ref<ChatMember[]>([]);
const mentionCandidates = ref<ChatMember[]>([]);
const mentionIndex = ref(0);
const pendingMentions = ref<PendingMention[]>([]);
let mentionMembersRoomId: string | null = null;
let mentionLoading = false;

const textareaRef = ref<HTMLTextAreaElement | null>(null);
const fileInputRef = ref<HTMLInputElement | null>(null);
const voiceRecorderRef = ref<InstanceType<typeof VoiceRecorderBar> | null>(null);

const replyTarget = ref<TimelineItem | null>(null);
const editTarget = ref<TimelineItem | null>(null);
const pendingFiles = ref<
  Array<{ id: string; file: File; mime: string; previewUrl: string | null }>
>([]);
let nextPendingFileId = 1;
const attachmentError = ref<string | null>(null);
const hasSelection = ref(false);

let typingStopTimer: number | null = null;
let lastTypingSentAt = 0;
let typingActiveRoomId: string | null = null;

const roomTitle = computed(() => props.room.name || props.room.room_id);
const composerAccountLabel = computed(() =>
  props.room.network === "whatsapp" ? props.room.account_label : "",
);

const isRecording = computed(() => Boolean(voiceRecorderRef.value?.isRecording));
const recordingBusy = computed(() => Boolean(voiceRecorderRef.value?.busy));

const canSend = computed(
  () =>
    !(props.sending && pendingFiles.value.length > 0) &&
    (draft.value.trim().length > 0 || pendingFiles.value.length > 0),
);

const showMicButton = computed(
  () =>
    !isRecording.value &&
    !editTarget.value &&
    pendingFiles.value.length === 0 &&
    draft.value.trim().length === 0,
);

const canMention = computed(
  () =>
    props.room.is_dm === false &&
    !editTarget.value &&
    pendingFiles.value.length === 0,
);

function canEditItem(item: TimelineItem): boolean {
  return item.is_own && item.kind === "text" && isRemoteTimelineItem(item);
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
  const label =
    item.kind === "image"
      ? "Photo"
      : item.kind === "video"
        ? "Video"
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
  const roomId = props.room.room_id;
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

function updateSelection(): void {
  const el = textareaRef.value;
  if (!el) {
    hasSelection.value = false;
    return;
  }
  hasSelection.value = (el.selectionEnd ?? 0) > (el.selectionStart ?? 0);
}

function closeMention(): void {
  mentionOpen.value = false;
  mentionCandidates.value = [];
  mentionIndex.value = 0;
}

function onTextareaBlur(): void {
  closeMention();
  hasSelection.value = false;
}

async function loadMentionMembers(): Promise<void> {
  const roomId = props.room.room_id;
  if (
    !roomId ||
    mentionLoading ||
    props.room.is_dm !== false ||
    mentionMembersRoomId === roomId
  ) {
    return;
  }
  mentionLoading = true;
  try {
    const members = await getChatMembers(roomId);
    if (props.room.room_id !== roomId) {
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
  if (mentionMembersRoomId !== props.room.room_id) {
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
  draft.value = `${draft.value.slice(0, start)}${token} ${draft.value.slice(caret)}`;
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
  for (const item of pendingFiles.value) {
    if (item.previewUrl) {
      URL.revokeObjectURL(item.previewUrl);
    }
  }
  pendingFiles.value = [];
  attachmentError.value = null;
  if (fileInputRef.value) {
    fileInputRef.value.value = "";
  }
}

function removePendingFile(id: string): void {
  const idx = pendingFiles.value.findIndex((item) => item.id === id);
  if (idx === -1) {
    return;
  }
  const [removed] = pendingFiles.value.splice(idx, 1);
  if (removed?.previewUrl) {
    URL.revokeObjectURL(removed.previewUrl);
  }
  if (pendingFiles.value.length === 0 && fileInputRef.value) {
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
    attachmentError.value = "File exceeds the 64 MB limit.";
    return;
  }
  if (editTarget.value !== null) {
    editTarget.value = null;
    draft.value = "";
  }
  const mime = inferMimeFromFile(file);
  const previewUrl =
    mime.startsWith("image/") || mime.startsWith("video/")
      ? URL.createObjectURL(file)
      : null;
  pendingFiles.value.push({
    id: `att-${nextPendingFileId++}`,
    file,
    mime,
    previewUrl,
  });
  focusComposer();
}

function openFilePicker(): void {
  if (props.sending) {
    return;
  }
  fileInputRef.value?.click();
}

function onFileInputChange(event: Event): void {
  const input = event.target as HTMLInputElement;
  const files = input.files ? Array.from(input.files) : [];
  for (const file of files) {
    stageFile(file);
  }
  if (fileInputRef.value) {
    fileInputRef.value.value = "";
  }
}

function handlePaste(event: ClipboardEvent): void {
  if (props.sending || editTarget.value) {
    return;
  }
  const items = event.clipboardData?.items;
  if (!items) {
    return;
  }
  let staged = false;
  for (const item of Array.from(items)) {
    if (item.kind === "file") {
      const file = item.getAsFile();
      if (file) {
        if (!staged) {
          event.preventDefault();
          staged = true;
        }
        stageFile(file);
      }
    }
  }
}

function pendingFileIcon(mime: string): IconSvgObject {
  if (mime.startsWith("image/")) {
    return Image01Icon;
  }
  if (mime.startsWith("video/")) {
    return Video01Icon;
  }
  if (mime.startsWith("audio/")) {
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

function clearIfTargetDeleted(eventId: string): void {
  if (replyTarget.value?.event_id === eventId) {
    replyTarget.value = null;
  }
  if (editTarget.value?.event_id === eventId) {
    cancelComposerMode();
  }
}

function insertEmoji(emoji: string): void {
  const el = textareaRef.value;
  if (!el) {
    draft.value += emoji;
    focusComposer();
    return;
  }
  const start = el.selectionStart ?? draft.value.length;
  const end = el.selectionEnd ?? start;
  draft.value = `${draft.value.slice(0, start)}${emoji}${draft.value.slice(end)}`;
  const nextCaret = start + emoji.length;
  void nextTick(() => {
    el.focus();
    el.setSelectionRange(nextCaret, nextCaret);
    resizeComposer();
    handleComposerTyping();
  });
}

function handleVoiceSend(filePath: string, durationMs: number): void {
  const replyId = replyTarget.value?.event_id;
  replyTarget.value = null;
  emit("scrolled-send");
  emit("send-voice", filePath, durationMs, replyId);
}

function handleSend(): void {
  if (pendingFiles.value.length > 0) {
    if (props.sending) {
      return;
    }
    const queue = pendingFiles.value.map((item) => item.file);
    const caption = draft.value.trim() ? draft.value : undefined;
    const replyId = replyTarget.value?.event_id;
    clearPendingFile();
    closeMention();
    pendingMentions.value = [];
    replyTarget.value = null;
    draft.value = "";
    resetComposerHeight();
    hasSelection.value = false;
    emit("scrolled-send");
    queue.forEach((file, idx) => {
      emit(
        "send-media",
        file,
        idx === 0 ? caption : undefined,
        idx === 0 ? replyId : undefined,
      );
    });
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
    hasSelection.value = false;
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
  hasSelection.value = false;
  emit("scrolled-send");
  emit("send", value, replyId, mentions.length > 0 ? mentions : undefined);
}

function wrapSelection(marker: string): void {
  const el = textareaRef.value;
  if (!el) {
    return;
  }
  const start = el.selectionStart ?? draft.value.length;
  const end = el.selectionEnd ?? start;
  const value = draft.value;
  const selected = value.slice(start, end);
  const m = marker.length;
  let nextStart: number;
  let nextEnd: number;

  if (
    start >= m &&
    value.slice(start - m, start) === marker &&
    value.slice(end, end + m) === marker
  ) {
    draft.value = `${value.slice(0, start - m)}${selected}${value.slice(end + m)}`;
    nextStart = start - m;
    nextEnd = nextStart + selected.length;
  } else if (
    selected.length >= 2 * m &&
    selected.startsWith(marker) &&
    selected.endsWith(marker)
  ) {
    const inner = selected.slice(m, selected.length - m);
    draft.value = `${value.slice(0, start)}${inner}${value.slice(end)}`;
    nextStart = start;
    nextEnd = start + inner.length;
  } else {
    draft.value = `${value.slice(0, start)}${marker}${selected}${marker}${value.slice(end)}`;
    nextStart = start + m;
    nextEnd = nextStart + selected.length;
  }

  void nextTick(() => {
    el.focus();
    el.setSelectionRange(nextStart, nextEnd);
    hasSelection.value = nextEnd > nextStart;
  });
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
  if ((event.metaKey || event.ctrlKey) && !event.altKey && !event.isComposing) {
    const lower = event.key.toLowerCase();
    if (!event.shiftKey && lower === "b") {
      event.preventDefault();
      wrapSelection("*");
      return;
    }
    if (!event.shiftKey && lower === "i") {
      event.preventDefault();
      wrapSelection("_");
      return;
    }
    if (!event.shiftKey && lower === "e") {
      event.preventDefault();
      wrapSelection("`");
      return;
    }
    if (event.shiftKey && lower === "x") {
      event.preventDefault();
      wrapSelection("~");
      return;
    }
  }
  if (
    event.key === "ArrowUp" &&
    !event.metaKey &&
    !event.ctrlKey &&
    !event.altKey &&
    !event.shiftKey &&
    !draft.value &&
    !replyTarget.value &&
    !editTarget.value &&
    pendingFiles.value.length === 0
  ) {
    for (let i = props.items.length - 1; i >= 0; i -= 1) {
      const candidate = props.items[i];
      if (candidate && canEditItem(candidate)) {
        event.preventDefault();
        startEdit(candidate);
        return;
      }
    }
  }
  if (
    event.key === "Escape" &&
    (replyTarget.value || editTarget.value || pendingFiles.value.length > 0)
  ) {
    event.preventDefault();
    if (pendingFiles.value.length > 0) {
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

watch(
  () => props.room.room_id,
  (roomId) => {
    replyTarget.value = null;
    clearTypingNotice();
    clearPendingFile();
    closeMention();
    pendingMentions.value = [];
    mentionMembers.value = [];
    mentionMembersRoomId = null;
    hasSelection.value = false;
    void voiceRecorderRef.value?.discard();
    if (editTarget.value !== null) {
      editTarget.value = null;
      draft.value = "";
    }
    draft.value = roomId ? getDraft(roomId) : "";
    void nextTick(() => {
      if (draft.value.length > 0) {
        resizeComposer();
      } else {
        resetComposerHeight();
      }
    });
  },
);

watch(draft, (value) => {
  const roomId = props.room.room_id;
  if (roomId && !editTarget.value) {
    setDraft(roomId, value);
  }
});

onUnmounted(() => {
  clearTypingNotice();
  clearPendingFile();
});

defineExpose({
  startReply,
  startEdit,
  stageFile,
  clearIfTargetDeleted,
});
</script>

<template>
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
                : syncState.state === "degraded"
                  ? syncState.detail || "One account is reconnecting."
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
          <span class="inline-flex min-w-0 items-center gap-1.5 [overflow-wrap:anywhere]">
            <HugeiconsIcon
              :icon="AlertCircleIcon"
              :size="15"
              :stroke-width="1.75"
              class="shrink-0"
              aria-hidden="true"
            />
            <span>{{ attachmentError }}</span>
          </span>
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
        <div v-if="pendingFiles.length > 0" class="mb-2 flex flex-col gap-1.5">
          <div class="flex flex-wrap items-center gap-2">
            <div
              v-for="item in pendingFiles"
              :key="item.id"
              class="flex min-w-0 max-w-[260px] items-center gap-2 rounded-[12px] border border-border bg-sidebar px-2.5 py-1.5"
            >
              <img
                v-if="item.previewUrl && item.mime.startsWith('image/')"
                :src="item.previewUrl"
                alt=""
                width="36"
                height="36"
                class="h-9 w-9 shrink-0 rounded-[7px] object-cover border border-border"
              />
              <video
                v-else-if="item.previewUrl && item.mime.startsWith('video/')"
                :src="item.previewUrl"
                width="36"
                height="36"
                muted
                playsinline
                preload="metadata"
                class="h-9 w-9 shrink-0 rounded-[7px] object-cover border border-border bg-black"
              />
              <span
                v-else
                class="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-[7px] border border-border bg-background text-muted-foreground"
              >
                <HugeiconsIcon
                  :icon="pendingFileIcon(item.mime)"
                  :size="16"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </span>
              <div class="min-w-0 flex-1 flex flex-col gap-0.5">
                <span class="text-[0.8125rem] font-medium leading-tight text-foreground truncate">
                  {{ item.file.name }}
                </span>
                <span class="text-[0.75rem] leading-tight text-muted-foreground tabular-nums">
                  {{ sending ? "Uploading…" : formatFileSize(item.file.size) }}
                </span>
              </div>
              <button
                type="button"
                :aria-label="`Remove ${item.file.name}`"
                :disabled="sending"
                class="relative inline-flex h-7 w-7 md:h-6 md:w-6 shrink-0 items-center justify-center rounded-[7px] text-muted-foreground hover:bg-row-hover hover:text-foreground before:content-[''] before:absolute before:-inset-1.5 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                @click="removePendingFile(item.id)"
              >
                <HugeiconsIcon
                  :icon="Cancel01Icon"
                  :size="14"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </button>
            </div>

            <button
              type="button"
              :disabled="sending"
              class="inline-flex h-9 items-center gap-1 rounded-[12px] border border-dashed border-border px-2.5 text-[0.75rem] font-medium text-muted-foreground hover:bg-row-hover hover:text-foreground disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              @click="openFilePicker"
            >
              <HugeiconsIcon
                :icon="PlusSignIcon"
                :size="14"
                :stroke-width="2"
                aria-hidden="true"
              />
              <span>Add</span>
            </button>
          </div>
          <p
            v-if="pendingFiles.length > 1"
            class="px-1 text-[0.6875rem] leading-tight text-muted-foreground"
          >
            Caption applies to the first file
          </p>
        </div>
      </Transition>

      <input
        ref="fileInputRef"
        type="file"
        multiple
        accept="image/*,video/*,audio/*,*/*"
        class="sr-only"
        tabindex="-1"
        @change="onFileInputChange"
      />

      <label for="chat-composer" class="sr-only">
        {{
          editTarget
            ? "Edit message"
            : pendingFiles.length > 0
              ? "Add an optional caption"
              : `Message ${roomTitle}`
        }}
      </label>

      <div
        v-if="showAccountBadge && composerAccountLabel"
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

      <VoiceRecorderBar
        ref="voiceRecorderRef"
        :room-id="room.room_id"
        :sending="sending"
        @send-voice="handleVoiceSend"
        @error="attachmentError = $event"
      />

      <div class="relative">
        <Transition name="meld-pop">
          <div
            v-if="hasSelection && !isRecording && !mentionOpen"
            role="toolbar"
            aria-label="Text formatting"
            class="absolute bottom-full left-2 z-20 mb-2 inline-flex items-center gap-0.5 rounded-full border border-border bg-popover p-1 shadow-float"
          >
            <Tooltip>
              <TooltipTrigger as-child>
                <button
                  type="button"
                  aria-label="Bold"
                  class="inline-flex h-7 w-7 items-center justify-center rounded-full text-[0.75rem] font-bold text-foreground hover:bg-row-hover"
                  @mousedown.prevent="wrapSelection('*')"
                >
                  B
                </button>
              </TooltipTrigger>
              <TooltipContent side="top">Bold (Cmd+B)</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger as-child>
                <button
                  type="button"
                  aria-label="Italic"
                  class="inline-flex h-7 w-7 items-center justify-center rounded-full text-[0.75rem] italic font-medium text-foreground hover:bg-row-hover"
                  @mousedown.prevent="wrapSelection('_')"
                >
                  I
                </button>
              </TooltipTrigger>
              <TooltipContent side="top">Italic (Cmd+I)</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger as-child>
                <button
                  type="button"
                  aria-label="Strikethrough"
                  class="inline-flex h-7 w-7 items-center justify-center rounded-full text-[0.75rem] line-through font-medium text-foreground hover:bg-row-hover"
                  @mousedown.prevent="wrapSelection('~')"
                >
                  S
                </button>
              </TooltipTrigger>
              <TooltipContent side="top">Strikethrough (Cmd+Shift+X)</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger as-child>
                <button
                  type="button"
                  aria-label="Inline code"
                  class="inline-flex h-7 w-7 items-center justify-center rounded-full font-mono text-[0.6875rem] font-medium text-foreground hover:bg-row-hover"
                  @mousedown.prevent="wrapSelection('`')"
                >
                  &lt;&gt;
                </button>
              </TooltipTrigger>
              <TooltipContent side="top">Inline code (Cmd+E)</TooltipContent>
            </Tooltip>
          </div>
        </Transition>

        <div
          v-show="!isRecording"
          class="flex items-end gap-1.5 rounded-[22px] border border-input bg-background pl-1.5 pr-1.5 py-1.5 transition-colors duration-150 has-[textarea:focus-visible]:border-ring has-[textarea:focus-visible]:outline-2 has-[textarea:focus-visible]:outline-offset-2 has-[textarea:focus-visible]:outline-ring"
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
              : pendingFiles.length > 0
                ? 'Add a caption (optional)'
                : 'Message'
          "
          :disabled="sending && pendingFiles.length > 0"
          class="flex-1 min-w-0 min-h-[36px] md:min-h-[32px] max-h-[120px] resize-none bg-transparent py-[7px] md:py-[6px] text-[0.9375rem] md:text-[0.875rem] leading-[22px] md:leading-[20px] text-foreground placeholder:text-muted-foreground overflow-y-auto focus-visible:outline-none"
          :class="editTarget ? 'pl-2.5' : undefined"
          @input="resizeComposer(); handleComposerTyping(); updateMentionState()"
          @keydown="handleKeydown"
          @keyup="updateSelection"
          @mouseup="updateSelection"
          @select="updateSelection"
          @click="updateMentionState"
          @blur="onTextareaBlur"
          @paste="handlePaste"
        ></textarea>

        <EmojiPickerPopover
          :disabled="sending && pendingFiles.length > 0"
          @select="insertEmoji"
        />

        <Tooltip v-if="showMicButton">
          <TooltipTrigger as-child>
            <button
              type="button"
              aria-label="Record voice note"
              :disabled="sending || recordingBusy"
              class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,opacity,transform] duration-150 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:opacity-50 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground"
              @click="voiceRecorderRef?.begin()"
            >
              <HugeiconsIcon
                :icon="Mic01Icon"
                :size="18"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>
          </TooltipTrigger>
          <TooltipContent side="top">
            Record voice note
          </TooltipContent>
        </Tooltip>
        <button
          v-else
          type="submit"
          :aria-label="
            editTarget
              ? 'Save edit'
              : pendingFiles.length > 0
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
    </div>
  </form>
</template>
