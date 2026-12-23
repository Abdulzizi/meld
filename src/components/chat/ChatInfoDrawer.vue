<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Archive01Icon from "@hugeicons/core-free-icons/Archive01Icon";
import ArrowUpRight01Icon from "@hugeicons/core-free-icons/ArrowUpRight01Icon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import Download01Icon from "@hugeicons/core-free-icons/Download01Icon";
import File01Icon from "@hugeicons/core-free-icons/File01Icon";
import Image01Icon from "@hugeicons/core-free-icons/Image01Icon";
import Link01Icon from "@hugeicons/core-free-icons/Link01Icon";
import Notification01Icon from "@hugeicons/core-free-icons/Notification01Icon";
import NotificationOff01Icon from "@hugeicons/core-free-icons/NotificationOff01Icon";
import PinIcon from "@hugeicons/core-free-icons/PinIcon";
import PinOffIcon from "@hugeicons/core-free-icons/PinOffIcon";
import PlayIcon from "@hugeicons/core-free-icons/PlayIcon";
import Search01Icon from "@hugeicons/core-free-icons/Search01Icon";
import UserGroupIcon from "@hugeicons/core-free-icons/UserGroupIcon";
import RoomAvatar from "@/components/RoomAvatar.vue";
import { Button } from "@/components/ui/button";
import {
  avatarInitials,
  avatarToneIndex,
  formatTimestamp,
  networkLabel,
  senderLabel,
} from "@/lib/format";
import {
  chatMedia,
  getChatMembers,
  openExternal,
  type ChatMember,
  type RoomSummary,
  type TimelineItem,
} from "@/lib/ipc";
import {
  downloadMediaFile,
  formatDuration,
  formatFileSize,
  getCachedPreviewUrl,
  loadMediaUrl,
  loadPreviewUrl,
  shortMimeLabel,
} from "@/lib/media";
import { showToast } from "@/lib/toast";

type DrawerTab = "media" | "files" | "links" | "members";

interface ExtractedLink {
  key: string;
  url: string;
  host: string;
  sender: string;
  ts: number;
  eventId: string;
}

const URL_RE = /https?:\/\/[^\s<]+/gi;

const props = defineProps<{
  open: boolean;
  room: RoomSummary;
  showAccountBadge?: boolean;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "toggle-pin"): void;
  (e: "toggle-mute"): void;
  (e: "toggle-archive"): void;
  (e: "open-search"): void;
  (e: "open-lightbox", item: TimelineItem): void;
  (e: "jump-to-event", eventId: string): void;
}>();

const activeTab = ref<DrawerTab>("media");
const mediaItems = ref<TimelineItem[]>([]);
const fileItems = ref<TimelineItem[]>([]);
const linkItems = ref<TimelineItem[]>([]);
const members = ref<ChatMember[]>([]);
const thumbs = ref<Record<string, string>>({});
const downloadingIds = ref<Set<string>>(new Set());

const tabLoading = ref<Record<DrawerTab, boolean>>({
  media: false,
  files: false,
  links: false,
  members: false,
});
const tabError = ref<Record<DrawerTab, string | null>>({
  media: null,
  files: null,
  links: null,
  members: null,
});

const loadedTabs = new Set<string>();
let loadToken = 0;

const roomTitle = computed(() => props.room.name || props.room.room_id);

const accountBadge = computed(() =>
  props.showAccountBadge &&
  props.room.network === "whatsapp" &&
  props.room.account_label?.trim()
    ? props.room.account_label.trim()
    : "",
);

const tabs = computed<Array<{ id: DrawerTab; label: string }>>(() => {
  const list: Array<{ id: DrawerTab; label: string }> = [
    { id: "media", label: "Media" },
    { id: "files", label: "Files" },
    { id: "links", label: "Links" },
  ];
  if (!props.room.is_dm) {
    list.push({ id: "members", label: "Members" });
  }
  return list;
});

