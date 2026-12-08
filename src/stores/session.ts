import { computed, ref } from "vue";
import type { UnlistenFn } from "@tauri-apps/api/event";
import {
  cancelSend as ipcCancelSend,
  deleteMessage as ipcDeleteMessage,
  editMessage as ipcEditMessage,
  getFolders,
  getRoomCapabilities,
  login,
  logout,
  markRead,
  onRoomsUpdated,
  onSyncState,
  onTimelineItems,
  onTypingUpdate,
  openRoom,
  paginateBack,
  restoreSession,
  retrySend as ipcRetrySend,
  roomsSnapshot,
  saveFolders,
  sendMedia as ipcSendMedia,
  sendReaction,
  sendText,
  sendVoiceNote as ipcSendVoiceNote,
  setRoomArchived,
  setRoomMuted,
  setRoomPinned,
  setTyping as ipcSetTyping,
  type Folder,
  type RoomCapabilities,
  type RoomSummary,
  type Session,
  type SyncStateEvent,
  type TimelineItem,
  type TypingUser,
} from "../lib/ipc";
import {
  clearMediaCache,
  inferMimeFromFile,
  MAX_UPLOAD_BYTES,
  readAudioDuration,
  readImageDimensions,
  readVideoMetadata,
} from "../lib/media";
import { markdownToMatrixHtml } from "../lib/richtext";

const session = ref<Session | null>(null);
const rooms = ref<RoomSummary[]>([]);
const folders = ref<Folder[]>([]);
const syncState = ref<SyncStateEvent>({ state: "offline" });
const booting = ref(true);
const submitting = ref(false);
const error = ref<string | null>(null);

const selectedRoomId = ref<string | null>(null);
const roomCapabilities = ref<RoomCapabilities | null>(null);
const capabilitiesLoading = ref(false);
const timelineItems = ref<TimelineItem[]>([]);
const typingUsers = ref<TypingUser[]>([]);
const timelineLoading = ref(false);
const paginating = ref(false);
const reachedStart = ref(false);
const sending = ref(false);

const selectedRoom = computed(() => {
  if (!selectedRoomId.value) {
    return null;
  }
  return rooms.value.find((r) => r.room_id === selectedRoomId.value) ?? null;
});

function formatError(err: unknown): string {
  if (err instanceof Error) {
    return err.message;
  }
  if (typeof err === "string") {
    return err;
  }
  return "Unexpected error";
}

function sortRooms(list: RoomSummary[]): RoomSummary[] {
  return [...list].sort((a, b) => {
    if (a.is_pinned !== b.is_pinned) {
      return a.is_pinned ? -1 : 1;
    }
    const tsDiff = (b.last_ts ?? 0) - (a.last_ts ?? 0);
    if (tsDiff !== 0) {
      return tsDiff;
    }
    return a.name.localeCompare(b.name);
  });
}

function setRooms(next: RoomSummary[]): void {
  rooms.value = sortRooms(next);
}

async function loadFoldersSafe(): Promise<void> {
  try {
    folders.value = await getFolders();
  } catch {
    folders.value = [];
  }
}

function bootstrap(): () => void {
  let active = true;
  const unlisteners: UnlistenFn[] = [];

  void (async () => {
    booting.value = true;
    error.value = null;
    try {
      const [unlistenRooms, unlistenSync, unlistenTimeline, unlistenTyping] =
        await Promise.all([
          onRoomsUpdated((next) => {
            if (active) {
              setRooms(next);
            }
          }),
          onSyncState((next) => {
            if (active) {
              syncState.value = next;
            }
          }),
          onTimelineItems((update) => {
            if (active && update.room_id === selectedRoomId.value) {
              timelineItems.value = update.items;
            }
          }),
          onTypingUpdate((update) => {
            if (active && update.room_id === selectedRoomId.value) {
              typingUsers.value = update.users;
            }
          }),
        ]);

      if (!active) {
        unlistenRooms();
        unlistenSync();
        unlistenTimeline();
        unlistenTyping();
        return;
      }
      unlisteners.push(unlistenRooms, unlistenSync, unlistenTimeline, unlistenTyping);

      const restored = await restoreSession();
      if (!active) {
        return;
      }
      session.value = restored;
      if (restored) {
        const [snapshot] = await Promise.all([roomsSnapshot(), loadFoldersSafe()]);
        if (active) {
          setRooms(snapshot);
        }
      }
    } catch (err) {
      if (active) {
        error.value = formatError(err);
      }
    } finally {
      if (active) {
        booting.value = false;
      }
    }
  })();

  return () => {
    active = false;
    while (unlisteners.length > 0) {
      const unlisten = unlisteners.pop();
      unlisten?.();
    }
  };
}

