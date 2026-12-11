<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import ArrowUp02Icon from "@hugeicons/core-free-icons/ArrowUp02Icon";
import BubbleChatIcon from "@hugeicons/core-free-icons/BubbleChatIcon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import Delete02Icon from "@hugeicons/core-free-icons/Delete02Icon";
import MediaLightbox from "@/components/MediaLightbox.vue";
import MediaMessage from "@/components/MediaMessage.vue";
import { Button } from "@/components/ui/button";
import {
  formatTime,
  parseNoticePresentation,
  senderLabel,
  toEpochMs,
} from "@/lib/format";
import type { RoomCapabilities, TimelineItem } from "@/lib/ipc";
import { renderRichMessage } from "@/lib/richtext";

const props = defineProps<{
  rootItem: TimelineItem | null;
  items: TimelineItem[];
  capabilities?: RoomCapabilities | null;
  loading: boolean;
  paginating: boolean;
  reachedStart: boolean;
  sending: boolean;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "send", body: string): void;
  (e: "load-older"): void;
}>();

const draft = ref("");
const scroller = ref<HTMLElement | null>(null);
const textareaRef = ref<HTMLTextAreaElement | null>(null);
const lightboxItem = ref<TimelineItem | null>(null);

const canSendMessages = computed(
  () => props.capabilities?.can_send_messages ?? true,
);

const replyItems = computed(() => {
  if (!props.rootItem) {
    return [];
  }
  return props.items.filter((it) => it.event_id !== props.rootItem?.event_id);
});

const replyCountLabel = computed(() => {
  const n = replyItems.value.length;
  if (n === 0) {
    return "No replies yet";
  }
  return `${n} ${n === 1 ? "reply" : "replies"}`;
});

const canSend = computed(
  () => canSendMessages.value && !props.sending && draft.value.trim().length > 0,
);

function toIsoString(ts: number): string | undefined {
  const date = new Date(toEpochMs(ts));
  return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
}

function hasMediaCaption(item: TimelineItem): boolean {
  if (
    item.kind === "text" ||
    item.kind === "notice" ||
    item.kind === "redacted" ||
    item.kind === "sticker"
  ) {
    return false;
  }
  const body = item.body?.trim();
  if (!body) {
    return false;
  }
  const fname = item.media?.filename?.trim();
  return !fname || fname !== body;
}

function resizeComposer(): void {
  const el = textareaRef.value;
  if (!el) {
    return;
  }
  el.style.height = "auto";
  el.style.height = `${Math.min(el.scrollHeight, 110)}px`;
}

function scrollToBottom(): void {
  const el = scroller.value;
  if (el) {
    el.scrollTop = el.scrollHeight;
  }
}

function handleSend(): void {
  const trimmed = draft.value.trim();
  if (!trimmed || !canSend.value) {
    return;
  }
  const body = draft.value;
  draft.value = "";
  if (textareaRef.value) {
    textareaRef.value.style.height = "";
  }
  emit("send", body);
  void nextTick(scrollToBottom);
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === "Escape") {
    event.preventDefault();
    emit("close");
    return;
  }
  if (event.key === "Enter" && !event.shiftKey && !event.isComposing) {
    event.preventDefault();
    handleSend();
  }
}

function onGlobalKeydown(event: KeyboardEvent): void {
  if (event.key === "Escape" && props.rootItem && !lightboxItem.value) {
    event.preventDefault();
    emit("close");
  }
}

onMounted(() => {
  window.addEventListener("keydown", onGlobalKeydown);
});

onUnmounted(() => {
  window.removeEventListener("keydown", onGlobalKeydown);
});

watch(
  () => props.rootItem?.event_id,
  (id) => {
    draft.value = "";
    lightboxItem.value = null;
    if (id) {
      void nextTick(() => {
        scrollToBottom();
        textareaRef.value?.focus();
      });
    }
  },
);

watch(
  () => replyItems.value.length,
  (nextLen, prevLen) => {
    if (nextLen > prevLen) {
      void nextTick(scrollToBottom);
    }
  },
);
</script>

