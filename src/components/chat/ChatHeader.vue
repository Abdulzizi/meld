<script setup lang="ts">
import { computed } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import Archive01Icon from "@hugeicons/core-free-icons/Archive01Icon";
import ArrowLeft01Icon from "@hugeicons/core-free-icons/ArrowLeft01Icon";
import Folder01Icon from "@hugeicons/core-free-icons/Folder01Icon";
import FolderAddIcon from "@hugeicons/core-free-icons/FolderAddIcon";
import InformationCircleIcon from "@hugeicons/core-free-icons/InformationCircleIcon";
import MoreHorizontalIcon from "@hugeicons/core-free-icons/MoreHorizontalIcon";
import Notification01Icon from "@hugeicons/core-free-icons/Notification01Icon";
import NotificationOff01Icon from "@hugeicons/core-free-icons/NotificationOff01Icon";
import PinIcon from "@hugeicons/core-free-icons/PinIcon";
import PinOffIcon from "@hugeicons/core-free-icons/PinOffIcon";
import Search01Icon from "@hugeicons/core-free-icons/Search01Icon";
import type { Folder, RoomSummary } from "@/lib/ipc";
import RoomAvatar from "../RoomAvatar.vue";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

const props = defineProps<{
  room: RoomSummary;
  typingSubtitle: string;
  roomSubtitle: string;
  folders: Folder[];
  searchOpen: boolean;
  infoOpen: boolean;
}>();

const emit = defineEmits<{
  (e: "back"): void;
  (e: "toggle-search"): void;
  (e: "toggle-info"): void;
  (e: "toggle-pin"): void;
  (e: "toggle-mute"): void;
  (e: "toggle-archive"): void;
  (e: "toggle-folder", folderId: string): void;
  (e: "open-categories"): void;
}>();

const isMacDesktop =
  typeof navigator !== "undefined" &&
  /Mac/i.test(navigator.platform || navigator.userAgent) &&
  !/iPhone|iPad|Android/i.test(navigator.userAgent);

const roomTitle = computed(() => props.room.name || props.room.room_id);

function isRoomInFolder(folder: Folder): boolean {
  return folder.rooms.includes(props.room.room_id);
}
</script>

