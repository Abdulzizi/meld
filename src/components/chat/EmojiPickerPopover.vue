<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import SmileIcon from "@hugeicons/core-free-icons/SmileIcon";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

interface EmojiEntry {
  char: string;
  tags: string;
}

type CategoryId = "recent" | "smileys" | "hands" | "hearts" | "objects" | "nature";

const RECENT_KEY = "meld-recent-emojis";
const MAX_RECENT = 16;

const CATEGORIES: ReadonlyArray<{ id: CategoryId; label: string }> = [
  { id: "recent", label: "Recent" },
  { id: "smileys", label: "Smileys" },
  { id: "hands", label: "Hands" },
  { id: "hearts", label: "Hearts" },
  { id: "objects", label: "Objects" },
  { id: "nature", label: "Nature" },
];

const EMOJI_DATA: Record<Exclude<CategoryId, "recent">, EmojiEntry[]> = {
  smileys: [
    { char: "😀", tags: "grin happy smile" },
    { char: "😃", tags: "smile happy joy" },
    { char: "😄", tags: "smile laugh happy" },
    { char: "😁", tags: "grin teeth smile" },
    { char: "😆", tags: "laugh xd happy" },
    { char: "😅", tags: "sweat smile relief" },
    { char: "🤣", tags: "rofl laugh cry" },
    { char: "😂", tags: "joy laugh cry tears" },
    { char: "🙂", tags: "smile slight" },
    { char: "😉", tags: "wink flirt" },
    { char: "😊", tags: "blush smile happy" },
    { char: "😇", tags: "angel halo innocent" },
    { char: "🥰", tags: "love hearts smile" },
    { char: "😍", tags: "heart eyes love" },
    { char: "🤩", tags: "star eyes wow excited" },
    { char: "😘", tags: "kiss love" },
    { char: "😋", tags: "yum tasty delicious" },
    { char: "😜", tags: "wink tongue playful" },
    { char: "🤪", tags: "zany goofy crazy" },
    { char: "🤔", tags: "think hmm wonder" },
    { char: "🤭", tags: "oops giggle cover mouth" },
    { char: "🤫", tags: "shh quiet secret" },
    { char: "😐", tags: "neutral meh" },
    { char: "😑", tags: "expressionless blank" },
    { char: "🙄", tags: "eyeroll annoyed" },
    { char: "😏", tags: "smirk smug" },
    { char: "😴", tags: "sleep tired zzz" },
    { char: "😌", tags: "relieved calm" },
    { char: "😔", tags: "sad pensive" },
    { char: "😕", tags: "confused sad" },
    { char: "😮", tags: "wow surprised open mouth" },
    { char: "😲", tags: "shocked astonished" },
    { char: "😳", tags: "flushed embarrassed" },
    { char: "🥺", tags: "pleading puppy eyes" },
    { char: "😢", tags: "cry sad tear" },
    { char: "😭", tags: "sob cry loud tears" },
    { char: "😤", tags: "hmph frustrated" },
    { char: "😠", tags: "angry mad" },
    { char: "🤯", tags: "mind blown explode" },
    { char: "😎", tags: "cool sunglasses" },
    { char: "🥳", tags: "party celebrate birthday" },
    { char: "🤓", tags: "nerd glasses" },
  ],
  hands: [
    { char: "👍", tags: "thumbs up ok yes like good" },
    { char: "👎", tags: "thumbs down no bad dislike" },
    { char: "👏", tags: "clap applause bravo" },
    { char: "🙌", tags: "praise hooray hands" },
    { char: "🙏", tags: "please thanks pray hope" },
    { char: "🤝", tags: "handshake deal agree" },
    { char: "👌", tags: "ok perfect nice" },
    { char: "✌️", tags: "peace victory two" },
    { char: "🤞", tags: "crossed fingers luck" },
    { char: "🤟", tags: "love you rock" },
    { char: "👋", tags: "wave hello bye hi" },
    { char: "🤙", tags: "call me shaka" },
    { char: "💪", tags: "muscle strong flex" },
    { char: "🫡", tags: "salute respect" },
    { char: "🫶", tags: "heart hands love" },
    { char: "☝️", tags: "point up one" },
    { char: "👉", tags: "point right" },
    { char: "👈", tags: "point left" },
    { char: "👊", tags: "fist bump punch" },
    { char: "✍️", tags: "write pen" },
  ],
  hearts: [
    { char: "❤️", tags: "red heart love" },
    { char: "🧡", tags: "orange heart love" },
    { char: "💛", tags: "yellow heart love" },
    { char: "💚", tags: "green heart love" },
    { char: "💙", tags: "blue heart love" },
    { char: "💜", tags: "purple heart love" },
    { char: "🖤", tags: "black heart love" },
    { char: "🤍", tags: "white heart love" },
    { char: "💔", tags: "broken heart sad" },
    { char: "💕", tags: "two hearts love" },
    { char: "💖", tags: "sparkling heart love" },
    { char: "💗", tags: "growing heart love" },
    { char: "🔥", tags: "fire hot lit flame" },
    { char: "✨", tags: "sparkles shine magic" },
    { char: "💯", tags: "hundred perfect score" },
    { char: "🎉", tags: "party confetti celebrate" },
    { char: "🎊", tags: "confetti celebrate" },
    { char: "⭐", tags: "star favorite" },
    { char: "💥", tags: "boom explosion" },
    { char: "💫", tags: "dizzy star sparkle" },
  ],
  objects: [
    { char: "☕", tags: "coffee cup drink morning" },
    { char: "🍵", tags: "tea cup drink" },
    { char: "🍺", tags: "beer drink cheer" },
    { char: "🍕", tags: "pizza food" },
    { char: "🍔", tags: "burger food" },
    { char: "🎂", tags: "cake birthday" },
    { char: "💻", tags: "laptop computer code work" },
    { char: "📱", tags: "phone mobile" },
    { char: "📷", tags: "camera photo" },
    { char: "🎧", tags: "headphones music" },
    { char: "🎵", tags: "music note" },
    { char: "📚", tags: "books read study" },
    { char: "📌", tags: "pin note" },
    { char: "📎", tags: "paperclip attach" },
    { char: "🔒", tags: "lock secure private" },
    { char: "🔑", tags: "key access" },
    { char: "⏰", tags: "alarm clock time" },
    { char: "📅", tags: "calendar date" },
    { char: "💡", tags: "idea bulb light" },
    { char: "✅", tags: "check done yes" },
    { char: "❌", tags: "cross no cancel" },
    { char: "⚠️", tags: "warning alert" },
    { char: "🚀", tags: "rocket launch ship fast" },
    { char: "🎁", tags: "gift present" },
  ],
  nature: [
    { char: "🌞", tags: "sun sunny day" },
    { char: "🌙", tags: "moon night" },
    { char: "🌈", tags: "rainbow sky" },
    { char: "☁️", tags: "cloud weather" },
    { char: "🌧️", tags: "rain weather" },
    { char: "⚡", tags: "lightning bolt fast" },
    { char: "❄️", tags: "snowflake cold winter" },
    { char: "🌸", tags: "flower blossom spring" },
    { char: "🌿", tags: "leaf herb plant" },
    { char: "🍀", tags: "clover luck green" },
    { char: "🌊", tags: "wave ocean sea water" },
    { char: "🐶", tags: "dog puppy pet" },
    { char: "🐱", tags: "cat kitty pet" },
    { char: "🐻", tags: "bear animal" },
    { char: "🦊", tags: "fox animal" },
    { char: "🐝", tags: "bee insect" },
    { char: "🦋", tags: "butterfly insect" },
    { char: "🍎", tags: "apple fruit red" },
    { char: "🥑", tags: "avocado fruit food" },
    { char: "🌍", tags: "earth globe world" },
  ],
};

