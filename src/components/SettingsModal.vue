<script setup lang="ts">
import appIcon from "../../src-tauri/icons/icon.svg";
import { computed, nextTick, onMounted, ref, watch } from "vue";
import { getVersion } from "@tauri-apps/api/app";
import { HugeiconsIcon, type IconSvgObject } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Archive01Icon from "@hugeicons/core-free-icons/Archive01Icon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import CheckmarkCircle02Icon from "@hugeicons/core-free-icons/CheckmarkCircle02Icon";
import ComputerIcon from "@hugeicons/core-free-icons/ComputerIcon";
import Delete02Icon from "@hugeicons/core-free-icons/Delete02Icon";
import DiscordIcon from "@hugeicons/core-free-icons/DiscordIcon";
import Folder01Icon from "@hugeicons/core-free-icons/Folder01Icon";
import HashtagIcon from "@hugeicons/core-free-icons/HashtagIcon";
import Logout01Icon from "@hugeicons/core-free-icons/Logout01Icon";
import Moon02Icon from "@hugeicons/core-free-icons/Moon02Icon";
import Notification01Icon from "@hugeicons/core-free-icons/Notification01Icon";
import NotificationOff01Icon from "@hugeicons/core-free-icons/NotificationOff01Icon";
import PencilEdit01Icon from "@hugeicons/core-free-icons/PencilEdit01Icon";
import PlusSignIcon from "@hugeicons/core-free-icons/PlusSignIcon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import Settings01Icon from "@hugeicons/core-free-icons/Settings01Icon";
import Sun02Icon from "@hugeicons/core-free-icons/Sun02Icon";
import TelegramIcon from "@hugeicons/core-free-icons/TelegramIcon";
import Tick02Icon from "@hugeicons/core-free-icons/Tick02Icon";
import UserAccountIcon from "@hugeicons/core-free-icons/UserAccountIcon";
import AccountsModal from "@/components/AccountsModal.vue";
import RoomAvatar from "@/components/RoomAvatar.vue";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { networkLabel } from "@/lib/format";
import { formatFileSize } from "@/lib/media";
import { showToast } from "@/lib/toast";
import { telegramChannelsEnabled } from "@/lib/features";
import {
  autostartEnabled as readAutostart,
  cacheInfo,
  clearMediaCache as clearDiskMediaCache,
  exportDiagnostics,
  setAutostart as writeAutostart,
  telegramChannelOptIn,
  telegramSyncChats,
  type Folder,
  type RoomSummary,
  type SyncStateEvent,
} from "@/lib/ipc";
import type { ThemePreference } from "@/lib/theme";

export type SettingsTab = "general" | "accounts" | "channels" | "categories";

const props = defineProps<{
  open: boolean;
  initialTab?: SettingsTab;
  syncState: SyncStateEvent;
  rooms: RoomSummary[];
  folders: Folder[];
  theme: ThemePreference;
  submitting: boolean;
}>();

const emit = defineEmits<{
  (e: "update:open", value: boolean): void;
  (e: "set-theme", theme: ThemePreference): void;
  (e: "sign-out"): void;
  (e: "toggle-mute", roomId: string): void;
  (e: "toggle-archive", roomId: string): void;
  (e: "create-folder", name: string): void;
  (e: "rename-folder", folderId: string, name: string): void;
  (e: "delete-folder", folderId: string): void;
}>();

const activeTab = ref<SettingsTab>("general");
const appVersion = ref("");
const accountsRef = ref<InstanceType<typeof AccountsModal> | null>(null);
const confirmingSignOut = ref(false);
const cacheBytes = ref<number | null>(null);
const cacheFiles = ref(0);
const confirmingClearCache = ref(false);
const clearingCache = ref(false);
const exportingDiagnostics = ref(false);
const autostartOn = ref(false);
const autostartBusy = ref(false);

const channelTarget = ref("");
const channelFilter = ref("");
const joiningChannel = ref(false);
const syncingChats = ref(false);
const channelNotice = ref<string | null>(null);
const channelError = ref<string | null>(null);

const newCategoryName = ref("");
const editingFolderId = ref<string | null>(null);
const editFolderValue = ref("");

