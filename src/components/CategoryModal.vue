<script setup lang="ts">
import { ref } from "vue";
import type { Folder } from "../lib/ipc";

defineProps<{
  folders: Folder[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "create", name: string): void;
  (e: "rename", folderId: string, name: string): void;
  (e: "delete", folderId: string): void;
}>();

const newName = ref("");
const editingId = ref<string | null>(null);
const editValue = ref("");

function handleCreate(): void {
  const trimmed = newName.value.trim();
  if (!trimmed) {
    return;
  }
  emit("create", trimmed);
  newName.value = "";
}

function startEdit(folder: Folder): void {
  editingId.value = folder.id;
  editValue.value = folder.name;
}

function commitEdit(folderId: string): void {
  const trimmed = editValue.value.trim();
  if (trimmed) {
    emit("rename", folderId, trimmed);
  }
  editingId.value = null;
}
</script>

<template>
  <div class="modal-backdrop" @click.self="emit('close')">
    <section class="modal-card" role="dialog" aria-modal="true" aria-label="Manage categories">
      <header class="modal-header">
        <h2>Categories</h2>
        <button type="button" class="ghost-btn" @click="emit('close')">Done</button>
      </header>

      <form class="create-row" @submit.prevent="handleCreate">
        <input
          v-model="newName"
          type="text"
          placeholder="New category name (e.g. Work, Family)"
          class="modal-input"
        />
        <button type="submit" class="primary-small-btn" :disabled="!newName.trim()">
          Create
        </button>
      </form>

      <p v-if="folders.length === 0" class="muted-state empty-note">
        No categories yet. Create one above, then right-click any chat or use the Category button inside a chat to assign it.
      </p>

      <ul v-else class="folder-list">
        <li v-for="folder in folders" :key="folder.id" class="folder-row">
          <template v-if="editingId === folder.id">
            <input
              v-model="editValue"
              type="text"
              class="modal-input"
              @keydown.enter.prevent="commitEdit(folder.id)"
              @keydown.esc.prevent="editingId = null"
            />
            <button type="button" class="ghost-btn" @click="commitEdit(folder.id)">
              Save
            </button>
          </template>
          <template v-else>
            <div class="folder-info">
              <span class="folder-name">{{ folder.name }}</span>
              <span class="folder-count">{{ folder.rooms.length }} chats</span>
            </div>
            <div class="folder-actions">
              <button type="button" class="ghost-btn" @click="startEdit(folder)">
                Rename
              </button>
              <button
                type="button"
                class="ghost-btn danger-btn"
                @click="emit('delete', folder.id)"
              >
                Delete
              </button>
            </div>
          </template>
        </li>
      </ul>
    </section>
  </div>
</template>

<style scoped>
.modal-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.42);
  display: grid;
  place-items: center;
  padding: calc(16px + env(safe-area-inset-top)) calc(12px + env(safe-area-inset-right)) calc(16px + env(safe-area-inset-bottom)) calc(12px + env(safe-area-inset-left));
  z-index: 40;
}

.modal-card {
  width: 100%;
  max-width: 420px;
  max-height: calc(100dvh - 32px - env(safe-area-inset-top) - env(safe-area-inset-bottom));
  overflow-y: auto;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 14px;
  padding: 16px;
  box-shadow: 0 18px 42px rgba(0, 0, 0, 0.28);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.modal-header h2 {
  margin: 0;
  font-size: 1rem;
  font-weight: 600;
}

.create-row {
  display: flex;
  gap: 8px;
}

.modal-input {
  flex: 1;
  min-width: 0;
  height: 34px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--input-bg);
  color: var(--text);
  font: inherit;
  font-size: 0.8125rem;
  outline: none;
}

.modal-input:focus {
  border-color: var(--accent);
}

.primary-small-btn {
  height: 34px;
  padding: 0 12px;
  border: none;
  border-radius: 8px;
  background: var(--accent);
  color: var(--accent-text);
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 500;
  cursor: pointer;
  flex-shrink: 0;
}

.primary-small-btn:disabled {
  opacity: 0.55;
  cursor: default;
}

.empty-note {
  line-height: 1.45;
}

.folder-list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 280px;
  overflow-y: auto;
}

.folder-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 8px;
  border: 1px solid var(--border);
}

.folder-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.folder-name {
  font-size: 0.875rem;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.folder-count {
  font-size: 0.75rem;
  color: var(--text-muted);
}

.folder-actions {
  display: flex;
  gap: 6px;
  flex-shrink: 0;
}

.danger-btn {
  color: var(--danger);
}

@media (max-width: 480px) {
  .modal-card {
    padding: 14px;
  }

  .folder-row {
    padding: 8px;
  }
}
</style>