async function signIn(
  homeserverUrl: string,
  username: string,
  password: string,
): Promise<boolean> {
  const url = homeserverUrl.trim();
  const user = username.trim();

  if (!url || !user || !password) {
    error.value = "Homeserver URL, username, and password are required.";
    return false;
  }

  submitting.value = true;
  error.value = null;
  try {
    const nextSession = await login(url, user, password);
    session.value = nextSession;
    const [snapshot] = await Promise.all([roomsSnapshot(), loadFoldersSafe()]);
    setRooms(snapshot);
    return true;
  } catch (err) {
    error.value = formatError(err);
    return false;
  } finally {
    submitting.value = false;
  }
}

async function signOut(): Promise<void> {
  submitting.value = true;
  error.value = null;
  try {
    await logout();
    clearMediaCache();
    session.value = null;
    rooms.value = [];
    folders.value = [];
    selectedRoomId.value = null;
    roomCapabilities.value = null;
    capabilitiesLoading.value = false;
    timelineItems.value = [];
    typingUsers.value = [];
    syncState.value = { state: "offline" };
  } catch (err) {
    error.value = formatError(err);
  } finally {
    submitting.value = false;
  }
}

async function selectRoom(roomId: string): Promise<void> {
  if (selectedRoomId.value === roomId && timelineItems.value.length > 0) {
    return;
  }
  selectedRoomId.value = roomId;
  roomCapabilities.value = null;
  capabilitiesLoading.value = true;
  timelineItems.value = [];
  typingUsers.value = [];
  timelineLoading.value = true;
  reachedStart.value = false;
  error.value = null;

  void getRoomCapabilities(roomId)
    .then((caps) => {
      if (selectedRoomId.value === roomId) {
        roomCapabilities.value = caps;
      }
    })
    .catch(() => {})
    .finally(() => {
      if (selectedRoomId.value === roomId) {
        capabilitiesLoading.value = false;
      }
    });

  try {
    const items = await openRoom(roomId, 40);
    if (selectedRoomId.value === roomId) {
      timelineItems.value = items;
      void markRead(roomId).catch(() => {});
    }
  } catch (err) {
    if (selectedRoomId.value === roomId) {
      error.value = formatError(err);
    }
  } finally {
    if (selectedRoomId.value === roomId) {
      timelineLoading.value = false;
    }
  }
}

function clearSelectedRoom(): void {
  selectedRoomId.value = null;
  roomCapabilities.value = null;
  capabilitiesLoading.value = false;
  timelineItems.value = [];
  typingUsers.value = [];
  timelineLoading.value = false;
  paginating.value = false;
  reachedStart.value = false;
}

async function loadOlderMessages(): Promise<void> {
  const roomId = selectedRoomId.value;
  if (!roomId || paginating.value || reachedStart.value) {
    return;
  }
  paginating.value = true;
  try {
    const hitStart = await paginateBack(roomId);
    if (selectedRoomId.value === roomId && hitStart) {
      reachedStart.value = true;
    }
  } catch (err) {
    error.value = formatError(err);
  } finally {
    paginating.value = false;
  }
}

