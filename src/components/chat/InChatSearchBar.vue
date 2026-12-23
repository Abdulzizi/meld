<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import ArrowDown01Icon from "@hugeicons/core-free-icons/ArrowDown01Icon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import Search01Icon from "@hugeicons/core-free-icons/Search01Icon";
import { searchMessages, type SearchHit } from "@/lib/ipc";
import { Button } from "../ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

const props = defineProps<{
  open: boolean;
  roomId: string;
  focusTick: number;
}>();

const emit = defineEmits<{
  (e: "update:query", query: string): void;
  (e: "jump", eventId: string): void;
  (e: "close"): void;
}>();

const inputRef = ref<HTMLInputElement | null>(null);
const query = ref("");
const hits = ref<SearchHit[]>([]);
const nextBatch = ref<string | undefined>(undefined);
const currentIndex = ref(0);
const searching = ref(false);
const loadingMore = ref(false);
const searchError = ref<string | null>(null);

let debounceTimer: number | null = null;
let searchSeq = 0;

function clearTimer(): void {
  if (debounceTimer !== null) {
    window.clearTimeout(debounceTimer);
    debounceTimer = null;
  }
}

function resetResults(): void {
  hits.value = [];
  nextBatch.value = undefined;
  currentIndex.value = 0;
  searching.value = false;
  loadingMore.value = false;
  searchError.value = null;
}

function focusInput(): void {
  void nextTick(() => {
    inputRef.value?.focus();
    inputRef.value?.select();
  });
}

async function runSearch(term: string): Promise<void> {
  const seq = ++searchSeq;
  searching.value = true;
  loadingMore.value = false;
  searchError.value = null;
  try {
    const res = await searchMessages(term, undefined, { roomId: props.roomId });
    if (seq !== searchSeq) {
      return;
    }
    hits.value = res.hits;
    nextBatch.value = res.next_batch;
    currentIndex.value = 0;
    const first = res.hits[0];
    if (first) {
      emit("jump", first.event_id);
    }
  } catch {
    if (seq !== searchSeq) {
      return;
    }
    hits.value = [];
    nextBatch.value = undefined;
    searchError.value = "Search failed";
  } finally {
    if (seq === searchSeq) {
      searching.value = false;
    }
  }
}

async function stepOlder(): Promise<void> {
  if (hits.value.length === 0 || searching.value || loadingMore.value) {
    return;
  }
  const nextIdx = currentIndex.value + 1;
  if (nextIdx < hits.value.length) {
    currentIndex.value = nextIdx;
    const target = hits.value[nextIdx];
    if (target) {
      emit("jump", target.event_id);
    }
    return;
  }
  if (nextBatch.value) {
    const trimmed = query.value.trim();
    if (!trimmed) {
      return;
    }
    const seq = ++searchSeq;
    loadingMore.value = true;
    try {
      const res = await searchMessages(trimmed, undefined, {
        roomId: props.roomId,
        nextBatch: nextBatch.value,
      });
      if (seq !== searchSeq) {
        return;
      }
      nextBatch.value = res.next_batch;
      if (res.hits.length > 0) {
        const startIdx = hits.value.length;
        hits.value = [...hits.value, ...res.hits];
        currentIndex.value = startIdx;
        const target = hits.value[startIdx];
        if (target) {
          emit("jump", target.event_id);
        }
        return;
      }
    } catch {
      if (seq === searchSeq) {
        searchError.value = "Could not load more matches";
      }
      return;
    } finally {
      if (seq === searchSeq) {
        loadingMore.value = false;
      }
    }
  }
  currentIndex.value = 0;
  const wrapped = hits.value[0];
  if (wrapped) {
    emit("jump", wrapped.event_id);
  }
}

function stepNewer(): void {
  if (hits.value.length === 0 || searching.value || loadingMore.value) {
    return;
  }
  const nextIdx =
    currentIndex.value > 0 ? currentIndex.value - 1 : hits.value.length - 1;
  currentIndex.value = nextIdx;
  const target = hits.value[nextIdx];
  if (target) {
    emit("jump", target.event_id);
  }
}

function clearQuery(): void {
  clearTimer();
  searchSeq += 1;
  query.value = "";
  resetResults();
  emit("update:query", "");
  focusInput();
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === "Escape") {
    event.preventDefault();
    emit("close");
    return;
  }
  if (event.key === "Enter" && !event.isComposing) {
    event.preventDefault();
    if (event.shiftKey) {
      stepNewer();
    } else {
      void stepOlder();
    }
  }
}