const allNavItems: ReadonlyArray<{
  id: SettingsTab;
  label: string;
  icon: IconSvgObject;
}> = [
  { id: "general", label: "General", icon: Settings01Icon },
  { id: "accounts", label: "Accounts", icon: UserAccountIcon },
  { id: "channels", label: "Channels", icon: HashtagIcon },
  { id: "categories", label: "Categories", icon: Folder01Icon },
];

const navItems = computed(() =>
  allNavItems.filter(
    (item) => item.id !== "channels" || telegramChannelsEnabled,
  ),
);

const themeOptions: ReadonlyArray<{
  id: ThemePreference;
  label: string;
  icon: IconSvgObject;
}> = [
  { id: "system", label: "System", icon: ComputerIcon },
  { id: "light", label: "Light", icon: Sun02Icon },
  { id: "dark", label: "Dark", icon: Moon02Icon },
];

const cacheLabel = computed(() => {
  if (cacheBytes.value === null) {
    return "Checking…";
  }
  return `${formatFileSize(cacheBytes.value)} in ${cacheFiles.value} ${cacheFiles.value === 1 ? "file" : "files"}`;
});

async function refreshCacheInfo(): Promise<void> {
  try {
    const info = await cacheInfo();
    cacheBytes.value = Math.max(0, info.media_bytes) + Math.max(0, info.avatar_bytes);
    cacheFiles.value = info.files;
  } catch {
    cacheBytes.value = 0;
    cacheFiles.value = 0;
  }
}

async function handleExportDiagnostics(): Promise<void> {
  if (exportingDiagnostics.value) {
    return;
  }
  exportingDiagnostics.value = true;
  try {
    const path = await exportDiagnostics();
    showToast(`Saved ${path}`);
  } catch {
    showToast("Could not export diagnostics");
  } finally {
    exportingDiagnostics.value = false;
  }
}

async function refreshAutostart(): Promise<void> {
  try {
    autostartOn.value = await readAutostart();
  } catch {
    autostartOn.value = false;
  }
}

async function toggleAutostart(): Promise<void> {
  if (autostartBusy.value) {
    return;
  }
  const next = !autostartOn.value;
  autostartBusy.value = true;
  try {
    await writeAutostart(next);
    autostartOn.value = await readAutostart();
  } catch {
    showToast(
      next
        ? "Could not turn on launch at login"
        : "Could not turn off launch at login",
    );
  } finally {
    autostartBusy.value = false;
  }
}

async function confirmClearCache(): Promise<void> {
  if (clearingCache.value) {
    return;
  }
  confirmingClearCache.value = false;
  clearingCache.value = true;
  try {
    const freed = await clearDiskMediaCache();
    showToast(`Freed ${formatFileSize(freed) || "0 B"}`);
  } catch {
    showToast("Could not clear the cache");
  } finally {
    clearingCache.value = false;
    void refreshCacheInfo();
  }
}

const shortcuts: ReadonlyArray<{ keys: string; label: string }> = [
  { keys: "Cmd / Ctrl + K", label: "Search messages across all chats" },
  { keys: "Cmd / Ctrl + ,", label: "Open Settings" },
  { keys: "Alt + Up / Down", label: "Switch between visible chats" },
  { keys: "Esc", label: "Close panel or cancel edit / reply" },
];

const syncStatusText = computed(() => {
  if (props.syncState.state === "running") return "Synced";
  if (props.syncState.state === "error") return props.syncState.detail || "Sync error";
  return "Offline";
});

const syncDotClass = computed(() => {
  if (props.syncState.state === "running") return "bg-status-ok";
  if (props.syncState.state === "error") return "bg-destructive";
  return "bg-status-idle";
});

const groupRooms = computed(() => {
  const base = props.rooms.filter((room) => !room.is_dm);
  const q = channelFilter.value.trim().toLowerCase();
  if (!q) return base;
  return base.filter(
    (room) =>
      room.name.toLowerCase().includes(q) ||
      networkLabel(room.network).toLowerCase().includes(q),
  );
});

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      activeTab.value = props.initialTab ?? "general";
      confirmingSignOut.value = false;
      confirmingClearCache.value = false;
      channelNotice.value = null;
      channelError.value = null;
      editingFolderId.value = null;
      editFolderValue.value = "";
      void refreshCacheInfo();
      void refreshAutostart();
    } else {
      confirmingSignOut.value = false;
      editingFolderId.value = null;
      editFolderValue.value = "";
    }
  },
);

