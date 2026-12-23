import { computed, reactive, ref } from "vue";
import type { UnlistenFn } from "@tauri-apps/api/event";
import {
  cancelSend as ipcCancelSend,
  deleteMessage as ipcDeleteMessage,
  editMessage as ipcEditMessage,
  getFolders,
  logout,
  markRead,
  onRoomsUpdated,
  onSyncState,
  onTimelineItems,
  onTypingUpdate,
  openRoom,
  openRoomAround,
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
  setAppForeground,
  setRoomPinned,
  startupError as ipcStartupError,
  setTyping as ipcSetTyping,
  type Folder,
  type MentionRange,
  type RoomSummary,
  type Session,
  type StartupFailure,
  type SyncStateEvent,
  type TimelineItem,
  type TimelineUpdateEvent,
  type TypingUser,
} from "../lib/ipc";
import {
  clearMediaCache,
  inferMimeFromFile,
  MAX_UPLOAD_BYTES,
  readAudioDuration,
  readVideoMetadata,
} from "../lib/media";
import { showToast, warnQuiet } from "../lib/toast";

const TIMELINE_CACHE_LIMIT = 15;
const timelineCache = new Map<string, TimelineItem[]>();

function touchTimelineCache(roomId: string, items: TimelineItem[]): void {
  if (timelineCache.has(roomId)) {
    timelineCache.delete(roomId);
  }
  timelineCache.set(roomId, items);
  while (timelineCache.size > TIMELINE_CACHE_LIMIT) {
    const oldest = timelineCache.keys().next().value;
    if (!oldest) break;
    timelineCache.delete(oldest);
  }
}

function mergeTimeline(base: TimelineItem[], update: TimelineUpdateEvent): TimelineItem[] {
  if (update.prepend) {
    const seen = new Set(base.map((item) => item.event_id));
    return [...update.items.filter((item) => !seen.has(item.event_id)), ...base];
  }
  const removed = new Set(update.removed);
  let next = base.filter((item) => !removed.has(item.event_id));
  for (const item of update.items) {
    const same = (cur: TimelineItem) =>
      cur.event_id === item.event_id ||
      (!!item.local_echo_id && cur.local_echo_id === item.local_echo_id);
    const at = next.findIndex(same);
    const rest = next.filter((cur) => !same(cur));
    if (at >= 0 && next[at].ts === item.ts) {
      rest.splice(at, 0, item);
    } else if (at >= 0 || rest.length === 0 || item.ts >= rest[0].ts) {
      let pos = rest.length;
      while (pos > 0 && rest[pos - 1].ts > item.ts) {
        pos--;
      }
      rest.splice(pos, 0, item);
    }
    next = rest;
  }
  return next;
}

const session = ref<Session | null>(null);
const rooms = ref<RoomSummary[]>([]);
const folders = ref<Folder[]>([]);
const syncState = ref<SyncStateEvent>({ state: "offline" });
const booting = ref(true);
const startupFailure = ref<StartupFailure | null>(null);
const searchAnchor = ref<{ roomId: string; eventId: string } | null>(null);
const submitting = ref(false);
const error = ref<string | null>(null);

const selectedRoomId = ref<string | null>(null);
const timelineItems = ref<TimelineItem[]>([]);
const typingUsers = ref<TypingUser[]>([]);
const timelineLoading = ref(false);
const paginating = ref(false);
const reachedStart = ref(false);
const sending = ref(false);

const highlightEventId = ref<string | null>(null);

const selectedRoom = computed(() => {
  if (!selectedRoomId.value) {
    return null;
  }
  return rooms.value.find((r) => r.room_id === selectedRoomId.value) ?? null;
});

function formatError(err: unknown): string {
  const raw =
    err instanceof Error ? err.message : typeof err === "string" ? err : "";
  if (!raw) {
    return "Unexpected error";
  }
  if (/M_FORBIDDEN/i.test(raw)) {
    return "Not allowed in this chat.";
  }
  if (/M_LIMIT_EXCEEDED/i.test(raw)) {
    return "Too many requests. Try again in a moment.";
  }
  if (/network|connection|connect|timed? ?out|timeout|dns|unreachable/i.test(raw)) {
    return "Connection failed. Check your internet connection.";
  }
  const line = (raw.split("\n").find((l) => l.trim()) ?? "")
    .replace(/https?:\/\/\S+/g, "")
    .replace(/^(\w+(::\w+)*|[A-Za-z ]*[Ee]rror):\s*/, "")
    .replace(/\s+/g, " ")
    .trim();
  if (!line) {
    return "Unexpected error";
  }
  return line.length > 140 ? `${line.slice(0, 139)}…` : line;
}

