<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from "vue";
import { useVirtualizer } from "@tanstack/vue-virtual";
import appIcon from "../../src-tauri/icons/icon.svg";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Archive01Icon from "@hugeicons/core-free-icons/Archive01Icon";
import MessagePreview02Icon from "@hugeicons/core-free-icons/MessagePreview02Icon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import FolderAddIcon from "@hugeicons/core-free-icons/FolderAddIcon";
import MoreHorizontalIcon from "@hugeicons/core-free-icons/MoreHorizontalIcon";
import Notification01Icon from "@hugeicons/core-free-icons/Notification01Icon";
import NotificationOff01Icon from "@hugeicons/core-free-icons/NotificationOff01Icon";
import PinIcon from "@hugeicons/core-free-icons/PinIcon";
import PinOffIcon from "@hugeicons/core-free-icons/PinOffIcon";
import Search01Icon from "@hugeicons/core-free-icons/Search01Icon";
import Settings01Icon from "@hugeicons/core-free-icons/Settings01Icon";
import TickDouble02Icon from "@hugeicons/core-free-icons/TickDouble02Icon";
import WhatsappIcon from "@hugeicons/core-free-icons/WhatsappIcon";
import RoomAvatar from "@/components/RoomAvatar.vue";
import { Button } from "@/components/ui/button";
import {
  ContextMenu,
  ContextMenuCheckboxItem,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuLabel,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "@/components/ui/context-menu";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Separator } from "@/components/ui/separator";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  filterRooms,
  formatTimestamp,
  networkIcon,
  networkLabel,
  parseNoticePresentation,
  type ViewFilter,
} from "@/lib/format";
import { engineStateMeta, useEngineAccounts } from "@/lib/engineAccounts";
import {
  SIDEBAR_DEFAULT,
  SIDEBAR_MAX,
  SIDEBAR_MIN,
  setSidebarWidth,
  sidebarWidth,
} from "@/lib/prefs";
import {
  engineCommand,
  type Folder,
  type Network,
  type RoomSummary,
  type SyncStateEvent,
} from "@/lib/ipc";
import { getDraft } from "@/stores/session";

const props = defineProps<{
  rooms: RoomSummary[];
  folders: Folder[];
  selectedRoomId: string | null;
  peekedRoomId?: string | null;
  syncState: SyncStateEvent;
  error: string | null;
  activeFilter: ViewFilter;
  searchQuery: string;
}>();

const emit = defineEmits<{
  (e: "select-room", roomId: string): void;
  (e: "peek-room", roomId: string): void;
  (e: "mark-read", roomId: string): void;
  (e: "update:activeFilter", filter: ViewFilter): void;
  (e: "update:searchQuery", query: string): void;
  (e: "toggle-pin", roomId: string): void;
  (e: "toggle-mute", roomId: string): void;
  (e: "toggle-archive", roomId: string): void;
  (e: "toggle-folder", folderId: string, roomId: string): void;
  (e: "open-categories"): void;
  (e: "open-accounts"): void;
  (e: "open-settings"): void;
  (e: "open-search", initialQuery?: string): void;
}>();

const isMacDesktop =
  typeof navigator !== "undefined" &&
  /Mac/i.test(navigator.platform || navigator.userAgent) &&
  !/iPhone|iPad|Android/i.test(navigator.userAgent);

const searchInput = ref<HTMLInputElement | null>(null);
const filterNav = ref<HTMLElement | null>(null);
const listScroller = ref<HTMLElement | null>(null);

let resizeStartX = 0;
let resizeStartW = 0;
let isResizing = false;

function onResizeMove(event: PointerEvent): void {
  if (!isResizing) {
    return;
  }
  setSidebarWidth(resizeStartW + (event.clientX - resizeStartX));
}

function stopResize(): void {
  if (!isResizing) {
    return;
  }
  isResizing = false;
  document.body.style.userSelect = "";
  window.removeEventListener("pointermove", onResizeMove);
  window.removeEventListener("pointerup", stopResize);
}

function startResize(event: PointerEvent): void {
  isResizing = true;
  resizeStartX = event.clientX;
  resizeStartW = sidebarWidth.value;
  document.body.style.userSelect = "none";
  window.addEventListener("pointermove", onResizeMove);
  window.addEventListener("pointerup", stopResize);
}

function onResizeKeydown(event: KeyboardEvent): void {
  if (event.key === "ArrowLeft") {
    event.preventDefault();
    setSidebarWidth(sidebarWidth.value - 16);
  } else if (event.key === "ArrowRight") {
    event.preventDefault();
    setSidebarWidth(sidebarWidth.value + 16);
  }
}