<template>
  <Transition name="meld-drawer">
    <aside
      v-if="rootItem"
      aria-label="Thread"
      class="fixed inset-0 z-40 flex justify-end lg:static lg:z-auto lg:w-[360px] xl:w-[400px] lg:shrink-0"
    >
      <div
        class="fixed inset-0 bg-black/30 lg:hidden"
        aria-hidden="true"
        @click="emit('close')"
      />

      <div
        class="meld-drawer-panel relative z-10 flex h-full w-full max-w-[420px] flex-col border-l border-border bg-background shadow-float lg:max-w-none lg:shadow-none"
      >
      <header
        class="flex h-[calc(56px+env(safe-area-inset-top))] shrink-0 items-center justify-between gap-2 border-b border-border px-3.5 pt-[env(safe-area-inset-top)] md:h-14 md:pt-0"
      >
        <div class="flex min-w-0 items-center gap-2">
          <HugeiconsIcon
            :icon="BubbleChatIcon"
            :size="17"
            :stroke-width="1.75"
            class="shrink-0 text-muted-foreground"
            aria-hidden="true"
          />
          <div class="min-w-0">
            <h2 class="truncate text-[0.9375rem] font-semibold leading-tight tracking-[-0.01em] text-foreground">
              Thread
            </h2>
            <p class="truncate text-[0.75rem] leading-tight text-muted-foreground tabular-nums">
              {{ replyCountLabel }}
            </p>
          </div>
        </div>

        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Close thread"
          @click="emit('close')"
        >
          <HugeiconsIcon
            :icon="Cancel01Icon"
            :size="17"
            :stroke-width="1.75"
            aria-hidden="true"
          />
        </Button>
      </header>

      <div
        ref="scroller"
        class="flex-1 overflow-y-auto overflow-x-hidden px-3.5 py-3 flex flex-col gap-3"
      >
        <div class="rounded-[14px] border border-border bg-sidebar p-3">
          <div class="mb-1.5 flex items-center justify-between gap-2">
            <span class="truncate text-[0.75rem] font-semibold text-foreground">
              {{ senderLabel(rootItem) }}
            </span>
            <time
              :datetime="toIsoString(rootItem.ts)"
              class="shrink-0 text-[0.6875rem] text-muted-foreground tabular-nums"
            >
              {{ formatTime(rootItem.ts) }}
            </time>
          </div>

          <div
            v-if="rootItem.kind === 'redacted'"
            class="flex items-center gap-1.5 text-[0.8125rem] text-muted-foreground"
          >
            <HugeiconsIcon
              :icon="Delete02Icon"
              :size="14"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>Message deleted</span>
          </div>
          <div
            v-else-if="rootItem.kind === 'text'"
            class="rich-body text-[0.875rem] leading-[1.42] text-foreground"
            v-html="renderRichMessage(rootItem.body, rootItem.formatted_body, Boolean(rootItem.reply_to))"
          />
          <template v-else>
            <MediaMessage
              :item="rootItem"
              @open-lightbox="lightboxItem = $event"
            />
            <div
              v-if="hasMediaCaption(rootItem)"
              class="rich-body mt-1.5 text-[0.875rem] leading-[1.42] text-foreground"
              v-html="renderRichMessage(rootItem.body, rootItem.formatted_body, Boolean(rootItem.reply_to))"
            />
          </template>
        </div>

        <div class="flex items-center gap-2 text-[0.75rem] font-medium text-muted-foreground">
          <span class="h-px flex-1 bg-border" />
          <span>{{ replyCountLabel }}</span>
          <span class="h-px flex-1 bg-border" />
        </div>

        <div v-if="!reachedStart && replyItems.length >= 40" class="flex justify-center">
          <Button
            type="button"
            variant="outline"
            size="sm"
            :disabled="paginating"
            @click="emit('load-older')"
          >
            {{ paginating ? "Loading older replies…" : "Load older replies" }}
          </Button>
        </div>

        <div
          v-if="loading && replyItems.length === 0"
          role="status"
          class="py-8 text-center text-[0.8125rem] text-muted-foreground"
        >
          Loading thread…
        </div>

        <div
          v-else-if="replyItems.length === 0"
          class="py-8 text-center text-[0.8125rem] text-muted-foreground"
        >
          Start the thread by sending a reply below.
        </div>

        <div v-else class="flex flex-col gap-2">
          <div
            v-for="item in replyItems"
            :key="item.event_id"
            class="flex flex-col"
            :class="item.is_own ? 'items-end' : 'items-start'"
          >
            <span
              v-if="!item.is_own"
              class="mb-0.5 ml-2.5 text-[0.75rem] font-medium text-muted-foreground"
            >
              {{ senderLabel(item) }}
            </span>

            <div
              v-if="item.kind === 'notice'"
              class="flex max-w-[92%] items-start gap-2 rounded-[14px] border border-border bg-sidebar px-3 py-2 text-[0.8125rem] leading-[1.4] text-muted-foreground"
            >
              <HugeiconsIcon
                v-if="parseNoticePresentation(item.body, item.formatted_body).icon"
                :icon="parseNoticePresentation(item.body, item.formatted_body).icon!"
                :size="14"
                :stroke-width="1.8"
                class="mt-0.5 shrink-0"
                aria-hidden="true"
              />
              <div
                class="rich-body min-w-0"
                v-html="
                  renderRichMessage(
                    parseNoticePresentation(item.body, item.formatted_body).text,
                    parseNoticePresentation(item.body, item.formatted_body).html,
                    false,
                  )
                "
              />
            </div>

            <div
              v-else
              class="max-w-[88%] rounded-[18px] px-3.5 py-2"
              :class="
                item.kind === 'redacted'
                  ? 'border border-border bg-sidebar text-muted-foreground'
                  : item.is_own
                    ? 'bg-primary text-primary-foreground'
                    : 'bg-bubble-in text-bubble-in-foreground'
              "
            >
              <div
                v-if="item.kind === 'redacted'"
                class="flex items-center gap-1.5 text-[0.8125rem]"
              >
                <HugeiconsIcon
                  :icon="Delete02Icon"
                  :size="14"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>Message deleted</span>
              </div>
              <div
                v-else-if="item.kind === 'text'"
                class="rich-body text-[0.875rem] leading-[1.42]"
                :class="item.is_own ? 'rich-body-own' : undefined"
                v-html="renderRichMessage(item.body, item.formatted_body, Boolean(item.reply_to))"
              />
              <template v-else>
                <MediaMessage
                  :item="item"
                  @open-lightbox="lightboxItem = $event"
                />
                <div
                  v-if="hasMediaCaption(item)"
                  class="rich-body mt-1.5 text-[0.875rem] leading-[1.42]"
                  :class="item.is_own ? 'rich-body-own' : undefined"
                  v-html="renderRichMessage(item.body, item.formatted_body, Boolean(item.reply_to))"
                />
              </template>

              <div
                class="mt-1 flex items-center justify-end gap-1.5 text-[0.6875rem] leading-none tabular-nums"
                :class="
                  item.is_own && item.kind !== 'redacted'
                    ? 'text-bubble-out-meta'
                    : 'text-muted-foreground'
                "
              >
                <span v-if="item.edited">edited</span>
                <time :datetime="toIsoString(item.ts)">
                  {{ formatTime(item.ts) }}
                </time>
              </div>
            </div>
          </div>
        </div>
      </div>

      <form
        v-if="canSendMessages"
        class="shrink-0 border-t border-border bg-background px-3.5 py-2.5 pb-[calc(0.625rem+env(safe-area-inset-bottom))]"
        @submit.prevent="handleSend"
      >
        <label for="thread-composer" class="sr-only">Reply in thread</label>
        <div
          class="flex items-end gap-2 rounded-[22px] border border-input bg-background pl-3 pr-1.5 py-1.5 transition-colors duration-150 has-[textarea:focus-visible]:border-ring has-[textarea:focus-visible]:outline-2 has-[textarea:focus-visible]:outline-offset-2 has-[textarea:focus-visible]:outline-ring"
        >
          <textarea
            id="thread-composer"
            ref="textareaRef"
            v-model="draft"
            rows="1"
            placeholder="Reply in thread"
            :disabled="sending"
            class="flex-1 min-w-0 min-h-[32px] max-h-[110px] resize-none bg-transparent py-[6px] text-[0.875rem] leading-[20px] text-foreground placeholder:text-muted-foreground overflow-y-auto focus-visible:outline-none"
            @input="resizeComposer"
            @keydown="handleKeydown"
          ></textarea>
          <button
            type="submit"
            aria-label="Send thread reply"
            :disabled="!canSend"
            class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            :class="
              canSend
                ? 'bg-primary text-primary-foreground hover:brightness-95 active:brightness-90'
                : 'bg-muted text-muted-foreground'
            "
          >
            <HugeiconsIcon
              :icon="ArrowUp02Icon"
              :size="17"
              :stroke-width="2"
              aria-hidden="true"
            />
          </button>
        </div>
      </form>
    </div>

    <MediaLightbox :item="lightboxItem" @close="lightboxItem = null" />
    </aside>
  </Transition>
</template>