const statusLabel = computed(() => {
  if (searching.value || loadingMore.value) {
    return "Searching…";
  }
  if (searchError.value) {
    return searchError.value;
  }
  if (!query.value.trim()) {
    return "";
  }
  if (hits.value.length === 0) {
    return "No matches";
  }
  return `${currentIndex.value + 1} / ${hits.value.length}${nextBatch.value ? "+" : ""}`;
});

watch(query, (next) => {
  emit("update:query", next);
  clearTimer();
  searchSeq += 1;
  const trimmed = next.trim();
  if (!trimmed) {
    resetResults();
    return;
  }
  searching.value = true;
  debounceTimer = window.setTimeout(() => {
    debounceTimer = null;
    void runSearch(trimmed);
  }, 200);
});

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      focusInput();
    } else {
      clearTimer();
      searchSeq += 1;
      query.value = "";
      resetResults();
      emit("update:query", "");
    }
  },
);

watch(
  () => props.focusTick,
  () => {
    if (props.open) {
      focusInput();
    }
  },
);

watch(
  () => props.roomId,
  () => {
    clearTimer();
    searchSeq += 1;
    query.value = "";
    resetResults();
    emit("update:query", "");
  },
);

onUnmounted(() => {
  clearTimer();
});
</script>

<template>
  <div
    v-if="open"
    role="search"
    aria-label="Search in chat"
    class="pointer-events-auto surface-glass border-b border-border px-3 md:px-4 py-2 flex items-center gap-2"
  >
    <div class="relative flex flex-1 min-w-0 items-center">
      <HugeiconsIcon
        :icon="Search01Icon"
        :size="15"
        :stroke-width="1.75"
        class="pointer-events-none absolute left-2.5 text-muted-foreground"
        aria-hidden="true"
      />
      <input
        ref="inputRef"
        v-model="query"
        type="text"
        placeholder="Search in chat"
        aria-label="Search messages in this chat"
        class="h-8 w-full rounded-[9px] border border-input bg-background pl-8 pr-7 text-[0.8125rem] text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-ring"
        @keydown="onKeydown"
      />
      <button
        v-if="query.length > 0"
        type="button"
        aria-label="Clear search"
        class="absolute right-1.5 inline-flex h-5 w-5 items-center justify-center rounded-full text-muted-foreground hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
        @click="clearQuery"
      >
        <HugeiconsIcon
          :icon="Cancel01Icon"
          :size="12"
          :stroke-width="2"
          aria-hidden="true"
        />
      </button>
    </div>

    <span
      v-if="statusLabel"
      role="status"
      aria-live="polite"
      class="shrink-0 text-[0.75rem] tabular-nums whitespace-nowrap px-1"
      :class="searchError ? 'text-destructive' : 'text-muted-foreground'"
    >
      {{ statusLabel }}
    </span>

    <div class="flex items-center gap-0.5 shrink-0">
      <Tooltip>
        <TooltipTrigger as-child>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Older match"
            :disabled="hits.length === 0 || searching || loadingMore"
            @click="stepOlder"
          >
            <HugeiconsIcon
              :icon="ArrowDown01Icon"
              :size="16"
              :stroke-width="1.75"
              class="rotate-180"
              aria-hidden="true"
            />
          </Button>
        </TooltipTrigger>
        <TooltipContent side="bottom">Older match (Enter)</TooltipContent>
      </Tooltip>

      <Tooltip>
        <TooltipTrigger as-child>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Newer match"
            :disabled="hits.length === 0 || searching || loadingMore"
            @click="stepNewer"
          >
            <HugeiconsIcon
              :icon="ArrowDown01Icon"
              :size="16"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </Button>
        </TooltipTrigger>
        <TooltipContent side="bottom">Newer match (Shift+Enter)</TooltipContent>
      </Tooltip>

      <Tooltip>
        <TooltipTrigger as-child>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Close search"
            @click="emit('close')"
          >
            <HugeiconsIcon
              :icon="Cancel01Icon"
              :size="16"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </Button>
        </TooltipTrigger>
        <TooltipContent side="bottom">Close (Esc)</TooltipContent>
      </Tooltip>
    </div>
  </div>
</template>