async function sendMessage(body: string, replyTo?: string): Promise<boolean> {
  const roomId = selectedRoomId.value;
  const trimmed = body.trim();
  if (!roomId || !trimmed || sending.value) {
    return false;
  }
  sending.value = true;
  error.value = null;
  try {
    const formatted = markdownToMatrixHtml(body);
    await sendText(roomId, body, formatted, replyTo);
    return true;
  } catch (err) {
    error.value = formatError(err);
    return false;
  } finally {
    sending.value = false;
  }
}

async function toggleReaction(eventId: string, key: string): Promise<void> {
  const roomId = selectedRoomId.value;
  if (!roomId || !eventId || !key.trim()) {
    return;
  }
  error.value = null;
  try {
    await sendReaction(roomId, eventId, key);
  } catch (err) {
    error.value = formatError(err);
  }
}

async function editMessage(eventId: string, body: string): Promise<boolean> {
  const roomId = selectedRoomId.value;
  const trimmed = body.trim();
  if (!roomId || !eventId || !trimmed || sending.value) {
    return false;
  }
  sending.value = true;
  error.value = null;
  try {
    const formatted = markdownToMatrixHtml(body);
    await ipcEditMessage(roomId, eventId, body, formatted);
    return true;
  } catch (err) {
    error.value = formatError(err);
    return false;
  } finally {
    sending.value = false;
  }
}

async function sendAttachment(
  file: File,
  caption?: string,
  replyTo?: string,
): Promise<boolean> {
  const roomId = selectedRoomId.value;
  if (!roomId || sending.value) {
    return false;
  }
  if (file.size === 0) {
    error.value = "Selected file is empty.";
    return false;
  }
  if (file.size > MAX_UPLOAD_BYTES) {
    error.value = "File exceeds the 24 MB homeserver limit.";
    return false;
  }

  sending.value = true;
  error.value = null;
  try {
    const mime = inferMimeFromFile(file);
    let width: number | undefined;
    let height: number | undefined;
    let durationMs: number | undefined;

    if (mime.startsWith("image/")) {
      const dims = await readImageDimensions(file);
      width = dims.width;
      height = dims.height;
    } else if (mime.startsWith("video/")) {
      const meta = await readVideoMetadata(file);
      width = meta.width;
      height = meta.height;
      durationMs = meta.durationMs;
    } else if (mime.startsWith("audio/")) {
      durationMs = await readAudioDuration(file);
    }

    const buffer = await file.arrayBuffer();
    const trimmedCaption = caption?.trim() ? caption : undefined;
    const formattedCaption = trimmedCaption
      ? markdownToMatrixHtml(trimmedCaption)
      : undefined;

    await ipcSendMedia({
      roomId,
      bytes: new Uint8Array(buffer),
      filename: file.name || "attachment",
      mime,
      caption: trimmedCaption,
      formattedCaption,
      replyTo,
      width,
      height,
      durationMs,
    });
    return true;
  } catch (err) {
    error.value = formatError(err);
    return false;
  } finally {
    sending.value = false;
  }
}

async function sendVoiceNote(
  filePath: string,
  durationMs: number,
  replyTo?: string,
): Promise<boolean> {
  const roomId = selectedRoomId.value;
  if (!roomId || !filePath || sending.value) {
    return false;
  }
  sending.value = true;
  error.value = null;
  try {
    await ipcSendVoiceNote(roomId, filePath, durationMs, replyTo);
    return true;
  } catch (err) {
    error.value = formatError(err);
    return false;
  } finally {
    sending.value = false;
  }
}

async function deleteMessage(eventId: string): Promise<void> {
  const roomId = selectedRoomId.value;
  if (!roomId || !eventId) {
    return;
  }
  error.value = null;
  try {
    await ipcDeleteMessage(roomId, eventId);
  } catch (err) {
    error.value = formatError(err);
  }
}