const ALL_ENTRIES: EmojiEntry[] = Object.values(EMOJI_DATA).flat();

const props = defineProps<{
  disabled?: boolean;
}>();

const emit = defineEmits<{
  (e: "select", emoji: string): void;
}>();

const open = ref(false);
const filter = ref("");
const activeCategory = ref<CategoryId>("smileys");
const recent = ref<string[]>(loadRecent());
const rootRef = ref<HTMLElement | null>(null);
const filterRef = ref<HTMLInputElement | null>(null);

function loadRecent(): string[] {
  try {
    const raw = window.localStorage.getItem(RECENT_KEY);
    if (!raw) {
      return [];
    }
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) {
      return [];
    }
    return parsed.filter((item): item is string => typeof item === "string").slice(0, MAX_RECENT);
  } catch {
    return [];
  }
}

function saveRecent(next: string[]): void {
  try {
    window.localStorage.setItem(RECENT_KEY, JSON.stringify(next));
  } catch {
  }
}

function recordRecent(emoji: string): void {
  const next = [emoji, ...recent.value.filter((item) => item !== emoji)].slice(0, MAX_RECENT);
  recent.value = next;
  saveRecent(next);
}

const visibleEmojis = computed<EmojiEntry[]>(() => {
  const q = filter.value.trim().toLowerCase();
  if (q) {
    return ALL_ENTRIES.filter((entry) => entry.tags.includes(q) || entry.char === q);
  }
  if (activeCategory.value === "recent") {
    return recent.value.map((char) => ({ char, tags: char }));
  }
  return EMOJI_DATA[activeCategory.value];
});

