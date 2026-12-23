<script setup lang="ts">
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import ArrowTurnBackwardIcon from "@hugeicons/core-free-icons/ArrowTurnBackwardIcon";
import ArrowTurnForwardIcon from "@hugeicons/core-free-icons/ArrowTurnForwardIcon";
import Clock01Icon from "@hugeicons/core-free-icons/Clock01Icon";
import Copy01Icon from "@hugeicons/core-free-icons/Copy01Icon";
import Delete02Icon from "@hugeicons/core-free-icons/Delete02Icon";
import MoreHorizontalIcon from "@hugeicons/core-free-icons/MoreHorizontalIcon";
import PencilEdit01Icon from "@hugeicons/core-free-icons/PencilEdit01Icon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import SmileIcon from "@hugeicons/core-free-icons/SmileIcon";
import Tick02Icon from "@hugeicons/core-free-icons/Tick02Icon";
import TickDouble02Icon from "@hugeicons/core-free-icons/TickDouble02Icon";
import type { ReplyTo, TimelineItem } from "@/lib/ipc";
import {
  formatTime,
  isRemoteTimelineItem,
  parseNoticePresentation,
  senderLabel,
  toEpochMs,
} from "@/lib/format";
import { copyImageToClipboard } from "@/lib/media";
import { highlightRichHtml, renderRichMessage, stripReplyFallback } from "@/lib/richtext";
import { showToast } from "@/lib/toast";
import MediaMessage from "../MediaMessage.vue";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "../ui/context-menu";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

export interface GroupedTimelineEntry {
  item: TimelineItem;
  showDate: boolean;
  dateLabel: string;
  isFirst: boolean;
  isLast: boolean;
}

const QUICK_REACTIONS = ["👍", "❤️", "😂", "😮", "😢", "🙏"] as const;

const props = defineProps<{
  entry: GroupedTimelineEntry;
  isDm: boolean;
  unreadDivider: boolean;
  flashed: boolean;
  fresh: boolean;
  searchQuery: string;
  activeVideoControls: boolean;
  readEventIds: Set<string>;
  latestReadOwnId: string | null;
  latestReaders: string[];
  reactionMotion: Map<string, "pop" | "bump">;
}>();

const emit = defineEmits<{
  (e: "react", eventId: string, key: string): void;
  (e: "reply", item: TimelineItem): void;
  (e: "forward", item: TimelineItem): void;
  (e: "edit", item: TimelineItem): void;
  (e: "delete", item: TimelineItem): void;
  (e: "retry-send", localEchoId: string): void;
  (e: "cancel-send", localEchoId: string): void;
  (e: "jump-to-event", eventId: string): void;
  (e: "open-lightbox", item: TimelineItem): void;
  (e: "video-controls", eventId: string, active: boolean): void;
}>();

function isRemoteEvent(item: TimelineItem): boolean {
  return isRemoteTimelineItem(item);
}

function canActOn(item: TimelineItem): boolean {
  return item.kind !== "redacted" && isRemoteEvent(item);
}

function canCopy(item: TimelineItem): boolean {
  if (item.kind === "redacted" || item.kind === "sticker") {
    return false;
  }
  return Boolean(item.body && item.body.trim().length > 0);
}

function canCopyImage(item: TimelineItem): boolean {
  return item.kind === "image" && Boolean(item.media?.source);
}

function canEdit(item: TimelineItem): boolean {
  return item.is_own && item.kind === "text" && isRemoteEvent(item);
}

function canDelete(item: TimelineItem): boolean {
  return item.is_own && item.kind !== "redacted" && isRemoteEvent(item);
}

function canForward(item: TimelineItem): boolean {
  return (
    item.kind !== "redacted" &&
    item.kind !== "notice" &&
    item.kind !== "sticker" &&
    isRemoteTimelineItem(item)
  );
}

function hasAnyMenuAction(item: TimelineItem): boolean {
  return canActOn(item) || canForward(item) || canCopy(item) || canCopyImage(item);
}