function onFilterWheel(event: WheelEvent): void {
  const el = filterNav.value;
  if (!el || el.scrollWidth <= el.clientWidth) {
    return;
  }
  if (Math.abs(event.deltaY) > Math.abs(event.deltaX)) {
    event.preventDefault();
    el.scrollLeft += event.deltaY;
  }
}

watch(
  () => props.activeFilter,
  () => {
    void nextTick(() =>
      filterNav.value
        ?.querySelector<HTMLElement>('[aria-pressed="true"]')
        ?.scrollIntoView({ block: "nearest", inline: "nearest" }),
    );
  },
);

onUnmounted(() => {
  stopResize();
});

const pillBaseClass =
  "relative inline-flex items-center gap-1.5 h-8 md:h-7 px-2.5 rounded-full text-[0.75rem] leading-none font-medium whitespace-nowrap shrink-0 transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 before:content-[''] before:absolute before:-inset-y-1.5 before:inset-x-0 md:before:hidden";
const pillInactiveClass =
  "bg-row-hover/80 border border-transparent text-muted-foreground hover:bg-row-hover hover:text-foreground";
const pillActiveStandardClass =
  "bg-primary text-primary-foreground border border-transparent";
const pillActiveNetworkClass =
  "network-chip border border-current/25 font-semibold";

const syncLabel = computed(() => {
  if (props.syncState.state === "running") {
    return "Synced";
  }
  if (props.syncState.state === "degraded") {
    return "Partial";
  }
  if (props.syncState.state === "error") {
    return "Error";
  }
  return "Offline";
});

const syncDotClass = computed(() => {
  if (props.syncState.state === "running") {
    return "bg-status-ok";
  }
  if (props.syncState.state === "degraded") {
    return "bg-status-warn";
  }
  if (props.syncState.state === "error") {
    return "bg-destructive";
  }
  return "bg-status-idle";
});

const activeRooms = computed(() =>
  props.rooms.filter((room) => !room.is_archived),
);
const activeRoomIds = computed(
  () => new Set(activeRooms.value.map((room) => room.room_id)),
);
const archivedCount = computed(
  () => props.rooms.filter((room) => room.is_archived).length,
);
const unreadCount = computed(
  () => activeRooms.value.filter((room) => room.unread_count > 0).length,
);

const networkTabs = computed<{ network: Network; label: string; count: number }[]>(
  () => {
    const counts: Record<Network, number> = {
      whatsapp: 0,
      telegram: 0,
    };
    for (const room of activeRooms.value) {
      counts[room.network] += 1;
    }
    return [
      { network: "whatsapp", label: "WhatsApp", count: counts.whatsapp },
      { network: "telegram", label: "Telegram", count: counts.telegram },
    ];
  },
);

const { whatsappAccounts, telegram } = useEngineAccounts();

const accountTabs = computed<
  { account: string; label: string; count: number }[]
>(() => {
  const map = new Map<string, { account: string; label: string; count: number }>();
  for (const entry of whatsappAccounts.value) {
    if (entry.state !== "connected") {
      continue;
    }
    map.set(entry.account, {
      account: entry.account,
      label: entry.label || entry.name || entry.id || entry.account,
      count: 0,
    });
  }
  for (const room of activeRooms.value) {
    if (room.network !== "whatsapp" || !room.account) {
      continue;
    }
    const tab =
      map.get(room.account) ??
      {
        account: room.account,
        label: room.account_label || room.account,
        count: 0,
      };
    tab.count += 1;
    map.set(room.account, tab);
  }
  return [...map.values()];
});

const hasMultipleWaAccounts = computed(() => accountTabs.value.length > 1);

const filteredRooms = computed(() =>
  filterRooms(props.rooms, props.folders, props.activeFilter, props.searchQuery),
);

function refreshStatus(): void {
  void engineCommand({ cmd: "status" }).catch(() => {});
}

const roomVirtualizerOptions = computed(() => ({
  count: filteredRooms.value.length,
  getScrollElement: () => listScroller.value,
  estimateSize: () => 64,
  getItemKey: (index: number) => filteredRooms.value[index]?.room_id ?? index,
  overscan: 8,
}));

const roomVirtualizer = useVirtualizer(roomVirtualizerOptions);
const virtualRoomRows = computed(() => roomVirtualizer.value.getVirtualItems());
const totalRoomsHeight = computed(() => roomVirtualizer.value.getTotalSize());