watch(
  () => props.initialTab,
  (tab) => {
    if (props.open && tab) {
      activeTab.value = tab;
    }
  },
);

onMounted(() => {
  void getVersion()
    .then((version) => {
      appVersion.value = version;
    })
    .catch(() => {});
});

function toText(value: string | number | undefined): string {
  return value === undefined ? "" : String(value);
}

function formatError(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "string") return err;
  return "Request failed.";
}

function handleDialogEscape(event: KeyboardEvent): void {
  if (activeTab.value === "accounts" && accountsRef.value?.isPairing) {
    event.preventDefault();
    accountsRef.value.exitPairing();
    return;
  }
  if (editingFolderId.value !== null) {
    event.preventDefault();
    editingFolderId.value = null;
    editFolderValue.value = "";
  }
}

async function handleJoinChannel(): Promise<void> {
  const target = channelTarget.value.trim();
  if (!target || joiningChannel.value) return;
  joiningChannel.value = true;
  channelNotice.value = null;
  channelError.value = null;
  try {
    channelNotice.value = await telegramChannelOptIn(target);
    channelTarget.value = "";
  } catch (err) {
    channelError.value = formatError(err);
  } finally {
    joiningChannel.value = false;
  }
}

async function handleSyncChats(): Promise<void> {
  if (syncingChats.value) return;
  syncingChats.value = true;
  channelNotice.value = null;
  channelError.value = null;
  try {
    channelNotice.value = await telegramSyncChats();
  } catch (err) {
    channelError.value = formatError(err);
  } finally {
    syncingChats.value = false;
  }
}

function handleCreateFolder(): void {
  const trimmed = newCategoryName.value.trim();
  if (!trimmed) return;
  emit("create-folder", trimmed);
  newCategoryName.value = "";
}

async function startEditFolder(folder: Folder): Promise<void> {
  editingFolderId.value = folder.id;
  editFolderValue.value = folder.name;
  await nextTick();
  const input = document.getElementById(`settings-rename-${folder.id}`);
  if (input instanceof HTMLInputElement) {
    input.focus();
    input.select();
  }
}

function commitEditFolder(folderId: string): void {
  const trimmed = editFolderValue.value.trim();
  if (!trimmed) return;
  const existing = props.folders.find((f) => f.id === folderId);
  if (!existing || existing.name !== trimmed) {
    emit("rename-folder", folderId, trimmed);
  }
  editingFolderId.value = null;
  editFolderValue.value = "";
}

function confirmSignOut(): void {
  confirmingSignOut.value = false;
  emit("update:open", false);
  emit("sign-out");
}
</script>