function trimTrailingPunctuation(raw: string): string {
  let out = raw;
  while (out.length > 0 && /[.,;:!?)\]}"']$/.test(out)) {
    out = out.slice(0, -1);
  }
  return out;
}

function extractHost(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./i, "");
  } catch {
    return url;
  }
}

const extractedLinks = computed<ExtractedLink[]>(() => {
  const result: ExtractedLink[] = [];
  for (const item of linkItems.value) {
    const body = item.body ?? "";
    const matches = body.match(URL_RE);
    if (!matches) {
      continue;
    }
    const sender = senderLabel(item);
    for (let i = 0; i < matches.length; i += 1) {
      const cleaned = trimTrailingPunctuation(matches[i] ?? "");
      if (!cleaned) {
        continue;
      }
      result.push({
        key: `${item.event_id}:${i}`,
        url: cleaned,
        host: extractHost(cleaned),
        sender,
        ts: item.ts,
        eventId: item.event_id,
      });
    }
  }
  return result;
});

function cacheKey(roomId: string, tab: DrawerTab): string {
  return `${roomId}::${tab}`;
}

function resetStateForRoom(): void {
  loadToken += 1;
  loadedTabs.clear();
  mediaItems.value = [];
  fileItems.value = [];
  linkItems.value = [];
  members.value = [];
  thumbs.value = {};
  tabLoading.value = { media: false, files: false, links: false, members: false };
  tabError.value = { media: null, files: null, links: null, members: null };
  if (props.room.is_dm && activeTab.value === "members") {
    activeTab.value = "media";
  }
}

function resolveMediaThumbs(items: TimelineItem[], token: number): void {
  for (const item of items) {
    const media = item.media;
    if (!media) {
      continue;
    }
    const thumbSource = media.thumbnail_source?.trim();
    const fullSource = media.source?.trim();
    const isVideo = item.kind === "video";
    const candidate = isVideo ? thumbSource : thumbSource || fullSource;
    if (!candidate) {
      continue;
    }
    const cached =
      getCachedPreviewUrl(candidate) ?? null;
    if (cached) {
      thumbs.value = { ...thumbs.value, [item.event_id]: cached };
      continue;
    }
    const mime = isVideo
      ? media.thumbnail_mime || "image/jpeg"
      : media.thumbnail_mime || media.mime || "image/jpeg";
    const task = thumbSource
      ? loadMediaUrl(thumbSource, mime, { mode: "file" }).catch(() =>
          fullSource ? loadPreviewUrl(fullSource, media.mime) : Promise.reject(new Error("no thumbnail")),
        )
      : loadPreviewUrl(candidate, mime);
    void task
      .then((url) => {
        if (token === loadToken) {
          thumbs.value = { ...thumbs.value, [item.event_id]: url };
        }
      })
      .catch(() => {});
  }
}

async function loadTab(tab: DrawerTab, force = false): Promise<void> {
  if (!props.open) {
    return;
  }
  const roomId = props.room.room_id;
  const key = cacheKey(roomId, tab);
  if (!force && loadedTabs.has(key)) {
    return;
  }
  const token = loadToken;
  tabLoading.value = { ...tabLoading.value, [tab]: true };
  tabError.value = { ...tabError.value, [tab]: null };
  try {
    if (tab === "media") {
      const next = await chatMedia(roomId, "media", 60);
      if (token !== loadToken) return;
      mediaItems.value = next;
      loadedTabs.add(key);
      resolveMediaThumbs(next, token);
    } else if (tab === "files") {
      const next = await chatMedia(roomId, "files", 60);
      if (token !== loadToken) return;
      fileItems.value = next;
      loadedTabs.add(key);
    } else if (tab === "links") {
      const next = await chatMedia(roomId, "links", 60);
      if (token !== loadToken) return;
      linkItems.value = next;
      loadedTabs.add(key);
    } else {
      const next = await getChatMembers(roomId);
      if (token !== loadToken) return;
      members.value = next;
      loadedTabs.add(key);
    }
  } catch (err) {
    if (token !== loadToken) return;
    tabError.value = {
      ...tabError.value,
      [tab]: err instanceof Error ? err.message : String(err ?? "Could not load"),
    };
  } finally {
    if (token === loadToken) {
      tabLoading.value = { ...tabLoading.value, [tab]: false };
    }
  }
}

