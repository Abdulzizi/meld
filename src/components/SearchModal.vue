<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import Search01Icon from "@hugeicons/core-free-icons/Search01Icon";
import RoomAvatar from "@/components/RoomAvatar.vue";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  formatTimestamp,
  networkIcon,
  networkLabel,
} from "@/lib/format";
import {
  searchMessages,
  type Network,
  type RoomSummary,
  type SearchHit,
} from "@/lib/ipc";
import { stripReplyFallback } from "@/lib/richtext";

const props = defineProps<{
  open: boolean;
  initialQuery?: string;
  rooms?: RoomSummary[];
  scopedRoom?: RoomSummary | null;
  showAccountBadge?: boolean;
}>();

const emit = defineEmits<{
  (e: "update:open", value: boolean): void;
  (e: "select-hit", hit: SearchHit): void;
  (e: "select-room", roomId: string): void;
  (e: "clear-scope"): void;
}>();

const query = ref("");
const networkFilter = ref<Network | "all">("all");
const hits = ref<SearchHit[]>([]);
const nextBatch = ref<string | undefined>(undefined);
const loading = ref(false);
const loadingMore = ref(false);
const searched = ref(false);
const error = ref<string | null>(null);
const activeIndex = ref(0);
const inputRef = ref<HTMLInputElement | null>(null);
const resultsEl = ref<HTMLElement | null>(null);

let debounceTimer: number | null = null;
let searchToken = 0;

const networkFilters: ReadonlyArray<{ id: Network | "all"; label: string }> = [
  { id: "all", label: "All" },
  { id: "whatsapp", label: "WhatsApp" },
  { id: "telegram", label: "Telegram" },
];

const pillBaseClass =
  "inline-flex items-center gap-1.5 h-8 md:h-7 px-2.5 rounded-full text-[0.75rem] leading-none font-medium whitespace-nowrap shrink-0 transition-colors duration-150";
const pillInactiveClass =
  "bg-row-hover/80 border border-transparent text-muted-foreground hover:bg-row-hover hover:text-foreground";
const pillActiveStandardClass =
  "bg-primary text-primary-foreground border border-transparent";
const pillActiveNetworkClass =
  "network-chip border border-current/25 font-semibold";

const queryTerms = computed(() =>
  query.value
    .trim()
    .split(/\s+/)
    .filter((t) => t.length >= 2)
    .map((t) => t.toLowerCase()),
);

const matchingRooms = computed<RoomSummary[]>(() => {
  if (props.scopedRoom || !props.rooms) {
    return [];
  }
  const byNetwork =
    networkFilter.value === "all"
      ? props.rooms
      : props.rooms.filter((r) => r.network === networkFilter.value);
  const q = query.value.trim().toLowerCase();
  if (!q) {
    return byNetwork.filter((r) => !r.is_archived).slice(0, 6);
  }
  const matches = (r: RoomSummary) =>
    r.name.toLowerCase().includes(q) ||
    (r.account_label?.toLowerCase().includes(q) ?? false);
  const activeMatches = byNetwork.filter((r) => !r.is_archived && matches(r));
  const archivedMatches = byNetwork.filter((r) => r.is_archived && matches(r));
  return [...activeMatches, ...archivedMatches].slice(0, 8);
});

const navCount = computed(() => matchingRooms.value.length + hits.value.length);

function formatSender(hit: SearchHit): string {
  const named = hit.sender_name?.trim();
  if (named) {
    return named;
  }
  const stripped = hit.sender.replace(/^@/, "");
  const colon = stripped.indexOf(":");
  return colon > 0 ? stripped.slice(0, colon) : stripped || "Message";
}

function snippetParts(raw: string): Array<{ text: string; match: boolean }> {
  const clean = stripReplyFallback(raw).replace(/\s+/g, " ").trim();
  const terms = queryTerms.value;
  if (terms.length === 0 || !clean) {
    return [{ text: clean, match: false }];
  }
  const escaped = terms.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  const re = new RegExp(`(${escaped.join("|")})`, "gi");
  const segments = clean.split(re).filter((s) => s.length > 0);
  return segments.map((seg) => ({
    text: seg,
    match: terms.some((t) => seg.toLowerCase() === t),
  }));
}

function clearDebounce(): void {
  if (debounceTimer !== null) {
    window.clearTimeout(debounceTimer);
    debounceTimer = null;
  }
}