const DRAFTS_KEY = "meld.drafts";
const MAX_DRAFTS = 100;

const drafts = reactive(
  (() => {
    try {
      const raw = window.localStorage.getItem(DRAFTS_KEY);
      return new Map<string, string>(raw ? JSON.parse(raw) : []);
    } catch {
      return new Map<string, string>();
    }
  })(),
);

export function getDraft(roomId: string): string {
  return drafts.get(roomId) ?? "";
}

export function setDraft(roomId: string, value: string): void {
  drafts.delete(roomId);
  if (value.trim()) {
    drafts.set(roomId, value);
  }
  while (drafts.size > MAX_DRAFTS) {
    drafts.delete(drafts.keys().next().value as string);
  }
  try {
    window.localStorage.setItem(DRAFTS_KEY, JSON.stringify([...drafts]));
  } catch (err) {
    console.warn("[meld] drafts persist", err);
  }
}

export function clearAllDrafts(): void {
  drafts.clear();
  try {
    window.localStorage.removeItem(DRAFTS_KEY);
    window.localStorage.removeItem("meld-recent-emojis");
  } catch (err) {
    console.warn("[meld] drafts clear", err);
  }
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
      startupFailure.value = await ipcStartupError();
      if (startupFailure.value) {
        booting.value = false;
        return;
      }
      const [
        unlistenRooms,
        unlistenSync,
        unlistenTimeline,
        unlistenTyping,
      ] = await Promise.all([
        onRoomsUpdated((next) => {
          if (active) {
            setRooms(next);
            const ids = new Set(next.map((r) => r.room_id));
            for (const roomId of [...timelineCache.keys()]) {
              if (!ids.has(roomId)) {
                timelineCache.delete(roomId);
              }
            }
            if (selectedRoomId.value && !ids.has(selectedRoomId.value)) {
              clearSelectedRoom();
            }
          }
        }),
        onSyncState((next) => {
          if (active) {
            syncState.value = next;
          }
        }),
        onTimelineItems((update) => {
          const selected = update.room_id === selectedRoomId.value;
          const base = selected ? timelineItems.value : timelineCache.get(update.room_id);
          if (!base) {
            return;
          }
          const next = mergeTimeline(base, update);
          touchTimelineCache(update.room_id, next);
          if (active && selected) {
            timelineItems.value = next;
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
      unlisteners.push(
        unlistenRooms,
        unlistenSync,
        unlistenTimeline,
        unlistenTyping,
      );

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

  const syncForeground = (foreground: boolean) => {
    if (session.value) {
      void setAppForeground(foreground).catch(warnQuiet("app foreground"));
    }
  };
  const onVisibility = () =>
    syncForeground(document.visibilityState === "visible");
  const onFocus = () => syncForeground(true);
  document.addEventListener("visibilitychange", onVisibility);
  window.addEventListener("focus", onFocus);

  return () => {
    active = false;
    document.removeEventListener("visibilitychange", onVisibility);
    window.removeEventListener("focus", onFocus);
    while (unlisteners.length > 0) {
      const unlisten = unlisteners.pop();
      unlisten?.();
    }
  };
}

async function completeOnboarding(): Promise<boolean> {
  submitting.value = true;
  error.value = null;
  try {
    const nextSession = await restoreSession();
    if (!nextSession) {
      return false;
    }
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

function resetSessionState(): void {
  clearMediaCache();
  clearAllDrafts();
  timelineCache.clear();
  session.value = null;
  rooms.value = [];
  folders.value = [];
  selectedRoomId.value = null;
  highlightEventId.value = null;
  timelineItems.value = [];
  typingUsers.value = [];
  syncState.value = { state: "offline" };
}

async function signOut(): Promise<void> {
  submitting.value = true;
  error.value = null;
  try {
    await logout();
    resetSessionState();
  } catch (err) {
    error.value = formatError(err);
  } finally {
    submitting.value = false;
  }
}

async function selectRoom(
  roomId: string,
  targetEventId?: string,
  force = false,
): Promise<void> {
  if (
    !force &&
    selectedRoomId.value === roomId &&
    timelineItems.value.length > 0 &&
    !targetEventId
  ) {
    return;
  }
  selectedRoomId.value = roomId;
  searchAnchor.value = targetEventId ? { roomId, eventId: targetEventId } : null;
  highlightEventId.value = null;
  const cachedItems = timelineCache.get(roomId);
  timelineItems.value = cachedItems ? [...cachedItems] : [];
  typingUsers.value = [];
  timelineLoading.value = !cachedItems || cachedItems.length === 0;
  reachedStart.value = false;
  error.value = null;

  try {
    const items = targetEventId
      ? await openRoomAround(roomId, targetEventId, 40)
      : await openRoom(roomId, 40);
    touchTimelineCache(roomId, items);
    if (selectedRoomId.value === roomId) {
      timelineItems.value = items;
      if (targetEventId) {
        highlightEventId.value = targetEventId;
      } else {
        void markRead(roomId).catch(warnQuiet("mark read"));
      }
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

async function jumpToLatest(): Promise<void> {
  const roomId = selectedRoomId.value;
  if (!roomId) {
    return;
  }
  searchAnchor.value = null;
  highlightEventId.value = null;
  await selectRoom(roomId, undefined, true);
}

function clearHighlightEvent(): void {
  highlightEventId.value = null;
}

function clearSelectedRoom(): void {
  selectedRoomId.value = null;
  highlightEventId.value = null;
  searchAnchor.value = null;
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

async function sendMessage(
  body: string,
  replyTo?: string,
  mentions?: MentionRange[],
): Promise<boolean> {
  const roomId = selectedRoomId.value;
  const trimmed = body.trim();
  if (!roomId || !trimmed) {
    return false;
  }
  error.value = null;
  try {
    await sendText(roomId, body, replyTo, mentions);
    return true;
  } catch (err) {
    error.value = formatError(err);
    return false;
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
  if (!roomId || !eventId || !trimmed) {
    return false;
  }
  error.value = null;
  try {
    await ipcEditMessage(roomId, eventId, body);
    return true;
  } catch (err) {
    error.value = formatError(err);
    return false;
  }
}

async function sendAttachment(
  file: File,
  caption?: string,
  replyTo?: string,
): Promise<boolean> {
  const roomId = selectedRoomId.value;
  if (!roomId) {
    return false;
  }
  if (sending.value) {
    showToast("Wait for the current upload to finish.");
    return false;
  }
  if (file.size === 0) {
    error.value = "Selected file is empty.";
    return false;
  }
  if (file.size > MAX_UPLOAD_BYTES) {
    error.value = "File exceeds the 24 MB limit.";
    return false;
  }

  sending.value = true;
  error.value = null;
  try {
    const mime = inferMimeFromFile(file);
    let durationMs: number | undefined;

    if (mime.startsWith("video/")) {
      const meta = await readVideoMetadata(file);
      durationMs = meta.durationMs;
    } else if (mime.startsWith("audio/")) {
      durationMs = await readAudioDuration(file);
    }

    const buffer = await file.arrayBuffer();
    const trimmedCaption = caption?.trim() ? caption : undefined;

    await ipcSendMedia({
      roomId,
      bytes: new Uint8Array(buffer),
      filename: file.name || "attachment",
      mime,
      caption: trimmedCaption,
      replyTo,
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
  if (!roomId || !filePath) {
    return false;
  }
  if (sending.value) {
    showToast("Wait for the current upload to finish.");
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
  void ipcSetTyping(roomId, typing).catch(warnQuiet("typing"));
}

function markRoomRead(roomId: string): void {
  void markRead(roomId).catch(warnQuiet("mark read"));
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
    showToast(next ? "Pinned" : "Unpinned");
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
    showToast(next ? "Archived" : "Moved back to chats");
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
    showToast(next ? "Muted" : "Unmuted");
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
  };
}