function selectTab(tab: DrawerTab): void {
  activeTab.value = tab;
  void loadTab(tab);
}

function onMediaClick(item: TimelineItem): void {
  if (item.kind === "image" && item.media?.source) {
    emit("open-lightbox", item);
    return;
  }
  emit("jump-to-event", item.event_id);
}

function fileDisplayName(item: TimelineItem): string {
  const named = item.media?.filename?.trim();
  if (named) {
    return named;
  }
  const body = item.body?.trim();
  if (body) {
    return body;
  }
  return item.kind === "audio" ? "Audio clip" : "File";
}

function fileMetaLine(item: TimelineItem): string {
  const parts: string[] = [];
  const size = formatFileSize(item.media?.size);
  if (size) {
    parts.push(size);
  }
  const duration = formatDuration(item.media?.duration_ms);
  if (duration) {
    parts.push(duration);
  }
  const ts = formatTimestamp(item.ts);
  if (ts) {
    parts.push(ts);
  }
  return parts.join(" · ");
}

async function handleDownloadFile(item: TimelineItem): Promise<void> {
  const source = item.media?.source;
  if (!source || downloadingIds.value.has(item.event_id)) {
    return;
  }
  const next = new Set(downloadingIds.value);
  next.add(item.event_id);
  downloadingIds.value = next;
  try {
    await downloadMediaFile(source, fileDisplayName(item), item.media?.mime);
  } catch {
    showToast("Could not download file");
  } finally {
    const done = new Set(downloadingIds.value);
    done.delete(item.event_id);
    downloadingIds.value = done;
  }
}

function handleOpenLink(url: string): void {
  void openExternal(url).catch(() => {
    showToast("Could not open link");
  });
}

function memberToneStyle(member: ChatMember): { backgroundColor: string; color: string } {
  const tone = avatarToneIndex(member.id || member.name);
  return {
    backgroundColor: `var(--avatar-${tone}-bg)`,
    color: `var(--avatar-${tone}-fg)`,
  };
}

function memberDisplayName(member: ChatMember): string {
  return member.name?.trim() || member.username?.trim() || member.id;
}

function memberHandle(member: ChatMember): string {
  const username = member.username?.trim();
  if (username) {
    return username.startsWith("@") ? username : `@${username}`;
  }
  return member.id;
}

function onKeydown(event: KeyboardEvent): void {
  if (props.open && event.key === "Escape") {
    event.preventDefault();
    emit("close");
  }
}

watch(
  () => props.room.room_id,
  () => {
    resetStateForRoom();
    if (props.open) {
      void loadTab(activeTab.value);
    }
  },
);

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      window.addEventListener("keydown", onKeydown);
      void loadTab(activeTab.value);
    } else {
      window.removeEventListener("keydown", onKeydown);
    }
  },
  { immediate: true },
);

onUnmounted(() => {
  loadToken += 1;
  window.removeEventListener("keydown", onKeydown);
});
</script>