<template>
  <Dialog :open="open" @update:open="emit('update:open', $event)">
    <DialogContent
      class="flex h-[min(86dvh,620px)] max-w-[780px] flex-col gap-0 overflow-hidden p-0 md:flex-row"
      @escape-key-down="handleDialogEscape"
    >
      <DialogTitle class="sr-only">Settings</DialogTitle>
      <DialogDescription class="sr-only">
        Configure appearance, accounts, channels, categories, and session.
      </DialogDescription>

      <aside
        aria-label="Settings sections"
        class="shrink-0 border-b border-border bg-sidebar px-3 pb-2.5 pt-3.5 md:w-[208px] md:border-b-0 md:border-r md:p-3"
      >
        <p class="mb-2.5 px-2 text-[0.9375rem] font-semibold tracking-[-0.015em] text-foreground">
          Settings
        </p>
        <nav class="flex items-center gap-1 overflow-x-auto no-scrollbar md:flex-col md:items-stretch">
          <button
            v-for="item in navItems"
            :key="item.id"
            type="button"
            :aria-current="activeTab === item.id ? 'page' : undefined"
            class="inline-flex h-10 md:h-9 shrink-0 items-center gap-2.5 rounded-[9px] px-3 text-[0.8125rem] transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring"
            :class="
              activeTab === item.id
                ? 'bg-accent font-semibold text-foreground'
                : 'font-medium text-muted-foreground hover:bg-row-hover hover:text-foreground'
            "
            @click="activeTab = item.id"
          >
            <HugeiconsIcon
              :icon="item.icon"
              :size="16"
              :stroke-width="1.75"
              class="shrink-0"
              aria-hidden="true"
            />
            <span>{{ item.label }}</span>
          </button>
        </nav>
      </aside>

      <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-background">
        <div
          v-if="activeTab === 'general'"
          class="flex-1 space-y-6 overflow-y-auto p-5 pr-10 sm:p-6 sm:pr-12"
        >
          <div>
            <h3 class="text-[1.0625rem] font-semibold tracking-[-0.02em] text-foreground">
              General
            </h3>
            <p class="mt-1 text-[0.8125rem] text-muted-foreground">
              Appearance, startup, shortcuts, and your active session.
            </p>
          </div>

          <section class="space-y-2.5">
            <h4 class="text-[0.8125rem] font-semibold text-foreground">
              Appearance
            </h4>
            <div
              role="radiogroup"
              aria-label="Theme"
              class="grid grid-cols-3 gap-1.5 rounded-[11px] bg-sidebar p-1 border border-border"
            >
              <button
                v-for="opt in themeOptions"
                :key="opt.id"
                type="button"
                role="radio"
                :aria-checked="theme === opt.id"
                class="inline-flex h-10 md:h-9 items-center justify-center gap-1.5 rounded-[8px] text-[0.8125rem] transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                :class="
                  theme === opt.id
                    ? 'bg-background font-semibold text-foreground shadow-raised'
                    : 'font-medium text-muted-foreground hover:text-foreground'
                "
                @click="emit('set-theme', opt.id)"
              >
                <HugeiconsIcon
                  :icon="opt.icon"
                  :size="15"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>{{ opt.label }}</span>
              </button>
            </div>
          </section>

          <section class="space-y-2.5">
            <h4 class="text-[0.8125rem] font-semibold text-foreground">
              Storage
            </h4>
            <div class="rounded-[12px] border border-border bg-sidebar p-3.5 space-y-3">
              <div class="flex items-center justify-between gap-2 text-[0.8125rem]">
                <span class="text-muted-foreground">Media and avatar cache</span>
                <span class="text-[0.75rem] font-medium text-foreground tabular-nums">
                  {{ cacheLabel }}
                </span>
              </div>
              <div class="flex items-center justify-end gap-2 border-t border-border pt-3">
                <template v-if="confirmingClearCache">
                  <span class="mr-auto text-[0.75rem] text-muted-foreground">
                    Delete cached media and avatars? They re-download when viewed.
                  </span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    :disabled="clearingCache"
                    @click="confirmingClearCache = false"
                  >
                    Cancel
                  </Button>
                  <Button
                    type="button"
                    variant="destructive"
                    size="sm"
                    :disabled="clearingCache"
                    @click="confirmClearCache"
                  >
                    Clear cache
                  </Button>
                </template>
                <Button
                  v-else
                  type="button"
                  variant="outline"
                  size="sm"
                  :disabled="clearingCache"
                  @click="confirmingClearCache = true"
                >
                  <HugeiconsIcon
                    :icon="Delete02Icon"
                    :size="15"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Clear cache</span>
                </Button>
              </div>
            </div>
          </section>

          <section class="space-y-2.5">
            <h4 class="text-[0.8125rem] font-semibold text-foreground">
              Startup
            </h4>
            <div class="rounded-[12px] border border-border bg-sidebar p-3.5">
              <div class="flex items-start justify-between gap-4">
                <div class="min-w-0 text-[0.8125rem]">
                  <p id="settings-autostart-label" class="text-foreground">
                    Launch at login
                  </p>
                  <p
                    id="settings-autostart-hint"
                    class="mt-0.5 text-[0.75rem] leading-[1.45] text-muted-foreground"
                  >
                    Start Meld when you log in. macOS may ask you to allow the login
                    item in System Settings → General → Login Items.
                  </p>
                </div>
                <button
                  type="button"
                  role="switch"
                  aria-labelledby="settings-autostart-label"
                  aria-describedby="settings-autostart-hint"
                  :aria-checked="autostartOn"
                  :disabled="autostartBusy"
                  class="mt-0.5 inline-flex h-6 w-11 shrink-0 items-center rounded-full border p-0.5 transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:opacity-60"
                  :class="
                    autostartOn
                      ? 'border-primary bg-primary'
                      : 'border-border bg-muted'
                  "
                  @click="toggleAutostart"
                >
                  <span
                    class="h-4 w-4 rounded-full bg-background shadow-raised transition-transform duration-150"
                    :class="autostartOn ? 'translate-x-[22px]' : 'translate-x-0'"
                    aria-hidden="true"
                  />
                </button>
              </div>
            </div>
          </section>

          <section class="space-y-2.5">
            <h4 class="text-[0.8125rem] font-semibold text-foreground">
              Diagnostics
            </h4>
            <div class="rounded-[12px] border border-border bg-sidebar p-3.5 space-y-3">
              <div class="text-[0.8125rem]">
                <p class="text-foreground">Export diagnostics</p>
                <p class="mt-0.5 text-[0.75rem] text-muted-foreground">
                  Version, accounts, storage sizes, and the log tail. No message
                  text, media names, or session keys.
                </p>
              </div>
              <div class="flex items-center justify-end gap-2 border-t border-border pt-3">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  :disabled="exportingDiagnostics"
                  @click="handleExportDiagnostics"
                >
                  <HugeiconsIcon
                    :icon="RefreshIcon"
                    :size="15"
                    :stroke-width="1.75"
                    :class="exportingDiagnostics ? 'motion-safe:animate-spin' : undefined"
                    aria-hidden="true"
                  />
                  <span>Export diagnostics</span>
                </Button>
              </div>
            </div>
          </section>

          <section class="space-y-2.5">
            <h4 class="text-[0.8125rem] font-semibold text-foreground">
              Keyboard shortcuts
            </h4>
            <ul class="divide-y divide-border rounded-[12px] border border-border bg-sidebar">
              <li
                v-for="item in shortcuts"
                :key="item.keys"
                class="flex items-center justify-between gap-3 px-3.5 py-2.5 text-[0.8125rem]"
              >
                <span class="text-foreground">{{ item.label }}</span>
                <kbd class="shrink-0 rounded-[6px] border border-border bg-background px-2 py-0.5 font-mono text-[0.75rem] text-muted-foreground">
                  {{ item.keys }}
                </kbd>
              </li>
            </ul>
          </section>

          <section class="space-y-2.5">
            <h4 class="text-[0.8125rem] font-semibold text-foreground">
              Session
            </h4>
            <div class="rounded-[12px] border border-border bg-sidebar p-3.5 space-y-3">
              <div class="space-y-1 text-[0.8125rem]">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-muted-foreground">Sync</span>
                  <span class="inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-foreground">
                    <span class="h-2 w-2 rounded-full" :class="syncDotClass" aria-hidden="true" />
                    <span>{{ syncStatusText }}</span>
                  </span>
                </div>
              </div>

              <div class="flex items-center justify-end gap-2 border-t border-border pt-3">
                <template v-if="confirmingSignOut">
                  <span class="mr-auto text-[0.75rem] text-muted-foreground">
                    Sign out and unlink all accounts on this device?
                  </span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    @click="confirmingSignOut = false"
                  >
                    Cancel
                  </Button>
                  <Button
                    type="button"
                    variant="destructive"
                    size="sm"
                    :disabled="submitting"
                    @click="confirmSignOut"
                  >
                    Confirm
                  </Button>
                </template>
                <Button
                  v-else
                  type="button"
                  variant="outline"
                  size="sm"
                  class="text-destructive hover:bg-destructive-subtle hover:text-destructive"
                  :disabled="submitting"
                  @click="confirmingSignOut = true"
                >
                  <HugeiconsIcon
                    :icon="Logout01Icon"
                    :size="15"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>Sign out</span>
                </Button>
              </div>
            </div>
          </section>

          <section class="space-y-2.5">
            <h4 class="text-[0.8125rem] font-semibold text-foreground">
              About
            </h4>
            <div class="rounded-[12px] border border-border bg-sidebar p-3.5 space-y-2.5 text-[0.8125rem]">
              <div class="flex items-center gap-2.5 border-b border-border pb-2.5">
                <img :src="appIcon" alt="" class="h-9 w-9" aria-hidden="true" />
                <span class="text-[0.875rem] font-semibold text-foreground">Meld</span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="text-muted-foreground">Version</span>
                <div class="flex items-center gap-2">
                  <span class="font-medium tabular-nums text-foreground">
                    {{ appVersion || "0.1.0-alpha.1" }}
                  </span>
                  <span class="inline-flex items-center rounded-full border border-border bg-background px-2 py-0.5 text-[0.6875rem] font-semibold text-muted-foreground">
                    Alpha
                  </span>
                </div>
              </div>
              <div class="flex items-center justify-between gap-2 border-t border-border pt-2.5">
                <span class="text-muted-foreground">Bug reports</span>
                <a
                  href="https://github.com/Abdulzizi/meld/issues"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="font-medium text-accent-text hover:underline"
                >
                  GitHub Issues
                </a>
              </div>
            </div>
          </section>
        </div>

        <div
          v-else-if="activeTab === 'accounts'"
          class="flex min-h-0 flex-1 flex-col overflow-hidden p-5 pr-10 sm:p-6 sm:pr-12"
        >
          <AccountsModal
            ref="accountsRef"
            :open="open && activeTab === 'accounts'"
            embedded
          />
        </div>

        <div
          v-else-if="activeTab === 'channels' && telegramChannelsEnabled"
          class="flex-1 space-y-5 overflow-y-auto p-5 pr-10 sm:p-6 sm:pr-12"
        >
          <div>
            <h3 class="text-[1.0625rem] font-semibold tracking-[-0.02em] text-foreground">
              Channels &amp; noise control
            </h3>
            <p class="mt-1 text-[0.8125rem] text-muted-foreground">
              Opt in to Telegram broadcast channels and mute or hide noisy groups.
            </p>
          </div>

          <div
            v-if="channelError"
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
            <span class="min-w-0 [overflow-wrap:anywhere]">{{ channelError }}</span>
          </div>

          <div
            v-if="channelNotice"
            role="status"
            class="flex items-start gap-2 rounded-[10px] border border-border bg-sidebar px-3 py-2 text-[0.8125rem] leading-[1.4] text-foreground"
          >
            <HugeiconsIcon
              :icon="CheckmarkCircle02Icon"
              :size="16"
              :stroke-width="1.75"
              class="mt-0.5 shrink-0 text-status-ok"
              aria-hidden="true"
            />
            <span class="min-w-0 [overflow-wrap:anywhere]">{{ channelNotice }}</span>
          </div>

          <section class="rounded-[12px] border border-border bg-sidebar p-3.5 space-y-2.5">
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <HugeiconsIcon
                  :icon="TelegramIcon"
                  :size="16"
                  :stroke-width="1.75"
                  class="shrink-0 text-foreground"
                  aria-hidden="true"
                />
                <h4 class="text-[0.875rem] font-semibold text-foreground">
                  Opt in to a Telegram channel
                </h4>
              </div>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                class="h-8 px-2.5 text-[0.75rem]"
                :disabled="syncingChats"
                @click="handleSyncChats"
              >
                <HugeiconsIcon
                  :icon="RefreshIcon"
                  :size="14"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>{{ syncingChats ? "Syncing…" : "Sync chats" }}</span>
              </Button>
            </div>

            <form class="flex items-center gap-2" @submit.prevent="handleJoinChannel">
              <label for="settings-tg-channel" class="sr-only">
                Telegram channel handle or invite link
              </label>
              <Input
                id="settings-tg-channel"
                :model-value="channelTarget"
                type="text"
                placeholder="@channelname or https://t.me/..."
                class="flex-1 min-w-0 bg-background"
                :disabled="joiningChannel"
                @update:model-value="channelTarget = toText($event)"
              />
              <Button
                type="submit"
                class="h-11 md:h-10 px-3.5 shrink-0"
                :disabled="joiningChannel || !channelTarget.trim()"
              >
                <HugeiconsIcon
                  :icon="PlusSignIcon"
                  :size="15"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>{{ joiningChannel ? "Joining…" : "Opt in" }}</span>
              </Button>
            </form>
          </section>

          <section class="space-y-2.5">
            <div class="flex items-center justify-between gap-2">
              <h4 class="text-[0.8125rem] font-semibold text-foreground">
                Groups &amp; channels ({{ groupRooms.length }})
              </h4>
              <div class="w-44">
                <label for="settings-channel-filter" class="sr-only">Filter groups and channels</label>
                <Input
                  id="settings-channel-filter"
                  :model-value="channelFilter"
                  type="search"
                  placeholder="Filter list"
                  class="h-8 text-[0.8125rem]"
                  @update:model-value="channelFilter = toText($event)"
                />
              </div>
            </div>

            <p
              v-if="groupRooms.length === 0"
              class="rounded-[10px] border border-border bg-sidebar p-3.5 text-[0.8125rem] text-muted-foreground"
            >
              No bridged groups or channels match this filter yet.
            </p>

            <ul v-else class="flex flex-col gap-1.5">
              <li
                v-for="room in groupRooms"
                :key="room.room_id"
                class="flex items-center justify-between gap-2.5 rounded-[10px] border border-border bg-background px-3 py-2"
              >
                <div class="flex min-w-0 flex-1 items-center gap-2.5">
                  <RoomAvatar
                    :name="room.name || room.room_id"
                    :room-id="room.room_id"
                    :network="room.network"
                    :avatar-url="room.avatar_url"
                    :is-dm="false"
                    size="sm"
                    cutout="canvas"
                  />
                  <div class="min-w-0 flex-1">
                    <p class="truncate text-[0.8125rem] font-medium text-foreground">
                      {{ room.name || room.room_id }}
                    </p>
                    <p class="flex gap-2 truncate text-[0.75rem] text-muted-foreground">
                      <span>{{ networkLabel(room.network) }}</span>
                      <span v-if="room.is_muted">Muted</span>
                      <span v-if="room.is_archived">Hidden</span>
                    </p>
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <Button
                    type="button"
                    :variant="room.is_muted ? 'secondary' : 'ghost'"
                    size="sm"
                    class="h-9 md:h-8 px-2.5 text-[0.75rem]"
                    :aria-pressed="room.is_muted"
                    @click="emit('toggle-mute', room.room_id)"
                  >
                    <HugeiconsIcon
                      :icon="room.is_muted ? NotificationOff01Icon : Notification01Icon"
                      :size="14"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                    <span>{{ room.is_muted ? "Muted" : "Mute" }}</span>
                  </Button>
                  <Button
                    type="button"
                    :variant="room.is_archived ? 'secondary' : 'ghost'"
                    size="sm"
                    class="h-9 md:h-8 px-2.5 text-[0.75rem]"
                    :aria-pressed="room.is_archived"
                    @click="emit('toggle-archive', room.room_id)"
                  >
                    <HugeiconsIcon
                      :icon="Archive01Icon"
                      :size="14"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                    <span>{{ room.is_archived ? "Hidden" : "Hide" }}</span>
                  </Button>
                </div>
              </li>
            </ul>
          </section>

          <div class="flex items-center justify-between gap-3 rounded-[10px] border border-border bg-sidebar px-3.5 py-2.5">
            <div class="flex min-w-0 items-center gap-2.5">
              <HugeiconsIcon
                :icon="DiscordIcon"
                :size="16"
                :stroke-width="1.75"
                class="shrink-0 text-muted-foreground"
                aria-hidden="true"
              />
              <div class="min-w-0">
                <p class="text-[0.8125rem] font-medium text-foreground">
                  Discord servers
                </p>
                <p class="text-[0.75rem] text-muted-foreground">
                  Enable the Discord bridge to opt in to guilds.
                </p>
              </div>
            </div>
            <span class="shrink-0 rounded-full border border-border bg-background px-2.5 py-1 text-[0.75rem] font-medium text-muted-foreground">
              On hold
            </span>
          </div>
        </div>

        <div
          v-else
          class="flex-1 space-y-5 overflow-y-auto p-5 pr-10 sm:p-6 sm:pr-12"
        >
          <div>
            <h3 class="text-[1.0625rem] font-semibold tracking-[-0.02em] text-foreground">
              Categories
            </h3>
            <p class="mt-1 text-[0.8125rem] text-muted-foreground">
              Group chats across networks into custom sidebar filters.
            </p>
          </div>

          <form @submit.prevent="handleCreateFolder">
            <label
              for="settings-new-category"
              class="mb-1.5 block text-[0.8125rem] font-medium text-foreground"
            >
              New category
            </label>
            <div class="flex items-center gap-2">
              <Input
                id="settings-new-category"
                :model-value="newCategoryName"
                type="text"
                placeholder="Work, Family, Projects"
                class="flex-1 min-w-0"
                @update:model-value="newCategoryName = toText($event)"
              />
              <Button
                type="submit"
                class="h-11 md:h-10 px-3.5 shrink-0"
                :disabled="!newCategoryName.trim()"
              >
                <HugeiconsIcon
                  :icon="PlusSignIcon"
                  :size="16"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>Create</span>
              </Button>
            </div>
          </form>

          <p
            v-if="folders.length === 0"
            class="rounded-[10px] border border-border bg-sidebar p-4 text-[0.8125rem] leading-[1.45] text-muted-foreground"
          >
            No categories yet. Create one above, then right-click any chat or open the chat menu to assign it.
          </p>

          <ul v-else class="flex flex-col gap-2">
            <li
              v-for="folder in folders"
              :key="folder.id"
              class="flex min-h-[52px] items-center justify-between gap-2.5 rounded-[10px] border border-border bg-background px-3 py-2"
            >
              <template v-if="editingFolderId === folder.id">
                <label :for="`settings-rename-${folder.id}`" class="sr-only">
                  Rename {{ folder.name }}
                </label>
                <Input
                  :id="`settings-rename-${folder.id}`"
                  :model-value="editFolderValue"
                  type="text"
                  class="flex-1 min-w-0 h-9 md:h-8 text-[0.875rem]"
                  @update:model-value="editFolderValue = toText($event)"
                  @keydown.enter.prevent="commitEditFolder(folder.id)"
                  @keydown.esc.stop.prevent="editingFolderId = null; editFolderValue = ''"
                />
                <div class="flex items-center gap-1 shrink-0">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Save name"
                    :disabled="!editFolderValue.trim()"
                    @click="commitEditFolder(folder.id)"
                  >
                    <HugeiconsIcon
                      :icon="Tick02Icon"
                      :size="16"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Cancel rename"
                    @click="editingFolderId = null; editFolderValue = ''"
                  >
                    <HugeiconsIcon
                      :icon="Cancel01Icon"
                      :size="16"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                  </Button>
                </div>
              </template>
              <template v-else>
                <div class="flex items-center gap-2.5 min-w-0 flex-1">
                  <HugeiconsIcon
                    :icon="Folder01Icon"
                    :size="16"
                    :stroke-width="1.75"
                    class="text-muted-foreground shrink-0"
                    aria-hidden="true"
                  />
                  <div class="min-w-0 flex-1 flex flex-col">
                    <span class="text-[0.875rem] font-medium text-foreground truncate">
                      {{ folder.name }}
                    </span>
                    <span class="text-[0.75rem] text-muted-foreground tabular-nums">
                      {{ folder.rooms.length }} {{ folder.rooms.length === 1 ? "chat" : "chats" }}
                    </span>
                  </div>
                </div>
                <div class="flex items-center gap-1 shrink-0">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    :aria-label="`Rename ${folder.name}`"
                    @click="startEditFolder(folder)"
                  >
                    <HugeiconsIcon
                      :icon="PencilEdit01Icon"
                      :size="16"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                  </Button>
                  <Button
                    type="button"
                    variant="destructive"
                    size="icon-sm"
                    :aria-label="`Delete ${folder.name}`"
                    @click="emit('delete-folder', folder.id)"
                  >
                    <HugeiconsIcon
                      :icon="Delete02Icon"
                      :size="16"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                  </Button>
                </div>
              </template>
            </li>
          </ul>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>
