<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref, watch } from "vue";
import ChatPane from "@/components/ChatPane.vue";
import LoginView from "@/components/LoginView.vue";
import RoomList from "@/components/RoomList.vue";
import type { SettingsTab } from "@/components/SettingsModal.vue";
import ToastHost from "@/components/ToastHost.vue";

const RoomPeek = defineAsyncComponent(() => import("@/components/RoomPeek.vue"));
const SearchModal = defineAsyncComponent(() => import("@/components/SearchModal.vue"));
const SettingsModal = defineAsyncComponent(() => import("@/components/SettingsModal.vue"));
import { Button } from "@/components/ui/button";
import { TooltipProvider } from "@/components/ui/tooltip";
import { useEngineAccounts } from "@/lib/engineAccounts";
import { filterRooms, type ViewFilter } from "@/lib/format";
import { exportDiagnostics, openExternal, type RoomSummary, type SearchHit } from "@/lib/ipc";
import {
  notifyNewMessages,
  resetNotifications,
  startNotifications,
} from "@/lib/notifications";
import { useTheme } from "@/lib/theme";
import { showToast } from "@/lib/toast";
import { useSessionStore } from "@/stores/session";

const {
  session,
  rooms,
  folders,
  syncState,
  booting,
  startupFailure,
  submitting,
  error,
  selectedRoomId,
  selectedRoom,
  timelineItems,
  typingUsers,
  timelineLoading,
  paginating,
  reachedStart,
  sending,
  highlightEventId,
  searchAnchor,
  jumpToLatest,
  bootstrap,
  completeOnboarding,
  signOut,
  selectRoom,
  clearSelectedRoom,
  clearHighlightEvent,
  loadOlderMessages,
  sendMessage,
  sendAttachment,
  sendVoiceNote,
  toggleReaction,
  editMessage,
  deleteMessage,
  retryMessageSend,
  cancelMessageSend,
  sendTypingNotice,
  markRoomRead,
  togglePin,
  toggleArchive,
  toggleMute,
  createFolder,
  renameFolder,
  deleteFolder,
  toggleRoomInFolder,
} = useSessionStore();

const { theme, setTheme, cycleTheme } = useTheme();
const { whatsappAccounts } = useEngineAccounts();

const searchQuery = ref("");
const activeFilter = ref<ViewFilter>({ kind: "all" });
const showSettingsModal = ref(false);
const settingsTab = ref<SettingsTab>("general");
const peekedRoom = ref<RoomSummary | null>(null);
const showSearchModal = ref(false);
const searchInitialQuery = ref("");
const searchScopedRoom = ref<RoomSummary | null>(null);
const inChatSearchOpen = ref(false);
const inChatSearchFocusTick = ref(0);

const multiWhatsApp = computed(() => {
  const accounts = new Set<string>();
  for (const acc of whatsappAccounts.value) {
    if (acc.state === "connected" && acc.account) {
      accounts.add(acc.account);
    }
  }
  for (const room of rooms.value) {
    if (room.network === "whatsapp" && room.account) {
      accounts.add(room.account);
    }
  }
  return accounts.size > 1;
});
const exportingDiagnostics = ref(false);
const diagnosticsPath = ref("");
const diagnosticsError = ref("");
const copiedDataPath = ref(false);

let copiedDataPathTimer: number | null = null;
let cleanupBootstrap: (() => void) | null = null;
let stopNotifications: (() => void) | null = null;
let unmounted = false;

watch(rooms, (next) => {
  void notifyNewMessages(next, selectedRoomId.value, multiWhatsApp.value).catch(() => {});
});

watch(session, (next) => {
  if (!next) {
    resetNotifications();
  }
});

watch(selectedRoomId, () => {
  inChatSearchOpen.value = false;
});

function openPeek(roomId: string): void {
  if (roomId === selectedRoomId.value) {
    return;
  }
  peekedRoom.value = rooms.value.find((room) => room.room_id === roomId) ?? null;
}

function openPeekRoom(roomId: string): void {
  peekedRoom.value = null;
  void selectRoom(roomId);
}

function openSettings(tab: SettingsTab = "general"): void {
  settingsTab.value = tab;
  showSettingsModal.value = true;
}