async function retryMessageSend(localEchoId: string): Promise<void> {
  const roomId = selectedRoomId.value;
  if (!roomId || !localEchoId) {
    return;
  }
  error.value = null;
  try {
    await ipcRetrySend(roomId, localEchoId);
  } catch (err) {
    error.value = formatError(err);
  }
}

async function cancelMessageSend(localEchoId: string): Promise<void> {
  const roomId = selectedRoomId.value;
  if (!roomId || !localEchoId) {
    return;
  }
  error.value = null;
  try {
    await ipcCancelSend(roomId, localEchoId);
  } catch (err) {
    error.value = formatError(err);
  }
}

function sendTypingNotice(roomId: string, typing: boolean): void {
  void ipcSetTyping(roomId, typing).catch(() => {});
}

function markRoomRead(roomId: string): void {
  void markRead(roomId).catch(() => {});
}

function patchRoom(roomId: string, patch: Partial<RoomSummary>): void {
  const next = rooms.value.map((r) =>
    r.room_id === roomId ? { ...r, ...patch } : r,
  );
  rooms.value = sortRooms(next);
}

async function togglePin(roomId: string): Promise<void> {
  const room = rooms.value.find((r) => r.room_id === roomId);
  if (!room) {
    return;
  }
  const next = !room.is_pinned;
  patchRoom(roomId, { is_pinned: next });
  try {
    await setRoomPinned(roomId, next);
  } catch (err) {
    patchRoom(roomId, { is_pinned: !next });
    error.value = formatError(err);
  }
}

async function toggleArchive(roomId: string): Promise<void> {
  const room = rooms.value.find((r) => r.room_id === roomId);
  if (!room) {
    return;
  }
  const next = !room.is_archived;
  patchRoom(roomId, { is_archived: next });
  try {
    await setRoomArchived(roomId, next);
  } catch (err) {
    patchRoom(roomId, { is_archived: !next });
    error.value = formatError(err);
  }
}

async function toggleMute(roomId: string): Promise<void> {
  const room = rooms.value.find((r) => r.room_id === roomId);
  if (!room) {
    return;
  }
  const next = !room.is_muted;
  patchRoom(roomId, { is_muted: next });
  try {
    await setRoomMuted(roomId, next);
  } catch (err) {
    patchRoom(roomId, { is_muted: !next });
    error.value = formatError(err);
  }
}

async function persistFolders(next: Folder[]): Promise<void> {
  const prev = folders.value;
  folders.value = next;
  try {
    await saveFolders(next);
  } catch (err) {
    folders.value = prev;
    error.value = formatError(err);
  }
}

async function createFolder(name: string): Promise<Folder | null> {
  const trimmed = name.trim();
  if (!trimmed) {
    return null;
  }
  const id = `f_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`;
  const folder: Folder = {
    id,
    name: trimmed,
    position: folders.value.length,
    rooms: [],
  };
  await persistFolders([...folders.value, folder]);
  return folder;
}

async function renameFolder(folderId: string, name: string): Promise<void> {
  const trimmed = name.trim();
  if (!trimmed) {
    return;
  }
  const next = folders.value.map((f) =>
    f.id === folderId ? { ...f, name: trimmed } : f,
  );
  await persistFolders(next);
}

async function deleteFolder(folderId: string): Promise<void> {
  const next = folders.value
    .filter((f) => f.id !== folderId)
    .map((f, idx) => ({ ...f, position: idx }));
  await persistFolders(next);
}

async function toggleRoomInFolder(
  folderId: string,
  roomId: string,
): Promise<void> {
  const next = folders.value.map((f) => {
    if (f.id !== folderId) {
      return f;
    }
    const exists = f.rooms.includes(roomId);
    return {
      ...f,
      rooms: exists
        ? f.rooms.filter((id) => id !== roomId)
        : [...f.rooms, roomId],
    };
  });
  await persistFolders(next);
}

export function useSessionStore() {
  return {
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
    bootstrap,
    signIn,
    signOut,
    selectRoom,
    clearSelectedRoom,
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
  };
}