<template>
  <Transition name="meld-drawer">
    <div
      v-if="open"
      class="fixed inset-0 z-40 flex justify-end lg:static lg:inset-auto lg:z-auto lg:shrink-0"
    >
      <div
        class="fixed inset-0 bg-black/30 lg:hidden"
        aria-hidden="true"
        @click="emit('close')"
      />

      <aside
        role="complementary"
        aria-label="Chat info"
        class="meld-drawer-panel relative z-10 w-full sm:w-[320px] h-full border-l border-border bg-background flex flex-col shrink-0 pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)]"
      >
        <div class="h-14 px-4 border-b border-border flex items-center justify-between gap-2 shrink-0">
          <h2 class="text-[0.9375rem] font-semibold tracking-[-0.01em] text-foreground">
            Chat info
          </h2>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Close chat info"
            @click="emit('close')"
          >
            <HugeiconsIcon
              :icon="Cancel01Icon"
              :size="18"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </Button>
        </div>

        <div class="px-4 py-4 border-b border-border flex flex-col items-center gap-2.5 text-center shrink-0">
          <RoomAvatar
            :name="roomTitle"
            :room-id="room.room_id"
            :network="room.network"
            :avatar-url="room.avatar_url"
            :is-dm="room.is_dm"
            size="md"
            cutout="canvas"
          />
          <div class="min-w-0 w-full flex flex-col gap-0.5">
            <h3 class="text-[0.9375rem] font-semibold tracking-[-0.01em] text-foreground truncate">
              {{ roomTitle }}
            </h3>
            <p class="text-[0.75rem] text-muted-foreground truncate">
              {{ networkLabel(room.network) }}<template v-if="accountBadge"> · {{ accountBadge }}</template>
            </p>
          </div>

          <div class="mt-1 grid w-full grid-cols-4 gap-1.5">
            <button
              type="button"
              class="flex flex-col items-center justify-center gap-1 rounded-[10px] py-2 px-1 text-[0.6875rem] font-medium text-muted-foreground hover:bg-row-hover hover:text-foreground transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
              @click="emit('open-search')"
            >
              <HugeiconsIcon
                :icon="Search01Icon"
                :size="17"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <span>Search</span>
            </button>

            <button
              type="button"
              class="flex flex-col items-center justify-center gap-1 rounded-[10px] py-2 px-1 text-[0.6875rem] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
              :class="room.is_pinned ? 'bg-accent text-accent-text' : 'text-muted-foreground hover:bg-row-hover hover:text-foreground'"
              :aria-pressed="room.is_pinned"
              @click="emit('toggle-pin')"
            >
              <HugeiconsIcon
                :icon="room.is_pinned ? PinOffIcon : PinIcon"
                :size="17"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <span>{{ room.is_pinned ? "Unpin" : "Pin" }}</span>
            </button>

            <button
              type="button"
              class="flex flex-col items-center justify-center gap-1 rounded-[10px] py-2 px-1 text-[0.6875rem] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
              :class="room.is_muted ? 'bg-accent text-accent-text' : 'text-muted-foreground hover:bg-row-hover hover:text-foreground'"
              :aria-pressed="room.is_muted"
              @click="emit('toggle-mute')"
            >
              <HugeiconsIcon
                :icon="room.is_muted ? Notification01Icon : NotificationOff01Icon"
                :size="17"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <span>{{ room.is_muted ? "Unmute" : "Mute" }}</span>
            </button>

            <button
              type="button"
              class="flex flex-col items-center justify-center gap-1 rounded-[10px] py-2 px-1 text-[0.6875rem] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
              :class="room.is_archived ? 'bg-accent text-accent-text' : 'text-muted-foreground hover:bg-row-hover hover:text-foreground'"
              :aria-pressed="room.is_archived"
              @click="emit('toggle-archive')"
            >
              <HugeiconsIcon
                :icon="Archive01Icon"
                :size="17"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <span>{{ room.is_archived ? "Unarchive" : "Archive" }}</span>
            </button>
          </div>
        </div>

        <div
          role="tablist"
          aria-label="Shared content"
          class="flex items-center gap-1 border-b border-border px-3 py-2 shrink-0"
        >
          <button
            v-for="tab in tabs"
            :key="tab.id"
            type="button"
            role="tab"
            :aria-selected="activeTab === tab.id"
            class="flex-1 h-8 rounded-[8px] px-2 text-[0.75rem] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
            :class="
              activeTab === tab.id
                ? 'bg-accent text-accent-text'
                : 'text-muted-foreground hover:bg-row-hover hover:text-foreground'
            "
            @click="selectTab(tab.id)"
          >
            {{ tab.label }}
          </button>
        </div>

        <div class="flex-1 min-h-0 overflow-y-auto p-3">
          <div
            v-if="tabLoading[activeTab]"
            role="status"
            class="py-10 flex flex-col items-center justify-center gap-2 text-center"
          >
            <div class="h-5 w-5 animate-spin rounded-full border-2 border-border border-t-primary" />
            <span class="text-[0.75rem] text-muted-foreground">Loading…</span>
          </div>

          <div
            v-else-if="tabError[activeTab]"
            role="alert"
            class="rounded-[10px] border border-border bg-destructive-subtle px-3 py-3 text-[0.8125rem] text-destructive flex flex-col items-start gap-2"
          >
            <div class="flex items-start gap-2">
              <HugeiconsIcon
                :icon="AlertCircleIcon"
                :size="16"
                :stroke-width="1.75"
                class="shrink-0 mt-0.5"
                aria-hidden="true"
              />
              <span class="min-w-0 [overflow-wrap:anywhere]">{{ tabError[activeTab] }}</span>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              @click="loadTab(activeTab, true)"
            >
              Retry
            </Button>
          </div>

          <template v-else-if="activeTab === 'media'">
            <div
              v-if="mediaItems.length === 0"
              class="py-10 flex flex-col items-center justify-center gap-1.5 text-center text-muted-foreground"
            >
              <HugeiconsIcon
                :icon="Image01Icon"
                :size="22"
                :stroke-width="1.5"
                aria-hidden="true"
              />
              <p class="text-[0.8125rem] font-medium text-foreground">No shared media</p>
              <p class="text-[0.75rem]">Photos and videos in this chat appear here.</p>
            </div>

            <div v-else class="grid grid-cols-3 gap-1.5">
              <button
                v-for="item in mediaItems"
                :key="item.event_id"
                type="button"
                :aria-label="item.kind === 'video' ? 'Jump to video message' : 'Open photo'"
                class="group relative aspect-square w-full overflow-hidden rounded-[8px] border border-border bg-sidebar focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                @click="onMediaClick(item)"
              >
                <img
                  v-if="thumbs[item.event_id]"
                  :src="thumbs[item.event_id]"
                  alt=""
                  loading="lazy"
                  decoding="async"
                  class="h-full w-full object-cover transition-transform duration-150 group-hover:scale-[1.03]"
                />
                <span
                  v-else
                  class="flex h-full w-full items-center justify-center text-muted-foreground"
                  aria-hidden="true"
                >
                  <HugeiconsIcon
                    :icon="item.kind === 'video' ? PlayIcon : Image01Icon"
                    :size="18"
                    :stroke-width="1.6"
                  />
                </span>
                <span
                  v-if="item.kind === 'video'"
                  class="absolute inset-0 flex items-center justify-center bg-black/25 text-white"
                  aria-hidden="true"
                >
                  <span class="inline-flex h-7 w-7 items-center justify-center rounded-full bg-black/55">
                    <HugeiconsIcon
                      :icon="PlayIcon"
                      :size="13"
                      :stroke-width="2"
                    />
                  </span>
                </span>
              </button>
            </div>
          </template>

          <template v-else-if="activeTab === 'files'">
            <div
              v-if="fileItems.length === 0"
              class="py-10 flex flex-col items-center justify-center gap-1.5 text-center text-muted-foreground"
            >
              <HugeiconsIcon
                :icon="File01Icon"
                :size="22"
                :stroke-width="1.5"
                aria-hidden="true"
              />
              <p class="text-[0.8125rem] font-medium text-foreground">No shared files</p>
              <p class="text-[0.75rem]">Documents and audio files appear here.</p>
            </div>

            <div v-else class="flex flex-col gap-1">
              <div
                v-for="item in fileItems"
                :key="item.event_id"
                class="flex items-center gap-2 rounded-[10px] p-2 hover:bg-row-hover transition-colors"
              >
                <button
                  type="button"
                  class="flex flex-1 min-w-0 items-center gap-2.5 text-left focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring rounded-[6px]"
                  @click="emit('jump-to-event', item.event_id)"
                >
                  <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-[8px] border border-border bg-sidebar text-[0.625rem] font-semibold tracking-[0.02em] text-muted-foreground">
                    {{ shortMimeLabel(item.media?.mime, item.media?.filename) }}
                  </span>
                  <span class="min-w-0 flex-1 flex flex-col">
                    <span class="text-[0.8125rem] font-medium text-foreground truncate">
                      {{ fileDisplayName(item) }}
                    </span>
                    <span class="text-[0.6875rem] text-muted-foreground truncate tabular-nums">
                      {{ fileMetaLine(item) }}
                    </span>
                  </span>
                </button>
                <Button
                  v-if="item.media?.source"
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  :disabled="downloadingIds.has(item.event_id)"
                  aria-label="Download file"
                  @click="handleDownloadFile(item)"
                >
                  <HugeiconsIcon
                    :icon="Download01Icon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                </Button>
              </div>
            </div>
          </template>

          <template v-else-if="activeTab === 'links'">
            <div
              v-if="extractedLinks.length === 0"
              class="py-10 flex flex-col items-center justify-center gap-1.5 text-center text-muted-foreground"
            >
              <HugeiconsIcon
                :icon="Link01Icon"
                :size="22"
                :stroke-width="1.5"
                aria-hidden="true"
              />
              <p class="text-[0.8125rem] font-medium text-foreground">No shared links</p>
              <p class="text-[0.75rem]">Links shared in this chat appear here.</p>
            </div>

            <div v-else class="flex flex-col gap-1">
              <div
                v-for="link in extractedLinks"
                :key="link.key"
                class="flex items-start gap-2 rounded-[10px] p-2 hover:bg-row-hover transition-colors"
              >
                <button
                  type="button"
                  class="flex flex-1 min-w-0 flex-col items-start gap-0.5 text-left rounded-[6px] focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                  @click="handleOpenLink(link.url)"
                >
                  <span class="text-[0.8125rem] font-medium text-foreground truncate w-full">
                    {{ link.host }}
                  </span>
                  <span class="text-[0.75rem] text-accent-text truncate w-full">
                    {{ link.url }}
                  </span>
                  <span class="text-[0.6875rem] text-muted-foreground truncate w-full tabular-nums">
                    {{ link.sender }} · {{ formatTimestamp(link.ts) }}
                  </span>
                </button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Jump to message"
                  title="Jump to message"
                  @click="emit('jump-to-event', link.eventId)"
                >
                  <HugeiconsIcon
                    :icon="ArrowUpRight01Icon"
                    :size="15"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                </Button>
              </div>
            </div>
          </template>

          <template v-else-if="activeTab === 'members'">
            <div
              v-if="members.length === 0"
              class="py-10 flex flex-col items-center justify-center gap-1.5 text-center text-muted-foreground"
            >
              <HugeiconsIcon
                :icon="UserGroupIcon"
                :size="22"
                :stroke-width="1.5"
                aria-hidden="true"
              />
              <p class="text-[0.8125rem] font-medium text-foreground">No members listed</p>
              <p class="text-[0.75rem]">Member details are unavailable for this chat.</p>
            </div>

            <div v-else class="flex flex-col gap-1">
              <div
                v-for="member in members"
                :key="member.id"
                class="flex items-center gap-2.5 rounded-[10px] px-2 py-1.5"
              >
                <span
                  class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-[0.6875rem] font-semibold leading-none select-none"
                  :style="memberToneStyle(member)"
                  aria-hidden="true"
                >
                  {{ avatarInitials(memberDisplayName(member)) || "?" }}
                </span>
                <div class="min-w-0 flex-1 flex flex-col">
                  <span class="text-[0.8125rem] font-medium text-foreground truncate">
                    {{ memberDisplayName(member) }}
                  </span>
                  <span class="text-[0.6875rem] text-muted-foreground truncate">
                    {{ memberHandle(member) }}
                  </span>
                </div>
              </div>
            </div>
          </template>
        </div>
      </aside>
    </div>
  </Transition>
</template>