function openUniversalSearch(initial?: string, scoped: RoomSummary | null = null): void {
  searchInitialQuery.value = initial ?? "";
  searchScopedRoom.value = scoped;
  showSearchModal.value = true;
}

function handleSelectSearchHit(hit: SearchHit): void {
  void selectRoom(hit.room_id, hit.event_id);
}

function handleSelectSearchRoom(roomId: string): void {
  void selectRoom(roomId);
}

function jumpToNextUnread(): void {
  const unmuted = rooms.value.filter(
    (r) => !r.is_archived && !r.is_muted && r.unread_count > 0,
  );
  const unread =
    unmuted.length > 0
      ? unmuted
      : rooms.value.filter((r) => !r.is_archived && r.unread_count > 0);
  if (unread.length === 0) {
    showToast("No unread chats");
    return;
  }
  const currentIdx = selectedRoomId.value
    ? unread.findIndex((r) => r.room_id === selectedRoomId.value)
    : -1;
  const target = unread[(currentIdx + 1) % unread.length];
  if (target) {
    void selectRoom(target.room_id);
  }
}

function stepVisibleRoom(delta: -1 | 1): void {
  const visible = filterRooms(
    rooms.value,
    folders.value,
    activeFilter.value,
    searchQuery.value,
  );
  if (visible.length === 0) {
    return;
  }
  const currentIdx = selectedRoomId.value
    ? visible.findIndex((r) => r.room_id === selectedRoomId.value)
    : -1;
  const nextIdx =
    currentIdx < 0
      ? delta > 0
        ? 0
        : visible.length - 1
      : (currentIdx + delta + visible.length) % visible.length;
  const target = visible[nextIdx];
  if (target) {
    void selectRoom(target.room_id);
  }
}

function onGlobalKeydown(event: KeyboardEvent): void {
  if (!session.value) {
    return;
  }
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
    event.preventDefault();
    openUniversalSearch(searchQuery.value, null);
    return;
  }
  if (
    (event.metaKey || event.ctrlKey) &&
    !event.shiftKey &&
    event.key.toLowerCase() === "f"
  ) {
    event.preventDefault();
    if (selectedRoom.value) {
      inChatSearchOpen.value = true;
      inChatSearchFocusTick.value += 1;
    } else {
      document.getElementById("room-search")?.focus();
    }
    return;
  }
  if (
    (event.metaKey || event.ctrlKey) &&
    event.shiftKey &&
    event.key.toLowerCase() === "u"
  ) {
    event.preventDefault();
    jumpToNextUnread();
    return;
  }
  if ((event.metaKey || event.ctrlKey) && event.key === ",") {
    event.preventDefault();
    openSettings("general");
    return;
  }
  if (
    (event.metaKey || event.ctrlKey) &&
    !event.shiftKey &&
    !event.altKey &&
    !showSettingsModal.value &&
    !showSearchModal.value &&
    !peekedRoom.value
  ) {
    const filterMap: Record<string, ViewFilter> = {
      "1": { kind: "all" },
      "2": { kind: "unread" },
      "3": { kind: "network", network: "whatsapp" },
      "4": { kind: "network", network: "telegram" },
      "5": { kind: "archived" },
    };
    const nextFilter = filterMap[event.key];
    if (nextFilter) {
      event.preventDefault();
      activeFilter.value = nextFilter;
      return;
    }
  }
  if (
    event.altKey &&
    !event.metaKey &&
    !event.ctrlKey &&
    !showSettingsModal.value &&
    !showSearchModal.value &&
    !peekedRoom.value
  ) {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      stepVisibleRoom(1);
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      stepVisibleRoom(-1);
    }
  }
}

function onDocumentClick(event: MouseEvent): void {
  const anchor = (event.target as Element | null)?.closest<HTMLAnchorElement>("a[target=_blank]");
  if (!anchor || !anchor.href) {
    return;
  }
  event.preventDefault();
  void openExternal(anchor.href).catch(() => {});
}

onMounted(() => {
  cleanupBootstrap = bootstrap();
  window.addEventListener("keydown", onGlobalKeydown);
  document.addEventListener("click", onDocumentClick);
  void startNotifications((roomId) => void selectRoom(roomId))
    .then((stop) => {
      if (unmounted) {
        stop();
      } else {
        stopNotifications = stop;
      }
    })
    .catch(() => {});
});