function hasMoreMenuAction(item: TimelineItem): boolean {
  return canForward(item) || canCopy(item) || canCopyImage(item) || canEdit(item) || canDelete(item);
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

function isFramedVisual(item: TimelineItem): boolean {
  return (item.kind === "image" || item.kind === "video") && Boolean(item.media);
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

function isStandaloneVisual(item: TimelineItem): boolean {
  return isFramedVisual(item) && !hasMediaCaption(item) && !item.reply_to;
}

function showInlineMeta(): boolean {
  if (isStandaloneVisual(props.entry.item) && props.activeVideoControls) {
    return false;
  }
  return (
    props.entry.isLast ||
    props.entry.item.edited ||
    props.entry.item.send_state === "sending" ||
    props.entry.item.send_state === "failed"
  );
}

function bubbleRadiusClass(): string {
  const { isFirst, isLast, item } = props.entry;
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

function toIsoString(ts: number): string | undefined {
  const date = new Date(toEpochMs(ts));
  if (Number.isNaN(date.getTime())) {
    return undefined;
  }
  return date.toISOString();
}

function readReceiptLabel(readers: string[]): string {
  if (props.isDm || readers.length <= 1) {
    return props.isDm || readers.length === 0 ? "Read" : `Read by ${readers[0]}`;
  }
  return `Read by ${readers.length}`;
}

function formatMessageHtml(body: string | undefined, hasReply: boolean): string {
  const html = renderRichMessage(body, hasReply);
  return props.searchQuery ? highlightRichHtml(html, props.searchQuery) : html;
}

function copyItemImage(item: TimelineItem): void {
  const media = item.media;
  if (!media?.source) {
    return;
  }
  void copyImageToClipboard(media.source, media.mime)
    .then(() => showToast("Image copied"))
    .catch(() => showToast("Could not copy image"));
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

function onBubbleDblClick(event: MouseEvent): void {
  if (!canActOn(props.entry.item)) {
    return;
  }
  const target = event.target as Element | null;
  if (target?.closest("a, button, input, textarea, video, audio, [role='slider']")) {
    return;
  }
  window.getSelection?.()?.removeAllRanges();
  emit("reply", props.entry.item);
}
</script>

<template>
  <div>
    <div v-if="entry.showDate" class="my-4 first:mt-1 flex justify-center">
      <span
        class="px-2 py-0.5 text-[0.75rem] font-medium leading-none tracking-[-0.005em] text-muted-foreground tabular-nums select-none"
      >
        {{ entry.dateLabel }}
      </span>
    </div>

    <div
      v-if="unreadDivider"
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
        noticeSurfaceClass(parseNoticePresentation(entry.item.body).tone),
        flashed ? 'reply-flash' : undefined,
      ]"
    >
      <HugeiconsIcon
        v-if="parseNoticePresentation(entry.item.body).icon"
        :icon="parseNoticePresentation(entry.item.body).icon!"
        :size="15"
        :stroke-width="1.8"
        class="mt-0.5 shrink-0"
        aria-hidden="true"
      />
      <div
        class="rich-body min-w-0"
        v-html="formatMessageHtml(parseNoticePresentation(entry.item.body).text, false)"
      />
    </div>

    <div
      v-else
      :data-event-id="entry.item.event_id"
      class="flex flex-col"
      :class="[
        entry.item.is_own ? 'items-end' : 'items-start',
        fresh ? 'meld-msg-settle' : undefined,
        entry.showDate
          ? 'mt-0'
          : entry.isFirst
            ? 'mt-[10px]'
            : 'mt-[2px]',
      ]"
    >
      <span
        v-if="!entry.item.is_own && !isDm && entry.isFirst"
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
                  @select="emit('reply', entry.item)"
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
                  v-if="canForward(entry.item)"
                  @select="emit('forward', entry.item)"
                >
                  <HugeiconsIcon
                    :icon="ArrowTurnForwardIcon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Forward</span>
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
                  v-if="canCopyImage(entry.item)"
                  @select="copyItemImage(entry.item)"
                >
                  <HugeiconsIcon
                    :icon="Copy01Icon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Copy image</span>
                </DropdownMenuItem>
                <DropdownMenuItem
                  v-if="canEdit(entry.item)"
                  @select="emit('edit', entry.item)"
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
                  @select="emit('delete', entry.item)"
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
              v-if="!showInlineMeta()"
              :datetime="toIsoString(entry.item.ts)"
              class="text-[0.6875rem] text-muted-foreground tabular-nums pr-1 select-none"
            >
              {{ formatTime(entry.item.ts) }}
            </time>

            <DropdownMenu v-if="hasMoreMenuAction(entry.item)">
              <Tooltip>
                <TooltipTrigger as-child>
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
                </TooltipTrigger>
                <TooltipContent side="top">More actions</TooltipContent>
              </Tooltip>
              <DropdownMenuContent align="end" class="w-44">
                <DropdownMenuItem
                  v-if="canForward(entry.item)"
                  @select="emit('forward', entry.item)"
                >
                  <HugeiconsIcon
                    :icon="ArrowTurnForwardIcon"
                    :size="15"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Forward</span>
                </DropdownMenuItem>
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
                  v-if="canCopyImage(entry.item)"
                  @select="copyItemImage(entry.item)"
                >
                  <HugeiconsIcon
                    :icon="Copy01Icon"
                    :size="15"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Copy image</span>
                </DropdownMenuItem>
                <DropdownMenuItem
                  v-if="canEdit(entry.item)"
                  @select="emit('edit', entry.item)"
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
                  @select="emit('delete', entry.item)"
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

            <Tooltip v-if="canActOn(entry.item)">
              <TooltipTrigger as-child>
                <button
                  type="button"
                  aria-label="Reply to message"
                  class="inline-flex h-7 w-7 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                  @click="emit('reply', entry.item)"
                >
                  <HugeiconsIcon
                    :icon="ArrowTurnBackwardIcon"
                    :size="15"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                </button>
              </TooltipTrigger>
              <TooltipContent side="top">Reply</TooltipContent>
            </Tooltip>

            <DropdownMenu v-if="canActOn(entry.item)">
              <Tooltip>
                <TooltipTrigger as-child>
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
                </TooltipTrigger>
                <TooltipContent side="top">Add reaction</TooltipContent>
              </Tooltip>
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
          v-else-if="entry.item.is_own && !showInlineMeta()"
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
                bubbleRadiusClass(),
                bubbleSurfaceClass(entry.item),
                flashed ? 'reply-flash' : undefined,
              ]"
              :title="!showInlineMeta() ? formatTime(entry.item.ts) : undefined"
              @dblclick="onBubbleDblClick"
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
                @click="emit('jump-to-event', entry.item.reply_to.event_id)"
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
                v-html="formatMessageHtml(entry.item.body, Boolean(entry.item.reply_to))"
              />

              <template v-else>
                <MediaMessage
                  :item="entry.item"
                  @open-lightbox="emit('open-lightbox', $event)"
                  @video-controls="emit('video-controls', entry.item.event_id, $event)"
                />
                <div
                  v-if="hasMediaCaption(entry.item)"
                  class="rich-body text-[0.9375rem] md:text-[0.875rem] leading-[1.42]"
                  :class="[
                    entry.item.is_own ? 'rich-body-own' : undefined,
                    isFramedVisual(entry.item) ? 'px-3 pt-2' : 'mt-1.5',
                  ]"
                  v-html="formatMessageHtml(entry.item.body, Boolean(entry.item.reply_to))"
                />
              </template>

              <div
                v-if="showInlineMeta()"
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
                <button
                  v-if="
                    entry.item.send_state === 'sending' &&
                    entry.item.send_error &&
                    entry.item.local_echo_id
                  "
                  type="button"
                  :title="entry.item.send_error"
                  class="meld-fade-in pointer-events-auto inline-flex items-center gap-0.5 rounded-md px-1 py-0.5 font-medium focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                  :class="isStandaloneVisual(entry.item) ? 'hover:bg-white/20' : 'hover:bg-primary-foreground/20'"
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
                  :key="readEventIds.has(entry.item.event_id) ? 'read' : 'sent'"
                  class="meld-fade-in"
                  :icon="
                    readEventIds.has(entry.item.event_id)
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
              @select="emit('reply', entry.item)"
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
              v-if="canForward(entry.item)"
              @select="emit('forward', entry.item)"
            >
              <HugeiconsIcon
                :icon="ArrowTurnForwardIcon"
                :size="16"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <span>Forward</span>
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
              v-if="canCopyImage(entry.item)"
              @select="copyItemImage(entry.item)"
            >
              <HugeiconsIcon
                :icon="Copy01Icon"
                :size="16"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <span>Copy image</span>
            </ContextMenuItem>
            <ContextMenuItem
              v-if="canEdit(entry.item)"
              @select="emit('edit', entry.item)"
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
              @select="emit('delete', entry.item)"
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
                  @select="emit('reply', entry.item)"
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
                  v-if="canForward(entry.item)"
                  @select="emit('forward', entry.item)"
                >
                  <HugeiconsIcon
                    :icon="ArrowTurnForwardIcon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Forward</span>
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
                  v-if="canCopyImage(entry.item)"
                  @select="copyItemImage(entry.item)"
                >
                  <HugeiconsIcon
                    :icon="Copy01Icon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Copy image</span>
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>

          <div
            class="hidden md:flex [@media(hover:none)]:hidden items-center gap-0.5 shrink-0 pb-1 opacity-0 group-hover/msg:opacity-100 group-focus-within/msg:opacity-100 group-has-[[data-state=open]]/msg:opacity-100 transition-opacity duration-150"
          >
            <DropdownMenu v-if="canActOn(entry.item)">
              <Tooltip>
                <TooltipTrigger as-child>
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
                </TooltipTrigger>
                <TooltipContent side="top">Add reaction</TooltipContent>
              </Tooltip>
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

            <Tooltip v-if="canActOn(entry.item)">
              <TooltipTrigger as-child>
                <button
                  type="button"
                  aria-label="Reply to message"
                  class="inline-flex h-7 w-7 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                  @click="emit('reply', entry.item)"
                >
                  <HugeiconsIcon
                    :icon="ArrowTurnBackwardIcon"
                    :size="15"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                </button>
              </TooltipTrigger>
              <TooltipContent side="top">Reply</TooltipContent>
            </Tooltip>

            <DropdownMenu v-if="hasMoreMenuAction(entry.item)">
              <Tooltip>
                <TooltipTrigger as-child>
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
                </TooltipTrigger>
                <TooltipContent side="top">More actions</TooltipContent>
              </Tooltip>
              <DropdownMenuContent align="start" class="w-40">
                <DropdownMenuItem
                  v-if="canForward(entry.item)"
                  @select="emit('forward', entry.item)"
                >
                  <HugeiconsIcon
                    :icon="ArrowTurnForwardIcon"
                    :size="15"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Forward</span>
                </DropdownMenuItem>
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
                  v-if="canCopyImage(entry.item)"
                  @select="copyItemImage(entry.item)"
                >
                  <HugeiconsIcon
                    :icon="Copy01Icon"
                    :size="15"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Copy image</span>
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>

            <time
              v-if="!showInlineMeta()"
              :datetime="toIsoString(entry.item.ts)"
              class="text-[0.6875rem] text-muted-foreground tabular-nums pl-1 select-none"
            >
              {{ formatTime(entry.item.ts) }}
            </time>
          </div>
        </template>
        <time
          v-else-if="!entry.item.is_own && !showInlineMeta()"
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
        v-else-if="entry.item.is_own && latestReadOwnId === entry.item.event_id"
        :title="latestReaders.join(', ')"
        class="mt-0.5 px-1 text-right text-[0.6875rem] font-medium leading-tight text-muted-foreground"
      >
        {{ readReceiptLabel(latestReaders) }}
      </div>
    </div>
  </div>
</template>