function isFilterActive(candidate: ViewFilter): boolean {
  const current = props.activeFilter;
  if (current.kind !== candidate.kind) {
    return false;
  }
  if (current.kind === "network" && candidate.kind === "network") {
    return current.network === candidate.network;
  }
  if (current.kind === "account" && candidate.kind === "account") {
    return current.account === candidate.account;
  }
  if (current.kind === "folder" && candidate.kind === "folder") {
    return current.folderId === candidate.folderId;
  }
  return true;
}

function folderActiveCount(folder: Folder): number {
  const ids = activeRoomIds.value;
  let count = 0;
  for (const roomId of folder.rooms) {
    if (ids.has(roomId)) {
      count += 1;
    }
  }
  return count;
}

function onSearchInput(event: Event): void {
  const target = event.target as HTMLInputElement;
  emit("update:searchQuery", target.value);
}

function clearSearch(): void {
  emit("update:searchQuery", "");
  searchInput.value?.focus();
}

function resetFilters(): void {
  emit("update:searchQuery", "");
  emit("update:activeFilter", { kind: "all" });
}

function roomDraftPreview(roomId: string): string {
  return roomId === props.selectedRoomId
    ? ""
    : getDraft(roomId).replace(/\s+/g, " ").trim();
}
</script>

<template>
  <aside
    aria-label="Chats"
    :style="{ '--sidebar-w': `${sidebarWidth}px` }"
    class="relative flex h-full min-h-0 w-full shrink-0 flex-col overflow-hidden bg-sidebar md:w-[var(--sidebar-w)] md:min-w-[240px] md:max-w-[420px] md:border-r md:border-border"
  >
    <div
      v-if="isMacDesktop"
      data-tauri-drag-region
      class="h-7 shrink-0"
    />

    <header
      data-tauri-drag-region
      class="flex h-[calc(56px+env(safe-area-inset-top))] shrink-0 items-center justify-between gap-2 pl-[calc(1rem+env(safe-area-inset-left))] pr-[calc(0.625rem+env(safe-area-inset-right))] pt-[env(safe-area-inset-top)] md:h-12 md:pl-4 md:pr-2.5 md:pt-0"
    >
      <div
        data-tauri-drag-region
        class="flex min-w-0 items-center gap-2 select-none"
      >
        <img
          :src="appIcon"
          alt=""
          class="h-5 w-5 shrink-0"
          aria-hidden="true"
        />
        <h1 class="text-[1.125rem] font-semibold leading-none tracking-[-0.025em] text-foreground">
          Meld
        </h1>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <button
              type="button"
              role="status"
              aria-live="polite"
              :title="syncState.detail || syncLabel"
              class="inline-flex shrink-0 items-center gap-1.5 rounded-full px-1.5 py-0.5 text-[0.75rem] font-medium leading-none text-muted-foreground transition-colors duration-150 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
              :class="syncState.state !== 'running' ? 'bg-row-hover px-2 py-1' : undefined"
            >
              <span
                class="h-[7px] w-[7px] shrink-0 rounded-full"
                :class="syncDotClass"
                aria-hidden="true"
              />
              <span>{{ syncLabel }}</span>
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" class="min-w-[220px]">
            <DropdownMenuLabel>Connections</DropdownMenuLabel>
            <DropdownMenuItem
              v-for="entry in whatsappAccounts"
              :key="entry.account"
              disabled
              class="flex items-center justify-between gap-2 opacity-100"
            >
              <span class="truncate text-[0.8125rem] text-foreground">
                {{ entry.label || entry.name || entry.id || "WhatsApp" }}
              </span>
              <span class="inline-flex shrink-0 items-center gap-1 text-[0.75rem] text-muted-foreground">
                <span
                  class="h-1.5 w-1.5 rounded-full"
                  :class="engineStateMeta(entry.state).dotClass"
                  aria-hidden="true"
                />
                <span>{{ engineStateMeta(entry.state).label }}</span>
              </span>
            </DropdownMenuItem>
            <DropdownMenuItem
              disabled
              class="flex items-center justify-between gap-2 opacity-100"
            >
              <span class="truncate text-[0.8125rem] text-foreground">
                Telegram
              </span>
              <span class="inline-flex shrink-0 items-center gap-1 text-[0.75rem] text-muted-foreground">
                <span
                  class="h-1.5 w-1.5 rounded-full"
                  :class="engineStateMeta(telegram.state).dotClass"
                  aria-hidden="true"
                />
                <span>{{ engineStateMeta(telegram.state).label }}</span>
              </span>
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem @select="refreshStatus">
              Refresh status
            </DropdownMenuItem>
            <DropdownMenuItem @select="emit('open-accounts')">
              Manage accounts
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      <div class="flex shrink-0 items-center gap-1">
        <Tooltip>
          <TooltipTrigger as-child>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Search messages"
              @click="emit('open-search', searchQuery)"
            >
              <HugeiconsIcon
                :icon="Search01Icon"
                :size="18"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </Button>
          </TooltipTrigger>
          <TooltipContent side="bottom">Search messages (Cmd+K)</TooltipContent>
        </Tooltip>

        <Tooltip>
          <TooltipTrigger as-child>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Settings"
              @click="emit('open-settings')"
            >
              <HugeiconsIcon
                :icon="Settings01Icon"
                :size="18"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </Button>
          </TooltipTrigger>
          <TooltipContent side="bottom">Settings (Cmd+,)</TooltipContent>
        </Tooltip>
      </div>
    </header>

    <div class="shrink-0 px-3 pb-2 pl-[calc(0.75rem+env(safe-area-inset-left))] pr-[calc(0.75rem+env(safe-area-inset-right))] md:px-3">
      <div
        role="search"
        class="relative flex items-center rounded-[10px] border border-transparent bg-search-bg transition-colors duration-150 hover:border-border has-[input:focus-visible]:border-ring has-[input:focus-visible]:bg-background has-[input:focus-visible]:outline-2 has-[input:focus-visible]:outline-offset-0 has-[input:focus-visible]:outline-ring/25"
      >
        <label for="room-search" class="sr-only">Filter chats</label>
        <HugeiconsIcon
          :icon="Search01Icon"
          :size="16"
          :stroke-width="1.75"
          class="pointer-events-none absolute left-3 text-muted-foreground"
          aria-hidden="true"
        />
        <input
          id="room-search"
          ref="searchInput"
          :value="searchQuery"
          type="search"
          autocomplete="off"
          placeholder="Filter chats"
          class="h-10 w-full bg-transparent pl-9 pr-9 sm:pr-14 text-[0.9375rem] text-foreground placeholder:text-muted-foreground focus-visible:outline-none md:h-[34px] md:text-[0.8125rem] [&::-webkit-search-cancel-button]:hidden"
          @input="onSearchInput"
        />
        <button
          v-if="searchQuery.length > 0"
          type="button"
          aria-label="Clear search"
          class="absolute right-1 inline-flex h-8 w-8 items-center justify-center rounded-[8px] text-muted-foreground transition-colors duration-150 hover:bg-muted hover:text-foreground before:absolute before:-inset-1.5 before:content-[''] md:h-6 md:w-6 md:before:hidden"
          @click="clearSearch"
        >
          <HugeiconsIcon
            :icon="Cancel01Icon"
            :size="15"
            :stroke-width="1.75"
            aria-hidden="true"
          />
        </button>
        <button
          v-else
          type="button"
          aria-label="Open quick switcher and search"
          title="Quick switcher & search (Cmd+K)"
          class="absolute right-1.5 hidden sm:inline-flex items-center rounded-[5px] border border-border/80 bg-background/70 px-1.5 py-0.5 text-[0.6875rem] font-medium leading-none text-muted-foreground transition-colors duration-150 hover:bg-background hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
          @click="emit('open-search', '')"
        >
          {{ isMacDesktop ? "⌘K" : "Ctrl K" }}
        </button>
      </div>
    </div>

    <nav
      ref="filterNav"
      aria-label="Chat filters"
      class="no-scrollbar filter-fade-x flex shrink-0 items-center gap-1.5 overflow-x-auto border-b border-border pb-2.5 pt-1 pl-[calc(0.75rem+env(safe-area-inset-left))] pr-6 md:pl-3 md:pr-6"
      @wheel="onFilterWheel"
    >
      <button
        type="button"
        :aria-pressed="isFilterActive({ kind: 'all' })"
        :class="[
          pillBaseClass,
          isFilterActive({ kind: 'all' })
            ? pillActiveStandardClass
            : pillInactiveClass,
        ]"
        @click="emit('update:activeFilter', { kind: 'all' })"
      >
        <span>All</span>
        <span class="font-normal tabular-nums">{{ activeRooms.length }}</span>
      </button>

      <button
        type="button"
        :aria-pressed="isFilterActive({ kind: 'unread' })"
        :class="[
          pillBaseClass,
          isFilterActive({ kind: 'unread' })
            ? pillActiveStandardClass
            : pillInactiveClass,
        ]"
        @click="emit('update:activeFilter', { kind: 'unread' })"
      >
        <span>Unread</span>
        <span v-if="unreadCount > 0" class="font-normal tabular-nums">
          {{ unreadCount }}
        </span>
      </button>

      <button
        v-for="tab in networkTabs"
        :key="tab.network"
        type="button"
        :data-network="
          isFilterActive({ kind: 'network', network: tab.network })
            ? tab.network
            : undefined
        "
        :aria-pressed="isFilterActive({ kind: 'network', network: tab.network })"
        :class="[
          pillBaseClass,
          isFilterActive({ kind: 'network', network: tab.network })
            ? pillActiveNetworkClass
            : pillInactiveClass,
        ]"
        @click="
          emit('update:activeFilter', { kind: 'network', network: tab.network })
        "
      >
        <HugeiconsIcon
          :icon="networkIcon(tab.network)"
          :size="13"
          :stroke-width="1.85"
          class="shrink-0"
          aria-hidden="true"
        />
        <span>{{ tab.label }}</span>
        <span class="font-normal tabular-nums">{{ tab.count }}</span>
      </button>

      <template v-if="hasMultipleWaAccounts">
        <button
          v-for="tab in accountTabs"
          :key="tab.account"
          type="button"
          :data-network="
            isFilterActive({ kind: 'account', account: tab.account })
              ? 'whatsapp'
              : undefined
          "
          :aria-pressed="isFilterActive({ kind: 'account', account: tab.account })"
          :class="[
            pillBaseClass,
            isFilterActive({ kind: 'account', account: tab.account })
              ? pillActiveNetworkClass
              : pillInactiveClass,
          ]"
          @click="
            emit('update:activeFilter', { kind: 'account', account: tab.account })
          "
        >
          <HugeiconsIcon
            :icon="WhatsappIcon"
            :size="13"
            :stroke-width="1.85"
            class="shrink-0"
            aria-hidden="true"
          />
          <span class="max-w-[9rem] truncate">{{ tab.label }}</span>
          <span class="font-normal tabular-nums">{{ tab.count }}</span>
        </button>
      </template>

      <button
        type="button"
        :aria-pressed="isFilterActive({ kind: 'archived' })"
        :class="[
          pillBaseClass,
          isFilterActive({ kind: 'archived' })
            ? pillActiveStandardClass
            : pillInactiveClass,
        ]"
        @click="emit('update:activeFilter', { kind: 'archived' })"
      >
        <span>Archived</span>
        <span v-if="archivedCount > 0" class="font-normal tabular-nums">
          {{ archivedCount }}
        </span>
      </button>

      <template v-if="folders.length > 0">
        <Separator orientation="vertical" class="mx-0.5 h-4 shrink-0" />
        <button
          v-for="folder in folders"
          :key="folder.id"
          type="button"
          :aria-pressed="isFilterActive({ kind: 'folder', folderId: folder.id })"
          :class="[
            pillBaseClass,
            isFilterActive({ kind: 'folder', folderId: folder.id })
              ? pillActiveStandardClass
              : pillInactiveClass,
          ]"
          @click="
            emit('update:activeFilter', { kind: 'folder', folderId: folder.id })
          "
        >
          <span>{{ folder.name }}</span>
          <span class="font-normal tabular-nums">
            {{ folderActiveCount(folder) }}
          </span>
        </button>
      </template>
    </nav>

    <div
      v-if="error"
      role="alert"
      class="mx-3 mt-2.5 flex shrink-0 items-start gap-2 rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] leading-[1.4] text-destructive"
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

    <section
      v-if="rooms.length === 0 && syncState.state === 'error'"
      role="alert"
      class="flex flex-1 flex-col items-center justify-center gap-1.5 px-6 py-8 text-center"
    >
      <p class="text-[0.875rem] font-semibold text-foreground">
        Could not load chats
      </p>
      <p class="max-w-[240px] text-[0.8125rem] leading-[1.4] text-muted-foreground [overflow-wrap:anywhere]">
        {{ syncState.detail || "Check your connection and try again." }}
      </p>
    </section>

    <section
      v-else-if="rooms.length === 0 && syncState.state !== 'running'"
      role="status"
      aria-live="polite"
      class="flex flex-1 flex-col items-center justify-center gap-1.5 px-6 py-8 text-center"
    >
      <p class="text-[0.875rem] font-semibold text-foreground">
        Syncing chats…
      </p>
      <p class="max-w-[240px] text-[0.8125rem] leading-[1.4] text-muted-foreground">
        Connecting to your accounts.
      </p>
    </section>

    <section
      v-else-if="rooms.length === 0 && syncState.state === 'running'"
      class="flex flex-1 flex-col items-center justify-center gap-3 px-6 py-8 text-center"
    >
      <div class="space-y-1">
        <p class="text-[0.875rem] font-semibold text-foreground">No chats yet</p>
        <p class="max-w-[240px] text-[0.8125rem] leading-[1.4] text-muted-foreground">
          Link WhatsApp or Telegram to bring your conversations here.
        </p>
      </div>
      <Button
        type="button"
        variant="outline"
        size="sm"
        @click="emit('open-accounts')"
      >
        Manage accounts
      </Button>
    </section>

    <section
      v-else-if="filteredRooms.length === 0"
      class="flex flex-1 flex-col items-center justify-center gap-3 px-6 py-8 text-center"
    >
      <p class="text-[0.875rem] font-medium text-foreground">
        No chats match this view.
      </p>
      <div class="flex flex-wrap items-center justify-center gap-2">
        <Button
          v-if="searchQuery.trim().length > 0"
          type="button"
          size="sm"
          @click="emit('open-search', searchQuery)"
        >
          Search messages
        </Button>
        <Button type="button" variant="outline" size="sm" @click="resetFilters">
          Reset filters
        </Button>
      </div>
    </section>

    <div
      v-else
      ref="listScroller"
      class="flex-1 overflow-x-hidden overflow-y-auto overscroll-y-contain px-2 py-2 pb-[calc(0.75rem+env(safe-area-inset-bottom))] pl-[calc(0.5rem+env(safe-area-inset-left))] pr-[calc(0.5rem+env(safe-area-inset-right))] md:px-2"
    >
      <ul
        class="relative w-full"
        :style="{ height: `${totalRoomsHeight}px` }"
      >
        <template v-for="vRow in virtualRoomRows" :key="String(vRow.key)">
          <ContextMenu
            v-for="room in filteredRooms[vRow.index] ? [filteredRooms[vRow.index]!] : []"
            :key="room.room_id"
          >
            <ContextMenuTrigger as-child>
              <li
                class="group absolute left-0 top-0 flex w-full items-center rounded-[11px] transition-colors duration-150"
                :style="{ transform: `translateY(${vRow.start}px)` }"
                :class="[
                  room.room_id === selectedRoomId
                    ? 'bg-accent'
                    : 'hover:bg-row-hover active:bg-row-hover/90',
                  room.room_id === peekedRoomId
                    ? 'ring-1 ring-inset ring-accent-text/40'
                    : '',
                ]"
              >
            <button
              type="button"
              :aria-current="
                room.room_id === selectedRoomId ? 'true' : undefined
              "
              class="flex min-w-0 flex-1 items-center gap-3 rounded-[10px] px-2 py-2.5 pr-12 text-left transition-transform duration-150 motion-safe:active:scale-[0.985] focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring md:pr-2 [@media(hover:none)]:pr-12"
              @click.exact="emit('select-room', room.room_id)"
              @click.alt="emit('peek-room', room.room_id)"
            >
              <RoomAvatar
                :name="room.name || room.room_id"
                :room-id="room.room_id"
                :network="room.network"
                :avatar-url="room.avatar_url"
                :is-dm="room.is_dm"
                size="md"
                cutout="sidebar"
              />

              <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                <span class="flex min-w-0 items-center justify-between gap-2">
                  <span
                    class="min-w-0 flex-1 truncate text-[0.875rem] leading-[1.3] tracking-[-0.008em] text-foreground"
                    :class="
                      room.unread_count > 0 || room.room_id === selectedRoomId
                        ? 'font-semibold'
                        : 'font-medium'
                    "
                  >
                    {{ room.name || room.room_id }}
                  </span>
                  <span class="sr-only">{{ networkLabel(room.network) }}</span>
                  <span class="flex shrink-0 items-center gap-1">
                    <Transition name="meld-pop">
                      <HugeiconsIcon
                        v-if="room.is_pinned"
                        :icon="PinIcon"
                        :size="13"
                        :stroke-width="1.75"
                        class="text-muted-foreground"
                        aria-hidden="true"
                      />
                    </Transition>
                    <span v-if="room.is_pinned" class="sr-only">Pinned</span>
                    <Transition name="meld-pop">
                      <HugeiconsIcon
                        v-if="room.is_muted"
                        :icon="NotificationOff01Icon"
                        :size="13"
                        :stroke-width="1.75"
                        class="text-muted-foreground"
                        aria-hidden="true"
                      />
                    </Transition>
                    <span v-if="room.is_muted" class="sr-only">Muted</span>
                    <time
                      v-if="room.last_ts"
                      class="shrink-0 text-[0.75rem] leading-none text-muted-foreground tabular-nums"
                    >
                      {{ formatTimestamp(room.last_ts) }}
                    </time>
                  </span>
                </span>

                <span
                  class="flex min-h-[1.25rem] min-w-0 items-center justify-between gap-2"
                >
                  <span
                    class="flex min-w-0 flex-1 items-center gap-1 text-[0.8125rem] leading-[1.35] text-muted-foreground"
                  >
                    <template v-if="roomDraftPreview(room.room_id)">
                      <span class="shrink-0 font-medium text-accent-text">Draft:</span>
                      <span class="min-w-0 truncate">{{ roomDraftPreview(room.room_id) }}</span>
                    </template>
                    <template v-else>
                      <HugeiconsIcon
                        v-if="parseNoticePresentation(room.last_preview).icon"
                        :icon="parseNoticePresentation(room.last_preview).icon!"
                        :size="13"
                        :stroke-width="1.8"
                        class="shrink-0"
                        :class="
                          parseNoticePresentation(room.last_preview).tone === 'error'
                            ? 'text-destructive'
                            : undefined
                        "
                        aria-hidden="true"
                      />
                      <span class="min-w-0 truncate">
                        {{ parseNoticePresentation(room.last_preview).text }}
                      </span>
                    </template>
                  </span>
                  <span
                    v-if="hasMultipleWaAccounts && room.network === 'whatsapp' && room.account_label"
                    :title="room.account_label"
                    class="inline-flex max-w-[8.5rem] shrink-0 items-center rounded-full border border-border px-1.5 py-0.5 text-[0.625rem] font-medium leading-none text-muted-foreground"
                  >
                    <span class="truncate">{{ room.account_label }}</span>
                  </span>
                  <span
                    v-if="room.unread_count > 0"
                    class="inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded-full px-1.5 text-[0.6875rem] font-semibold leading-none tabular-nums transition-opacity duration-150 md:group-hover:opacity-0 md:group-focus-within:opacity-0 md:group-has-[[data-state=open]]:opacity-0 [@media(hover:none)]:opacity-100"
                    :class="
                      room.is_muted
                        ? 'bg-muted text-muted-foreground'
                        : 'bg-primary text-primary-foreground'
                    "
                  >
                    {{ room.unread_count }}
                    <span class="sr-only">unread</span>
                  </span>
                </span>
              </span>
            </button>

            <DropdownMenu>
              <DropdownMenuTrigger as-child>
                <button
                  type="button"
                  :aria-label="`Chat actions for ${room.name || room.room_id}`"
                  class="absolute right-1 top-1/2 -translate-y-1/2 inline-flex h-11 w-11 items-center justify-center rounded-[8px] text-muted-foreground opacity-100 transition-opacity duration-150 hover:bg-muted hover:text-foreground focus-visible:opacity-100 data-[state=open]:opacity-100 md:top-auto md:bottom-2 md:right-2 md:h-6 md:w-6 md:translate-y-0 md:rounded-[6px] md:shadow-raised md:opacity-0 md:group-hover:opacity-100 md:group-focus-within:opacity-100 [@media(hover:none)]:bottom-auto [@media(hover:none)]:right-1 [@media(hover:none)]:top-1/2 [@media(hover:none)]:h-11 [@media(hover:none)]:w-11 [@media(hover:none)]:-translate-y-1/2 [@media(hover:none)]:opacity-100"
                  :class="
                    room.room_id === selectedRoomId
                      ? 'md:bg-accent'
                      : 'md:bg-row-hover'
                  "
                >
                  <HugeiconsIcon
                    :icon="MoreHorizontalIcon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" class="w-52">
                <DropdownMenuItem @select="emit('peek-room', room.room_id)">
                  <HugeiconsIcon
                    :icon="MessagePreview02Icon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Preview without reading</span>
                </DropdownMenuItem>
                <DropdownMenuItem
                  v-if="room.unread_count > 0"
                  @select="emit('mark-read', room.room_id)"
                >
                  <HugeiconsIcon
                    :icon="TickDouble02Icon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Mark as read</span>
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem @select="emit('toggle-pin', room.room_id)">
                  <HugeiconsIcon
                    :icon="room.is_pinned ? PinOffIcon : PinIcon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>{{ room.is_pinned ? "Unpin chat" : "Pin chat" }}</span>
                </DropdownMenuItem>
                <DropdownMenuItem @select="emit('toggle-mute', room.room_id)">
                  <HugeiconsIcon
                    :icon="
                      room.is_muted ? Notification01Icon : NotificationOff01Icon
                    "
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>{{
                    room.is_muted ? "Unmute chat" : "Mute chat"
                  }}</span>
                </DropdownMenuItem>
                <DropdownMenuItem
                  @select="emit('toggle-archive', room.room_id)"
                >
                  <HugeiconsIcon
                    :icon="Archive01Icon"
                    :size="16"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>{{
                    room.is_archived ? "Unarchive chat" : "Archive chat"
                  }}</span>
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
                  :model-value="folder.rooms.includes(room.room_id)"
                  @select.prevent
                  @update:model-value="
                    emit('toggle-folder', folder.id, room.room_id)
                  "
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
          </li>
        </ContextMenuTrigger>

        <ContextMenuContent class="w-52">
          <ContextMenuItem @select="emit('peek-room', room.room_id)">
            <HugeiconsIcon
              :icon="MessagePreview02Icon"
              :size="16"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>Preview without reading</span>
          </ContextMenuItem>
          <ContextMenuItem
            v-if="room.unread_count > 0"
            @select="emit('mark-read', room.room_id)"
          >
            <HugeiconsIcon
              :icon="TickDouble02Icon"
              :size="16"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>Mark as read</span>
          </ContextMenuItem>
          <ContextMenuSeparator />
          <ContextMenuItem @select="emit('toggle-pin', room.room_id)">
            <HugeiconsIcon
              :icon="room.is_pinned ? PinOffIcon : PinIcon"
              :size="16"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>{{ room.is_pinned ? "Unpin chat" : "Pin chat" }}</span>
          </ContextMenuItem>
          <ContextMenuItem @select="emit('toggle-mute', room.room_id)">
            <HugeiconsIcon
              :icon="room.is_muted ? Notification01Icon : NotificationOff01Icon"
              :size="16"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>{{ room.is_muted ? "Unmute chat" : "Mute chat" }}</span>
          </ContextMenuItem>
          <ContextMenuItem @select="emit('toggle-archive', room.room_id)">
            <HugeiconsIcon
              :icon="Archive01Icon"
              :size="16"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>{{
              room.is_archived ? "Unarchive chat" : "Archive chat"
            }}</span>
          </ContextMenuItem>

          <ContextMenuSeparator />
          <ContextMenuLabel>Categories</ContextMenuLabel>

          <div
            v-if="folders.length === 0"
            role="presentation"
            class="px-2.5 py-1.5 text-[0.75rem] text-muted-foreground"
          >
            No categories yet
          </div>
          <ContextMenuCheckboxItem
            v-for="folder in folders"
            :key="folder.id"
            :model-value="folder.rooms.includes(room.room_id)"
            @select.prevent
            @update:model-value="emit('toggle-folder', folder.id, room.room_id)"
          >
            <span class="truncate">{{ folder.name }}</span>
          </ContextMenuCheckboxItem>

          <ContextMenuSeparator />
          <ContextMenuItem variant="accent" @select="emit('open-categories')">
            <HugeiconsIcon
              :icon="FolderAddIcon"
              :size="16"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>Manage categories</span>
          </ContextMenuItem>
            </ContextMenuContent>
          </ContextMenu>
        </template>
      </ul>
    </div>

    <div
      role="separator"
      aria-orientation="vertical"
      aria-label="Resize sidebar"
      :aria-valuenow="sidebarWidth"
      :aria-valuemin="SIDEBAR_MIN"
      :aria-valuemax="SIDEBAR_MAX"
      tabindex="0"
      class="hidden md:block absolute right-0 top-0 bottom-0 z-20 w-1.5 cursor-col-resize select-none transition-colors hover:bg-ring/35 active:bg-ring/50"
      @pointerdown.prevent="startResize"
      @dblclick="setSidebarWidth(SIDEBAR_DEFAULT)"
      @keydown="onResizeKeydown"
    />
  </aside>
</template>