onUnmounted(() => {
  unmounted = true;
  stopNotifications?.();
  stopNotifications = null;
  window.removeEventListener("keydown", onGlobalKeydown);
  document.removeEventListener("click", onDocumentClick);
  cleanupBootstrap?.();
  cleanupBootstrap = null;
  if (copiedDataPathTimer !== null) {
    window.clearTimeout(copiedDataPathTimer);
    copiedDataPathTimer = null;
  }
});

async function handleExportDiagnostics(): Promise<void> {
  if (exportingDiagnostics.value) {
    return;
  }
  exportingDiagnostics.value = true;
  diagnosticsError.value = "";
  try {
    diagnosticsPath.value = await exportDiagnostics();
  } catch {
    diagnosticsError.value = "Could not export diagnostics.";
  } finally {
    exportingDiagnostics.value = false;
  }
}

async function copyDataPath(): Promise<void> {
  if (!startupFailure.value) {
    return;
  }
  try {
    await navigator.clipboard.writeText(startupFailure.value.data_dir);
    copiedDataPath.value = true;
    if (copiedDataPathTimer !== null) {
      window.clearTimeout(copiedDataPathTimer);
    }
    copiedDataPathTimer = window.setTimeout(() => {
      copiedDataPath.value = false;
      copiedDataPathTimer = null;
    }, 2000);
  } catch {
  }
}

async function handleDeleteFolder(folderId: string): Promise<void> {
  if (
    activeFilter.value.kind === "folder" &&
    activeFilter.value.folderId === folderId
  ) {
    activeFilter.value = { kind: "all" };
  }
  await deleteFolder(folderId);
}
</script>

