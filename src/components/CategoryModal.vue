<script setup lang="ts">
import { nextTick, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import Delete02Icon from "@hugeicons/core-free-icons/Delete02Icon";
import Folder01Icon from "@hugeicons/core-free-icons/Folder01Icon";
import PencilEdit01Icon from "@hugeicons/core-free-icons/PencilEdit01Icon";
import PlusSignIcon from "@hugeicons/core-free-icons/PlusSignIcon";
import Tick02Icon from "@hugeicons/core-free-icons/Tick02Icon";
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
import type { Folder } from "@/lib/ipc";

const props = defineProps<{
  open: boolean;
  folders: Folder[];
}>();

const emit = defineEmits<{
  (e: "update:open", value: boolean): void;
  (e: "create", name: string): void;
  (e: "rename", folderId: string, name: string): void;
  (e: "delete", folderId: string): void;
}>();

const newName = ref("");
const editingId = ref<string | null>(null);
const editValue = ref("");

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) {
      editingId.value = null;
      editValue.value = "";
    }
  },
);

function toText(value: string | number | undefined): string {
  return value === undefined ? "" : String(value);
}

function handleNewNameUpdate(value: string | number | undefined): void {
  newName.value = toText(value);
}

function handleEditValueUpdate(value: string | number | undefined): void {
  editValue.value = toText(value);
}

function handleCreate(): void {
  const trimmed = newName.value.trim();
  if (!trimmed) {
    return;
  }
  emit("create", trimmed);
  newName.value = "";
}

async function startEdit(folder: Folder): Promise<void> {
  editingId.value = folder.id;
  editValue.value = folder.name;
  await nextTick();
  const input = document.getElementById(`rename-${folder.id}`);
  if (input instanceof HTMLInputElement) {
    input.focus();
    input.select();
  } else {
    input?.focus();
  }
}

function cancelEdit(): void {
  editingId.value = null;
  editValue.value = "";
}

function commitEdit(folderId: string): void {
  const trimmed = editValue.value.trim();
  if (!trimmed) {
    return;
  }
  const existing = props.folders.find((folder) => folder.id === folderId);
  if (!existing || existing.name !== trimmed) {
    emit("rename", folderId, trimmed);
  }
  editingId.value = null;
  editValue.value = "";
}

function handleDialogEscape(event: KeyboardEvent): void {
  if (editingId.value !== null) {
    event.preventDefault();
    cancelEdit();
  }
}

function formatRoomCount(count: number): string {
  return `${count} ${count === 1 ? "chat" : "chats"}`;
}
</script>

<template>
  <Dialog :open="open" @update:open="emit('update:open', $event)">
    <DialogContent class="gap-5 p-5 sm:p-6" @escape-key-down="handleDialogEscape">
      <DialogHeader class="pr-8">
        <DialogTitle class="text-[1.0625rem] font-semibold tracking-[-0.02em]">
          Categories
        </DialogTitle>
        <DialogDescription class="text-[0.8125rem] text-muted-foreground">
          Group chats across networks into custom sidebar filters.
        </DialogDescription>
      </DialogHeader>

      <form @submit.prevent="handleCreate">
        <label
          for="new-category-name"
          class="block mb-1.5 text-[0.8125rem] font-medium text-foreground"
        >
          New category
        </label>
        <div class="flex items-center gap-2">
          <Input
            id="new-category-name"
            :model-value="newName"
            type="text"
            placeholder="Work, Family, Projects"
            class="flex-1 min-w-0"
            @update:model-value="handleNewNameUpdate"
          />
          <Button
            type="submit"
            class="h-11 md:h-10 px-3.5 shrink-0"
            :disabled="!newName.trim()"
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

      <ul
        v-else
        class="flex flex-col gap-2 max-h-[280px] overflow-y-auto pr-0.5"
      >
        <li
          v-for="folder in folders"
          :key="folder.id"
          class="flex min-h-[52px] items-center justify-between gap-2.5 rounded-[10px] border border-border bg-background px-3 py-2"
        >
          <template v-if="editingId === folder.id">
            <label :for="'rename-' + folder.id" class="sr-only">
              Rename {{ folder.name }}
            </label>
            <Input
              :id="'rename-' + folder.id"
              :model-value="editValue"
              type="text"
              class="flex-1 min-w-0 h-9 md:h-8 text-[0.875rem]"
              @update:model-value="handleEditValueUpdate"
              @keydown.enter.prevent="commitEdit(folder.id)"
              @keydown.esc.stop.prevent="cancelEdit"
            />
            <div class="flex items-center gap-1.5 md:gap-1 shrink-0">
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                class="h-11 w-11 md:h-8 md:w-8"
                aria-label="Save name"
                :disabled="!editValue.trim()"
                @click="commitEdit(folder.id)"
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
                class="h-11 w-11 md:h-8 md:w-8"
                aria-label="Cancel rename"
                @click="cancelEdit"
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
                  {{ formatRoomCount(folder.rooms.length) }}
                </span>
              </div>
            </div>
            <div class="flex items-center gap-1.5 md:gap-1 shrink-0">
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                class="h-11 w-11 md:h-8 md:w-8"
                :aria-label="'Rename ' + folder.name"
                @click="startEdit(folder)"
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
                class="h-11 w-11 md:h-8 md:w-8"
                :aria-label="'Delete ' + folder.name"
                @click="emit('delete', folder.id)"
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