async function runSearch(append = false): Promise<void> {
  const q = query.value.trim();
  if (!q) {
    searchToken += 1;
    hits.value = [];
    nextBatch.value = undefined;
    searched.value = false;
    error.value = null;
    loading.value = false;
    loadingMore.value = false;
    activeIndex.value = 0;
    return;
  }

  const token = ++searchToken;
  if (append) {
    loadingMore.value = true;
  } else {
    loading.value = true;
    error.value = null;
  }

  try {
    const net =
      props.scopedRoom || networkFilter.value === "all"
        ? undefined
        : networkFilter.value;
    const res = await searchMessages(q, net, {
      roomId: props.scopedRoom?.room_id,
      nextBatch: append ? nextBatch.value : undefined,
    });
    if (token !== searchToken) {
      return;
    }
    if (append) {
      const seen = new Set(hits.value.map((h) => `${h.room_id}:${h.event_id}`));
      const extra = res.hits.filter((h) => !seen.has(`${h.room_id}:${h.event_id}`));
      hits.value = [...hits.value, ...extra];
    } else {
      hits.value = res.hits;
      activeIndex.value = 0;
    }
    nextBatch.value = res.next_batch;
    searched.value = true;
  } catch (err) {
    if (token !== searchToken) {
      return;
    }
    error.value =
      err instanceof Error
        ? err.message
        : typeof err === "string"
          ? err
          : "Search failed.";
  } finally {
    if (token === searchToken) {
      loading.value = false;
      loadingMore.value = false;
    }
  }
}

function scheduleSearch(): void {
  clearDebounce();
  if (!query.value.trim()) {
    void runSearch(false);
    return;
  }
  debounceTimer = window.setTimeout(() => {
    debounceTimer = null;
    void runSearch(false);
  }, 240);
}

function selectNetwork(id: Network | "all"): void {
  if (networkFilter.value === id) {
    return;
  }
  networkFilter.value = id;
  clearDebounce();
  if (query.value.trim()) {
    void runSearch(false);
  }
}

function openHit(hit: SearchHit): void {
  emit("select-hit", hit);
  emit("update:open", false);
}

function openRoom(room: RoomSummary): void {
  emit("select-room", room.room_id);
  emit("update:open", false);
}

function handleInputKeydown(event: KeyboardEvent): void {
  const total = navCount.value;
  if (event.key === "ArrowDown") {
    if (total > 0) {
      event.preventDefault();
      activeIndex.value = (activeIndex.value + 1) % total;
    }
    return;
  }
  if (event.key === "ArrowUp") {
    if (total > 0) {
      event.preventDefault();
      activeIndex.value = (activeIndex.value - 1 + total) % total;
    }
    return;
  }
  if (event.key === "Enter") {
    event.preventDefault();
    const roomCount = matchingRooms.value.length;
    if (activeIndex.value < roomCount) {
      const chosenRoom = matchingRooms.value[activeIndex.value];
      if (chosenRoom) {
        openRoom(chosenRoom);
        return;
      }
    }
    const chosen = hits.value[activeIndex.value - roomCount];
    if (chosen && searched.value && !loading.value) {
      openHit(chosen);
    } else {
      clearDebounce();
      void runSearch(false);
    }
  }
}

watch(
  () => [props.open, props.scopedRoom?.room_id ?? ""] as const,
  ([isOpen], prev) => {
    if (isOpen) {
      if (!prev || !prev[0]) {
        query.value = props.initialQuery?.trim() ?? "";
        activeIndex.value = 0;
      }
      if (query.value.trim().length > 0) {
        void runSearch(false);
      } else {
        hits.value = [];
        nextBatch.value = undefined;
        searched.value = false;
      }
      void nextTick(() => {
        inputRef.value?.focus();
        inputRef.value?.select();
      });
    } else {
      clearDebounce();
    }
  },
);

watch(activeIndex, () => {
  void nextTick(() =>
    resultsEl.value
      ?.querySelector<HTMLElement>(`[data-search-idx="${activeIndex.value}"]`)
      ?.scrollIntoView({ block: "nearest" }),
  );
});

onUnmounted(() => {
  clearDebounce();
});
</script>

