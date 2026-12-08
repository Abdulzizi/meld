<script setup lang="ts">
import { onMounted, onUnmounted, ref } from "vue";
import AccountsModal from "@/components/AccountsModal.vue";
import CategoryModal from "@/components/CategoryModal.vue";
import ChatPane from "@/components/ChatPane.vue";
import LoginView from "@/components/LoginView.vue";
import OptInModal from "@/components/OptInModal.vue";
import RoomList from "@/components/RoomList.vue";
import SearchModal from "@/components/SearchModal.vue";
import ThreadDrawer from "@/components/ThreadDrawer.vue";
import { TooltipProvider } from "@/components/ui/tooltip";
import type { ViewFilter } from "@/lib/format";
import type { SearchHit } from "@/lib/ipc";
import { useTheme } from "@/lib/theme";
import { useSessionStore } from "@/stores/session";

const {
  session,
  rooms,
  folders,
  syncState,
  booting,
  submitting,
  error,
  selectedRoomId,
  selectedRoom,
  roomCapabilities,
  capabilitiesLoading,
  timelineItems,
  typingUsers,
  timelineLoading,
  paginating,
  reachedStart,
  sending,
  activeThreadRoot,
  threadItems,
  threadLoading,
  threadPaginating,
  threadReachedStart,
  threadSending,
  highlightEventId,
  bootstrap,
  signIn,
  signOut,
  selectRoom,
  clearSelectedRoom,
  clearHighlightEvent,
  loadOlderMessages,
  openThreadDrawer,
  closeThreadDrawer,
  loadOlderThreadMessages,
  sendThreadMessage,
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

const { theme, cycleTheme } = useTheme();

const searchQuery = ref("");
const activeFilter = ref<ViewFilter>({ kind: "all" });
const showCategoryModal = ref(false);
const showAccountsModal = ref(false);
const showOptInModal = ref(false);
const showSearchModal = ref(false);
const searchInitialQuery = ref("");

let cleanupBootstrap: (() => void) | null = null;

function openUniversalSearch(initial?: string): void {
  searchInitialQuery.value = initial ?? "";
  showSearchModal.value = true;
}

function handleSelectSearchHit(hit: SearchHit): void {
  void selectRoom(hit.room_id, hit.event_id);
}

function onGlobalKeydown(event: KeyboardEvent): void {
  if (!session.value) {
    return;
  }
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
    event.preventDefault();
    openUniversalSearch(searchQuery.value);
  }
}

onMounted(() => {
  cleanupBootstrap = bootstrap();
  window.addEventListener("keydown", onGlobalKeydown);
});

onUnmounted(() => {
  window.removeEventListener("keydown", onGlobalKeydown);
  cleanupBootstrap?.();
  cleanupBootstrap = null;
});

async function handleDeleteFolder(folderId: string): Promise<void> {
  if (
    activeFilter.value.kind === "folder" &&
    activeFilter.value.folderId === folderId
  ) {
    activeFilter.value = { kind: "all" };
  }
  await deleteFolder(folderId);
}

async function handleSignIn(payload: {
  homeserverUrl: string;
  username: string;
  password: string;
}): Promise<void> {
  await signIn(payload.homeserverUrl, payload.username, payload.password);
}
</script>

<template>
  <TooltipProvider :delay-duration="350">
    <main
      v-if="booting"
      class="min-h-[100dvh] bg-sidebar grid place-items-center p-6 safe-top safe-bottom safe-x"
    >
      <div class="text-center" role="status" aria-live="polite">
        <h1 class="text-[1.0625rem] font-semibold tracking-[-0.02em] text-foreground">
          Meld
        </h1>
        <p class="mt-1.5 text-[0.875rem] text-muted-foreground">
          Restoring session...
        </p>
      </div>
    </main>

    <LoginView
      v-else-if="!session"
      :submitting="submitting"
      :error="error"
      :theme="theme"
      @submit="handleSignIn"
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
        :sync-state="syncState"
        :submitting="submitting"
        :error="error"
        :theme="theme"
        v-model:active-filter="activeFilter"
        v-model:search-query="searchQuery"
        @select-room="selectRoom"
        @toggle-pin="togglePin"
        @toggle-mute="toggleMute"
        @toggle-archive="toggleArchive"
        @toggle-folder="toggleRoomInFolder"
        @open-categories="showCategoryModal = true"
        @open-accounts="showAccountsModal = true"
        @open-optin="showOptInModal = true"
        @open-search="openUniversalSearch"
        @cycle-theme="cycleTheme"
        @sign-out="signOut"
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
          :capabilities="roomCapabilities"
          :capabilities-loading="capabilitiesLoading"
          :items="timelineItems"
          :highlight-event-id="highlightEventId"
          :typing-users="typingUsers"
          :sync-state="syncState"
          :folders="folders"
          :loading="timelineLoading"
          :paginating="paginating"
          :reached-start="reachedStart"
          :sending="sending"
          :error="error"
          @back="clearSelectedRoom"
          @send="sendMessage"
          @send-media="sendAttachment"
          @send-voice="sendVoiceNote"
          @react="toggleReaction"
          @edit="editMessage"
          @delete="deleteMessage"
          @open-thread="openThreadDrawer"
          @clear-highlight="clearHighlightEvent"
          @retry-send="retryMessageSend"
          @cancel-send="cancelMessageSend"
          @typing="sendTypingNotice"
          @mark-read="markRoomRead"
          @load-older="loadOlderMessages"
          @toggle-pin="togglePin"
          @toggle-mute="toggleMute"
          @toggle-archive="toggleArchive"
          @toggle-folder="toggleRoomInFolder"
          @open-categories="showCategoryModal = true"
          @open-accounts="showAccountsModal = true"
        />

        <ThreadDrawer
          :root-item="activeThreadRoot"
          :items="threadItems"
          :capabilities="roomCapabilities"
          :loading="threadLoading"
          :paginating="threadPaginating"
          :reached-start="threadReachedStart"
          :sending="threadSending"
          @close="closeThreadDrawer"
          @send="sendThreadMessage"
          @load-older="loadOlderThreadMessages"
        />
      </main>

      <CategoryModal
        v-model:open="showCategoryModal"
        :folders="folders"
        @create="createFolder"
        @rename="renameFolder"
        @delete="handleDeleteFolder"
      />

      <AccountsModal
        v-model:open="showAccountsModal"
        :session="session"
      />

      <OptInModal
        v-model:open="showOptInModal"
        :rooms="rooms"
        @toggle-mute="toggleMute"
        @toggle-archive="toggleArchive"
      />

      <SearchModal
        v-model:open="showSearchModal"
        :initial-query="searchInitialQuery"
        @select-hit="handleSelectSearchHit"
      />
    </div>
  </TooltipProvider>
</template>