<template>
  <div class="pointer-events-auto flex flex-col">
    <div
      v-if="isMacDesktop"
      data-tauri-drag-region
      class="md:hidden h-7 shrink-0"
    />
    <header
      data-tauri-drag-region
      class="surface-glass h-[calc(56px+env(safe-area-inset-top))] pt-[env(safe-area-inset-top)] pl-[calc(0.5rem+env(safe-area-inset-left))] pr-[calc(0.5rem+env(safe-area-inset-right))] md:h-14 md:pt-0 md:px-4 border-b border-border flex items-center justify-between gap-3 shrink-0"
    >
      <div data-tauri-drag-region class="flex items-center gap-2.5 md:gap-3 min-w-0 flex-1">
        <button
          type="button"
          class="md:hidden inline-flex h-11 w-11 items-center justify-center rounded-[10px] text-accent-text hover:bg-row-hover transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 shrink-0"
          aria-label="Back to chats"
          @click="emit('back')"
        >
          <HugeiconsIcon
            :icon="ArrowLeft01Icon"
            :size="20"
            :stroke-width="1.75"
            aria-hidden="true"
          />
        </button>

        <button
          type="button"
          title="Chat info & shared media"
          class="flex items-center gap-2.5 md:gap-3 min-w-0 rounded-[10px] py-1 pr-2 text-left transition-colors hover:bg-row-hover focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
          @click="emit('toggle-info')"
        >
          <RoomAvatar
            :name="roomTitle"
            :room-id="room.room_id"
            :network="room.network"
            :avatar-url="room.avatar_url"
            :is-dm="room.is_dm"
            size="sm"
            cutout="canvas"
          />

          <div class="min-w-0 flex flex-col gap-0.5">
            <h2 class="text-[0.9375rem] font-semibold tracking-[-0.01em] text-foreground truncate leading-tight">
              {{ roomTitle }}
            </h2>
            <span
              class="text-[0.75rem] truncate leading-tight"
              :class="typingSubtitle ? 'text-accent-text font-medium' : 'text-muted-foreground'"
            >
              {{ typingSubtitle || roomSubtitle }}
            </span>
          </div>
        </button>
      </div>

      <div class="flex items-center gap-1 shrink-0">
        <div class="hidden md:flex items-center gap-1">
          <Tooltip>
            <TooltipTrigger as-child>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Search in chat"
                :aria-pressed="searchOpen"
                :class="searchOpen ? 'bg-accent text-accent-text' : undefined"
                @click="emit('toggle-search')"
              >
                <HugeiconsIcon
                  :icon="Search01Icon"
                  :size="18"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              Search in chat (Cmd+F)
            </TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger as-child>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Chat info"
                :aria-pressed="infoOpen"
                :class="infoOpen ? 'bg-accent text-accent-text' : undefined"
                @click="emit('toggle-info')"
              >
                <HugeiconsIcon
                  :icon="InformationCircleIcon"
                  :size="18"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              Chat info
            </TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger as-child>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                :aria-label="room.is_pinned ? 'Unpin chat' : 'Pin chat'"
                :aria-pressed="room.is_pinned"
                :class="room.is_pinned ? 'bg-accent text-accent-text' : undefined"
                @click="emit('toggle-pin')"
              >
                <HugeiconsIcon
                  :icon="PinIcon"
                  :size="18"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              {{ room.is_pinned ? "Unpin chat" : "Pin chat" }}
            </TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger as-child>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                :aria-label="room.is_muted ? 'Unmute chat' : 'Mute chat'"
                :aria-pressed="room.is_muted"
                :class="room.is_muted ? 'bg-accent text-accent-text' : undefined"
                @click="emit('toggle-mute')"
              >
                <HugeiconsIcon
                  :icon="room.is_muted ? NotificationOff01Icon : Notification01Icon"
                  :size="18"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              {{ room.is_muted ? "Unmute chat" : "Mute chat" }}
            </TooltipContent>
          </Tooltip>
        </div>

        <div class="hidden lg:flex items-center gap-1">
          <Tooltip>
            <TooltipTrigger as-child>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                :aria-label="room.is_archived ? 'Unarchive chat' : 'Archive chat'"
                :aria-pressed="room.is_archived"
                :class="room.is_archived ? 'bg-accent text-accent-text' : undefined"
                @click="emit('toggle-archive')"
              >
                <HugeiconsIcon
                  :icon="Archive01Icon"
                  :size="18"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              {{ room.is_archived ? "Unarchive chat" : "Archive chat" }}
            </TooltipContent>
          </Tooltip>

          <DropdownMenu>
            <Tooltip>
              <TooltipTrigger as-child>
                <DropdownMenuTrigger as-child>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Assign categories"
                  >
                    <HugeiconsIcon
                      :icon="Folder01Icon"
                      :size="18"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                  </Button>
                </DropdownMenuTrigger>
              </TooltipTrigger>
              <TooltipContent side="bottom">Assign categories</TooltipContent>
            </Tooltip>

            <DropdownMenuContent align="end" class="w-52">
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
                :model-value="isRoomInFolder(folder)"
                @select.prevent
                @update:model-value="emit('toggle-folder', folder.id)"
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
        </div>

        <div class="lg:hidden">
          <DropdownMenu>
            <Tooltip>
              <TooltipTrigger as-child>
                <DropdownMenuTrigger as-child>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Chat actions"
                  >
                    <HugeiconsIcon
                      :icon="MoreHorizontalIcon"
                      :size="20"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                  </Button>
                </DropdownMenuTrigger>
              </TooltipTrigger>
              <TooltipContent side="bottom">More actions</TooltipContent>
            </Tooltip>

            <DropdownMenuContent align="end" class="w-56">
              <DropdownMenuItem @select="emit('toggle-info')">
                <HugeiconsIcon
                  :icon="InformationCircleIcon"
                  :size="16"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>Chat info</span>
              </DropdownMenuItem>
              <DropdownMenuItem class="md:hidden" @select="emit('toggle-search')">
                <HugeiconsIcon
                  :icon="Search01Icon"
                  :size="16"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>Search in chat</span>
              </DropdownMenuItem>
              <DropdownMenuItem class="md:hidden" @select="emit('toggle-pin')">
                <HugeiconsIcon
                  :icon="room.is_pinned ? PinOffIcon : PinIcon"
                  :size="16"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>{{ room.is_pinned ? "Unpin chat" : "Pin chat" }}</span>
              </DropdownMenuItem>
              <DropdownMenuItem class="md:hidden" @select="emit('toggle-mute')">
                <HugeiconsIcon
                  :icon="room.is_muted ? Notification01Icon : NotificationOff01Icon"
                  :size="16"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>{{ room.is_muted ? "Unmute chat" : "Mute chat" }}</span>
              </DropdownMenuItem>
              <DropdownMenuItem @select="emit('toggle-archive')">
                <HugeiconsIcon
                  :icon="Archive01Icon"
                  :size="16"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>{{ room.is_archived ? "Unarchive chat" : "Archive chat" }}</span>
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
                :model-value="isRoomInFolder(folder)"
                @select.prevent
                @update:model-value="emit('toggle-folder', folder.id)"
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
        </div>
      </div>
    </header>
  </div>
</template>