function close(): void {
  open.value = false;
  filter.value = "";
}

function toggle(): void {
  if (props.disabled) {
    return;
  }
  if (open.value) {
    close();
    return;
  }
  if (recent.value.length > 0 && activeCategory.value === "smileys") {
    activeCategory.value = "recent";
  } else if (recent.value.length === 0 && activeCategory.value === "recent") {
    activeCategory.value = "smileys";
  }
  open.value = true;
  void nextTick(() => filterRef.value?.focus());
}

function pick(emoji: string): void {
  recordRecent(emoji);
  emit("select", emoji);
  close();
}

function pickFirstMatch(): void {
  if (visibleEmojis.value.length > 0) {
    pick(visibleEmojis.value[0]!.char);
  }
}

function onPointerDownOutside(event: PointerEvent): void {
  if (!open.value || !rootRef.value) {
    return;
  }
  if (!rootRef.value.contains(event.target as Node)) {
    close();
  }
}

function onKeydownGlobal(event: KeyboardEvent): void {
  if (open.value && event.key === "Escape") {
    event.preventDefault();
    event.stopPropagation();
    close();
  }
}

watch(open, (isOpen) => {
  if (isOpen) {
    document.addEventListener("pointerdown", onPointerDownOutside);
    window.addEventListener("keydown", onKeydownGlobal, true);
  } else {
    document.removeEventListener("pointerdown", onPointerDownOutside);
    window.removeEventListener("keydown", onKeydownGlobal, true);
  }
});

onUnmounted(() => {
  document.removeEventListener("pointerdown", onPointerDownOutside);
  window.removeEventListener("keydown", onKeydownGlobal, true);
});
</script>

<template>
  <div ref="rootRef" class="relative shrink-0">
    <Tooltip>
      <TooltipTrigger as-child>
        <button
          type="button"
          aria-label="Insert emoji"
          :aria-expanded="open"
          :disabled="disabled"
          class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:opacity-50"
          :class="open ? 'bg-accent text-accent-text' : 'text-muted-foreground hover:bg-row-hover hover:text-foreground'"
          @click="toggle"
        >
          <HugeiconsIcon
            :icon="SmileIcon"
            :size="18"
            :stroke-width="1.75"
            aria-hidden="true"
          />
        </button>
      </TooltipTrigger>
      <TooltipContent side="top">Emoji</TooltipContent>
    </Tooltip>

    <div
      v-if="open"
      role="dialog"
      aria-label="Emoji picker"
      class="absolute bottom-full right-0 z-30 mb-2 w-[312px] max-w-[calc(100vw-2rem)] rounded-[14px] border border-border bg-popover p-2.5 shadow-float"
    >
      <input
        ref="filterRef"
        v-model="filter"
        type="text"
        placeholder="Filter emojis"
        aria-label="Filter emojis"
        class="h-8 w-full rounded-[8px] border border-input bg-background px-2.5 text-[0.8125rem] text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-ring"
        @keydown.enter.prevent="pickFirstMatch"
      />

      <div
        v-if="!filter.trim()"
        class="mt-2 flex items-center gap-0.5 overflow-x-auto pb-1 border-b border-border"
      >
        <button
          v-for="cat in CATEGORIES"
          :key="cat.id"
          type="button"
          class="shrink-0 rounded-[7px] px-2 py-1 text-[0.6875rem] font-medium transition-colors"
          :class="
            activeCategory === cat.id
              ? 'bg-accent text-accent-text'
              : 'text-muted-foreground hover:bg-row-hover hover:text-foreground'
          "
          @click="activeCategory = cat.id"
        >
          {{ cat.label }}
        </button>
      </div>

      <div class="mt-2 max-h-[212px] overflow-y-auto">
        <div
          v-if="visibleEmojis.length === 0"
          class="py-6 text-center text-[0.75rem] text-muted-foreground"
        >
          {{ filter.trim() ? "No matching emojis" : "No recent emojis yet" }}
        </div>
        <div v-else class="grid grid-cols-8 gap-0.5">
          <button
            v-for="entry in visibleEmojis"
            :key="entry.char"
            type="button"
            :aria-label="`Insert ${entry.char}`"
            class="inline-flex h-8 w-8 items-center justify-center rounded-[7px] text-[1.125rem] leading-none hover:bg-row-hover transition-transform duration-100 motion-safe:active:scale-95 focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-ring"
            @click="pick(entry.char)"
          >
            {{ entry.char }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
