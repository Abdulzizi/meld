<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Archive01Icon from "@hugeicons/core-free-icons/Archive01Icon";
import CheckmarkCircle02Icon from "@hugeicons/core-free-icons/CheckmarkCircle02Icon";
import DiscordIcon from "@hugeicons/core-free-icons/DiscordIcon";
import Notification01Icon from "@hugeicons/core-free-icons/Notification01Icon";
import NotificationOff01Icon from "@hugeicons/core-free-icons/NotificationOff01Icon";
import PlusSignIcon from "@hugeicons/core-free-icons/PlusSignIcon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import TelegramIcon from "@hugeicons/core-free-icons/TelegramIcon";
import RoomAvatar from "@/components/RoomAvatar.vue";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { networkLabel } from "@/lib/format";
import {
  telegramChannelOptIn,
  telegramSyncChats,
  type RoomSummary,
} from "@/lib/ipc";

const props = defineProps<{
  open: boolean;
  rooms: RoomSummary[];
}>();

const emit = defineEmits<{
  (e: "update:open", value: boolean): void;
  (e: "toggle-mute", roomId: string): void;
  (e: "toggle-archive", roomId: string): void;
}>();

const channelTarget = ref("");
const filterQuery = ref("");
const joining = ref(false);
const syncing = ref(false);
const statusNotice = ref<string | null>(null);
const statusError = ref<string | null>(null);

const groupRooms = computed(() => {
  const base = props.rooms.filter((room) => !room.is_dm);
  const q = filterQuery.value.trim().toLowerCase();
  if (!q) {
    return base;
  }
  return base.filter(
    (room) =>
      room.name.toLowerCase().includes(q) ||
      networkLabel(room.network).toLowerCase().includes(q),
  );
});

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) {
      statusNotice.value = null;
      statusError.value = null;
    }
  },
);

function toText(value: string | number | undefined): string {
  return value === undefined ? "" : String(value);
}

function handleTargetInput(value: string | number | undefined): void {
  channelTarget.value = toText(value);
}

function handleFilterInput(value: string | number | undefined): void {
  filterQuery.value = toText(value);
}

function formatError(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "string") return err;
  return "Request failed.";
}

async function handleJoinChannel(): Promise<void> {
  const target = channelTarget.value.trim();
  if (!target || joining.value) {
    return;
  }
  joining.value = true;
  statusNotice.value = null;
  statusError.value = null;
  try {
    const message = await telegramChannelOptIn(target);
    statusNotice.value = message;
    channelTarget.value = "";
  } catch (err) {
    statusError.value = formatError(err);
  } finally {
    joining.value = false;
  }
}

async function handleSyncChats(): Promise<void> {
  if (syncing.value) {
    return;
  }
  syncing.value = true;
  statusNotice.value = null;
  statusError.value = null;
  try {
    statusNotice.value = await telegramSyncChats();
  } catch (err) {
    statusError.value = formatError(err);
  } finally {
    syncing.value = false;
  }
}
</script>

<template>
  <Dialog :open="open" @update:open="emit('update:open', $event)">
    <DialogContent class="max-w-[540px] gap-4 p-5 sm:p-6">
      <DialogHeader class="pr-8">
        <DialogTitle class="text-[1.0625rem] font-semibold tracking-[-0.02em]">
          Channels &amp; noise control
        </DialogTitle>
        <DialogDescription class="text-[0.8125rem] text-muted-foreground">
          Broadcast channels stay out of your inbox until you opt in. Mute or archive noisy groups here.
        </DialogDescription>
      </DialogHeader>

      <div
        v-if="statusError"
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
        <span class="min-w-0 [overflow-wrap:anywhere]">{{ statusError }}</span>
      </div>

      <div
        v-if="statusNotice"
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
        <span class="min-w-0 [overflow-wrap:anywhere]">{{ statusNotice }}</span>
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
            <h3 class="text-[0.875rem] font-semibold text-foreground">
              Opt in to a Telegram channel
            </h3>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            class="h-8 px-2.5 text-[0.75rem]"
            :disabled="syncing"
            @click="handleSyncChats"
          >
            <HugeiconsIcon
              :icon="RefreshIcon"
              :size="14"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>{{ syncing ? "Syncing..." : "Sync chats" }}</span>
          </Button>
        </div>

        <form class="flex items-center gap-2" @submit.prevent="handleJoinChannel">
          <label for="tg-channel-target" class="sr-only">
            Telegram channel handle or invite link
          </label>
          <Input
            id="tg-channel-target"
            :model-value="channelTarget"
            type="text"
            placeholder="@channelname or https://t.me/..."
            class="flex-1 min-w-0 bg-background"
            :disabled="joining"
            @update:model-value="handleTargetInput"
          />
          <Button
            type="submit"
            class="h-11 md:h-10 px-3.5 shrink-0"
            :disabled="joining || !channelTarget.trim()"
          >
            <HugeiconsIcon
              :icon="PlusSignIcon"
              :size="15"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>{{ joining ? "Joining..." : "Opt in" }}</span>
          </Button>
        </form>
      </section>

      <section class="space-y-2.5">
        <div class="flex items-center justify-between gap-2">
          <h3 class="text-[0.8125rem] font-semibold text-foreground">
            Groups &amp; channels ({{ groupRooms.length }})
          </h3>
          <div class="w-44">
            <label for="optin-room-filter" class="sr-only">Filter groups and channels</label>
            <Input
              id="optin-room-filter"
              :model-value="filterQuery"
              type="search"
              placeholder="Filter list"
              class="h-8 text-[0.8125rem]"
              @update:model-value="handleFilterInput"
            />
          </div>
        </div>

        <p
          v-if="groupRooms.length === 0"
          class="rounded-[10px] border border-border bg-sidebar p-3.5 text-[0.8125rem] leading-[1.45] text-muted-foreground"
        >
          No bridged groups or channels match this filter yet.
        </p>

        <ul
          v-else
          class="flex max-h-[240px] flex-col gap-1.5 overflow-y-auto pr-0.5"
        >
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
                size="sm"
                cutout="canvas"
              />
              <div class="min-w-0 flex-1">
                <p class="truncate text-[0.8125rem] font-medium text-foreground">
                  {{ room.name || room.room_id }}
                </p>
                <p class="truncate text-[0.75rem] text-muted-foreground">
                  {{ networkLabel(room.network) }}
                  <span v-if="room.is_muted"> · Muted</span>
                  <span v-if="room.is_archived"> · Hidden</span>
                </p>
              </div>
            </div>

            <div class="flex shrink-0 items-center gap-1">
              <Button
                type="button"
                :variant="room.is_muted ? 'secondary' : 'ghost'"
                size="sm"
                class="h-8 px-2.5 text-[0.75rem]"
                :aria-pressed="room.is_muted"
                :aria-label="room.is_muted ? `Unmute ${room.name}` : `Mute ${room.name}`"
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
                class="h-8 px-2.5 text-[0.75rem]"
                :aria-pressed="room.is_archived"
                :aria-label="room.is_archived ? `Show ${room.name} in feed` : `Hide ${room.name} from feed`"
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
              Guild opt-in unlocks once the Discord bridge is enabled.
            </p>
          </div>
        </div>
        <span class="shrink-0 rounded-full border border-border bg-background px-2.5 py-1 text-[0.75rem] font-medium text-muted-foreground">
          On hold
        </span>
      </div>

      <DialogFooter class="flex justify-end pt-1">
        <Button
          type="button"
          variant="secondary"
          class="h-11 md:h-9 px-4"
          @click="emit('update:open', false)"
        >
          Done
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