<template>
  <TooltipProvider :delay-duration="350">
    <main
      v-if="startupFailure"
      class="min-h-[100dvh] bg-sidebar grid place-items-center p-6 safe-top safe-bottom safe-x"
    >
      <div class="max-w-md text-center" role="alert">
        <h1 class="text-[1.0625rem] font-semibold tracking-[-0.02em] text-foreground">
          Meld couldn't start
        </h1>
        <p class="mt-2 text-[0.875rem] text-destructive [overflow-wrap:anywhere]">
          {{ startupFailure.message }}
        </p>
        <p class="mt-3 text-[0.75rem] text-muted-foreground">
          Data folder
        </p>
        <p class="mt-1 font-mono text-[0.75rem] text-foreground [overflow-wrap:anywhere]">
          {{ startupFailure.data_dir }}
        </p>
        <div class="mt-4 flex flex-wrap items-center justify-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            :disabled="exportingDiagnostics"
            @click="handleExportDiagnostics"
          >
            Export diagnostics
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            @click="copyDataPath"
          >
            {{ copiedDataPath ? "Copied" : "Copy data path" }}
          </Button>
        </div>
        <p
          v-if="diagnosticsPath"
          class="mt-2 font-mono text-[0.6875rem] text-muted-foreground [overflow-wrap:anywhere]"
        >
          Saved to {{ diagnosticsPath }}
        </p>
        <p
          v-else-if="diagnosticsError"
          class="mt-2 text-[0.75rem] text-destructive"
          role="status"
        >
          {{ diagnosticsError }}
        </p>
        <p class="mt-4 text-[0.8125rem] text-muted-foreground">
          Your messages are still on disk. Reopen Meld; if this repeats, copy
          that folder somewhere safe before reinstalling.
        </p>
      </div>
    </main>

    <main
      v-else-if="booting"
      class="min-h-[100dvh] bg-sidebar grid place-items-center p-6 safe-top safe-bottom safe-x"
    >
      <div class="text-center" role="status" aria-live="polite">
        <h1 class="text-[1.0625rem] font-semibold tracking-[-0.02em] text-foreground">
          Meld
        </h1>
        <p class="mt-1.5 text-[0.875rem] text-muted-foreground">
          Restoring session…
        </p>
      </div>
    </main>

    <LoginView
      v-else-if="!session"
      :submitting="submitting"
      :error="error"
      :theme="theme"
      @complete="completeOnboarding"
      @cycle-theme="cycleTheme"
    />

    <div
      v-else
      class="relative h-[100dvh] w-full flex overflow-hidden bg-background"
    >
      <RoomList
        class="meld-pane-transition md:translate-x-0"
        :class="
          selectedRoom
            ? '-translate-x-[18%] pointer-events-none md:pointer-events-auto'
            : 'translate-x-0'
        "
        :rooms="rooms"
        :folders="folders"
        :selected-room-id="selectedRoomId"
        :peeked-room-id="peekedRoom?.room_id ?? null"
        :sync-state="syncState"
        :error="error"
        v-model:active-filter="activeFilter"
        v-model:search-query="searchQuery"
        @select-room="selectRoom"
        @peek-room="openPeek"
        @toggle-pin="togglePin"
        @toggle-mute="toggleMute"
        @toggle-archive="toggleArchive"
        @mark-read="markRoomRead"
        @toggle-folder="toggleRoomInFolder"
        @open-categories="openSettings('categories')"
        @open-accounts="openSettings('accounts')"
        @open-settings="openSettings('general')"
        @open-search="openUniversalSearch"
      />

      <div
        aria-hidden="true"
        class="pointer-events-none fixed inset-0 z-10 bg-black/20 transition-opacity duration-200 md:hidden"
        :class="selectedRoom ? 'opacity-100' : 'opacity-0'"
      />

      <main
        class="meld-pane-transition absolute inset-0 z-20 flex flex-1 min-w-0 min-h-0 flex-row bg-background md:static md:z-auto md:translate-x-0"
        :class="
          selectedRoom
            ? 'translate-x-0'
            : 'translate-x-full pointer-events-none md:pointer-events-auto'
        "
      >
        <ChatPane
          :room="selectedRoom"
          :rooms="rooms"
          :items="timelineItems"
          :highlight-event-id="highlightEventId"
          :search-active="searchAnchor?.roomId === selectedRoomId"
          :show-account-badge="multiWhatsApp"
          :typing-users="typingUsers"
          :sync-state="syncState"
          :folders="folders"
          :loading="timelineLoading"
          :paginating="paginating"
          :reached-start="reachedStart"
          :sending="sending"
          :error="error"
          v-model:in-chat-search-open="inChatSearchOpen"
          :in-chat-search-focus-tick="inChatSearchFocusTick"
          @back="clearSelectedRoom"
          @send="sendMessage"
          @send-media="sendAttachment"
          @send-voice="sendVoiceNote"
          @react="toggleReaction"
          @edit="editMessage"
          @delete="deleteMessage"
          @clear-highlight="clearHighlightEvent"
          @retry-send="retryMessageSend"
          @cancel-send="cancelMessageSend"
          @typing="sendTypingNotice"
          @mark-read="markRoomRead"
          @load-older="loadOlderMessages"
          @jump-to-latest="jumpToLatest"
          @jump-to-event="(id) => selectedRoomId && selectRoom(selectedRoomId, id)"
          @toggle-pin="togglePin"
          @toggle-mute="toggleMute"
          @toggle-archive="toggleArchive"
          @toggle-folder="toggleRoomInFolder"
          @open-categories="openSettings('categories')"
          @open-accounts="openSettings('accounts')"
          @open-search="openUniversalSearch"
        />

        <RoomPeek
          :room="peekedRoom"
          @close="peekedRoom = null"
          @open="openPeekRoom"
        />
      </main>

      <SettingsModal
        v-model:open="showSettingsModal"
        :initial-tab="settingsTab"
        :sync-state="syncState"
        :folders="folders"
        :theme="theme"
        :submitting="submitting"
        @set-theme="setTheme"
        @sign-out="signOut"
        @create-folder="createFolder"
        @rename-folder="renameFolder"
        @delete-folder="handleDeleteFolder"
      />

      <SearchModal
        v-model:open="showSearchModal"
        :initial-query="searchInitialQuery"
        :rooms="rooms"
        :scoped-room="searchScopedRoom"
        :show-account-badge="multiWhatsApp"
        @select-hit="handleSelectSearchHit"
        @select-room="handleSelectSearchRoom"
        @clear-scope="searchScopedRoom = null"
      />
    </div>
    <ToastHost />
  </TooltipProvider>
</template>