<template>
  <Dialog :open="open" @update:open="emit('update:open', $event)">
    <DialogContent class="max-w-[560px] gap-3.5 p-4 sm:p-5">
      <DialogHeader class="pr-8">
        <DialogTitle class="text-[1.0625rem] font-semibold tracking-[-0.02em]">
          {{ scopedRoom ? `Search in ${scopedRoom.name}` : "Quick switcher & search" }}
        </DialogTitle>
        <DialogDescription class="text-[0.8125rem] text-muted-foreground">
          {{
            scopedRoom
              ? "Search messages in this chat."
              : "Jump to a chat or search messages across WhatsApp and Telegram."
          }}
        </DialogDescription>
      </DialogHeader>

      <div
        class="relative flex items-center rounded-[10px] border border-input bg-background transition-colors duration-150 has-[input:focus-visible]:border-ring has-[input:focus-visible]:outline-2 has-[input:focus-visible]:outline-offset-0 has-[input:focus-visible]:outline-ring/25"
      >
        <label for="universal-search-input" class="sr-only">
          Search all messages
        </label>
        <HugeiconsIcon
          :icon="Search01Icon"
          :size="16"
          :stroke-width="1.75"
          class="pointer-events-none absolute left-3 text-muted-foreground"
          aria-hidden="true"
        />
        <input
          id="universal-search-input"
          ref="inputRef"
          v-model="query"
          type="search"
          autocomplete="off"
          :placeholder="
            scopedRoom
              ? `Search in ${scopedRoom.name}`
              : 'Jump to a chat or search messages'
          "
          class="h-10 w-full bg-transparent pl-9 pr-9 text-[0.875rem] text-foreground placeholder:text-muted-foreground focus-visible:outline-none"
          @input="scheduleSearch"
          @keydown="handleInputKeydown"
        />
        <button
          v-if="query"
          type="button"
          aria-label="Clear search query"
          class="absolute right-1.5 inline-flex h-7 w-7 items-center justify-center rounded-[6px] text-muted-foreground hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
          @click="query = ''; runSearch(false); inputRef?.focus()"
        >
          <HugeiconsIcon
            :icon="Cancel01Icon"
            :size="14"
            :stroke-width="1.75"
            aria-hidden="true"
          />
        </button>
      </div>

      <nav
        v-if="!scopedRoom"
        aria-label="Filter search by network"
        class="flex items-center gap-1.5 overflow-x-auto"
      >
        <button
          v-for="tab in networkFilters"
          :key="tab.id"
          type="button"
          :aria-pressed="networkFilter === tab.id"
          :data-network="tab.id !== 'all' && networkFilter === tab.id ? tab.id : undefined"
          :class="[
            pillBaseClass,
            networkFilter === tab.id
              ? tab.id === 'all'
                ? pillActiveStandardClass
                : pillActiveNetworkClass
              : pillInactiveClass,
          ]"
          @click="selectNetwork(tab.id)"
        >
          <HugeiconsIcon
            v-if="tab.id !== 'all'"
            :icon="networkIcon(tab.id)"
            :size="13"
            :stroke-width="1.75"
            aria-hidden="true"
          />
          <span>{{ tab.label }}</span>
        </button>
      </nav>
      <div v-else class="flex items-center gap-2">
        <button
          type="button"
          :class="[pillBaseClass, pillInactiveClass]"
          @click="emit('clear-scope')"
        >
          All chats
        </button>
      </div>

      <div
        v-if="error"
        role="alert"
        class="flex items-start gap-2 rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] leading-[1.4] text-destructive"
      >
        <HugeiconsIcon
          :icon="AlertCircleIcon"
          :size="16"
          :stroke-width="1.75"
          class="mt-0.5 shrink-0"
          aria-hidden="true"
        />
        <span class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</span>
      </div>

      <div ref="resultsEl" class="max-h-[380px] min-h-[160px] overflow-y-auto pr-0.5">
        <div v-if="matchingRooms.length > 0" class="mb-2">
          <p class="px-2.5 pb-1 text-[0.75rem] font-medium text-muted-foreground">
            Chats
          </p>
          <ul class="flex flex-col gap-0.5">
            <li v-for="(room, rIdx) in matchingRooms" :key="room.room_id">
              <button
                type="button"
                :data-search-idx="rIdx"
                class="flex w-full items-center gap-3 rounded-[10px] px-2.5 py-2 text-left transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring"
                :class="rIdx === activeIndex ? 'bg-accent' : 'hover:bg-row-hover'"
                @mouseenter="activeIndex = rIdx"
                @click="openRoom(room)"
              >
                <RoomAvatar
                  :name="room.name"
                  :room-id="room.room_id"
                  :network="room.network"
                  :avatar-url="room.avatar_url"
                  size="sm"
                  cutout="canvas"
                />
                <span class="flex min-w-0 flex-1 items-center gap-2">
                  <span class="truncate text-[0.8125rem] font-semibold text-foreground">
                    {{ room.name }}
                  </span>
                  <span
                    v-if="room.is_archived"
                    class="shrink-0 rounded-full bg-row-hover px-1.5 py-0.5 text-[0.625rem] font-medium text-muted-foreground"
                  >
                    Archived
                  </span>
                  <span
                    v-if="showAccountBadge && room.network === 'whatsapp' && room.account_label"
                    class="shrink-0 rounded-full bg-row-hover px-1.5 py-0.5 text-[0.625rem] font-medium leading-none text-muted-foreground"
                  >
                    {{ room.account_label }}
                  </span>
                </span>
                <time
                  v-if="room.last_ts"
                  class="shrink-0 text-[0.75rem] text-muted-foreground tabular-nums"
                >
                  {{ formatTimestamp(room.last_ts) }}
                </time>
              </button>
            </li>
          </ul>
        </div>

        <div
          v-if="loading"
          role="status"
          class="flex h-[120px] items-center justify-center text-[0.8125rem] text-muted-foreground"
        >
          Searching messages…
        </div>

        <div
          v-else-if="!searched && matchingRooms.length === 0"
          class="flex h-[160px] flex-col items-center justify-center gap-1 px-4 text-center"
        >
          <p class="text-[0.875rem] font-medium text-foreground">
            Type a word or phrase to search
          </p>
          <p class="text-[0.75rem] text-muted-foreground">
            Results include WhatsApp and Telegram messages.
          </p>
        </div>

        <div
          v-else-if="searched && hits.length === 0"
          class="flex h-[120px] flex-col items-center justify-center gap-1 px-4 text-center"
        >
          <p class="text-[0.875rem] font-medium text-foreground">
            No matching messages
          </p>
          <p class="text-[0.75rem] text-muted-foreground">
            Try another term{{ scopedRoom ? "." : " or switch the network filter above." }}
          </p>
        </div>

        <div v-else-if="hits.length > 0">
          <p
            v-if="matchingRooms.length > 0"
            class="px-2.5 pb-1 text-[0.75rem] font-medium text-muted-foreground"
          >
            Messages
          </p>
          <ul class="flex flex-col gap-1">
            <li v-for="(hit, idx) in hits" :key="`${hit.room_id}:${hit.event_id}`">
              <button
                type="button"
                :data-search-idx="matchingRooms.length + idx"
                class="flex w-full items-start gap-3 rounded-[10px] px-2.5 py-2 text-left transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring"
                :class="
                  matchingRooms.length + idx === activeIndex
                    ? 'bg-accent'
                    : 'hover:bg-row-hover'
                "
                @mouseenter="activeIndex = matchingRooms.length + idx"
                @click="openHit(hit)"
              >
                <RoomAvatar
                  :name="hit.room_name"
                  :room-id="hit.room_id"
                  :network="hit.network"
                  :avatar-url="hit.room_avatar_url"
                  size="sm"
                  cutout="canvas"
                />
                <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                  <span class="flex items-center justify-between gap-2">
                    <span class="flex min-w-0 items-center gap-1.5">
                      <span class="truncate text-[0.8125rem] font-semibold text-foreground">
                        {{ hit.room_name }}
                      </span>
                      <span
                        v-if="showAccountBadge && hit.network === 'whatsapp' && hit.account_label"
                        class="shrink-0 rounded-full bg-row-hover px-1.5 py-0.5 text-[0.625rem] font-medium leading-none text-muted-foreground"
                      >
                        {{ hit.account_label }}
                      </span>
                    </span>
                    <span class="sr-only">{{ networkLabel(hit.network) }}</span>
                    <time class="shrink-0 text-[0.75rem] text-muted-foreground tabular-nums">
                      {{ formatTimestamp(hit.ts) }}
                    </time>
                  </span>
                  <span class="truncate text-[0.75rem] font-medium text-muted-foreground">
                    {{ formatSender(hit) }}
                  </span>
                  <span class="line-clamp-2 text-[0.8125rem] leading-[1.35] text-foreground [overflow-wrap:anywhere]">
                    <template v-for="(part, pIdx) in snippetParts(hit.preview)" :key="pIdx">
                      <mark
                        v-if="part.match"
                        class="rounded-[3px] bg-accent px-0.5 text-foreground font-semibold"
                      >{{ part.text }}</mark>
                      <template v-else>{{ part.text }}</template>
                    </template>
                  </span>
                </span>
              </button>
            </li>

            <li v-if="nextBatch" class="flex justify-center pt-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                :disabled="loadingMore"
                @click="runSearch(true)"
              >
                {{ loadingMore ? "Loading more…" : "Load more results" }}
              </Button>
            </li>
          </ul>
        </div>
      </div>

      <div class="flex items-center justify-between border-t border-border pt-2.5 text-[0.75rem] text-muted-foreground">
        <div class="flex items-center gap-3">
          <span class="inline-flex items-center gap-1">
            <kbd class="rounded-[4px] border border-border bg-sidebar px-1.5 py-0.5 font-mono text-[0.6875rem] leading-none">↑↓</kbd>
            Navigate
          </span>
          <span class="inline-flex items-center gap-1">
            <kbd class="rounded-[4px] border border-border bg-sidebar px-1.5 py-0.5 font-mono text-[0.6875rem] leading-none">↵</kbd>
            Open
          </span>
        </div>
        <span class="inline-flex items-center gap-1">
          <kbd class="rounded-[4px] border border-border bg-sidebar px-1.5 py-0.5 font-mono text-[0.6875rem] leading-none">Esc</kbd>
          Close
        </span>
      </div>
    </DialogContent>
  </Dialog>
</template>
