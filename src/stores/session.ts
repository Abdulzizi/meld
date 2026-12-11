import { computed, ref } from "vue";
import type { UnlistenFn } from "@tauri-apps/api/event";
import {
  cancelSend as ipcCancelSend,
  closeThread as ipcCloseThread,
  deleteMessage as ipcDeleteMessage,
  editMessage as ipcEditMessage,
  getFolders,
  getRoomCapabilities,
  login,
  logout,
  markRead,
  onRoomsUpdated,
  onSessionExpired,
  onSyncState,
  onThreadItems,
  onTimelineItems,
  onTypingUpdate,
  openRoom,
  openThread as ipcOpenThread,
  paginateBack,
  paginateThreadBack as ipcPaginateThreadBack,
  restoreSession,
  retrySend as ipcRetrySend,
  roomsSnapshot,
  saveFolders,
  sendMedia as ipcSendMedia,
  sendReaction,
  sendText,
  sendThreadText as ipcSendThreadText,
  sendVoiceNote as ipcSendVoiceNote,
  setRoomArchived,
  setRoomMuted,
  setAppForeground,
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
import { showToast, warnQuiet } from "../lib/toast";

const TIMELINE_CACHE_LIMIT = 15;
const timelineCache = new Map<string, TimelineItem[]>();
const capabilitiesCache = new Map<string, RoomCapabilities>();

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

function setCapabilitiesCache(roomId: string, caps: RoomCapabilities): void {
  if (capabilitiesCache.has(roomId)) {
    capabilitiesCache.delete(roomId);
  }
  capabilitiesCache.set(roomId, caps);
  while (capabilitiesCache.size > 60) {
    const oldest = capabilitiesCache.keys().next().value;
    if (!oldest) break;
    capabilitiesCache.delete(oldest);
  }
}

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

const activeThreadRoot = ref<TimelineItem | null>(null);
const threadItems = ref<TimelineItem[]>([]);
const threadLoading = ref(false);
const threadPaginating = ref(false);
const threadReachedStart = ref(false);
const threadSending = ref(false);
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
    return "Can't reach the server. Check your connection.";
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

const drafts = (() => {
  try {
    const raw = window.localStorage.getItem(DRAFTS_KEY);
    return new Map<string, string>(raw ? JSON.parse(raw) : []);
  } catch {
    return new Map<string, string>();
  }
})();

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
      const [
        unlistenRooms,
        unlistenSync,
        unlistenTimeline,
        unlistenThread,
        unlistenTyping,
        unlistenExpired,
      ] = await Promise.all([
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
          touchTimelineCache(update.room_id, update.items);
          if (active && update.room_id === selectedRoomId.value) {
            timelineItems.value = update.items;
          }
        }),
        onThreadItems((update) => {
          if (
            active &&
            update.room_id === selectedRoomId.value &&
            update.root_event_id === activeThreadRoot.value?.event_id
          ) {
            threadItems.value = update.items;
          }
        }),
        onTypingUpdate((update) => {
          if (active && update.room_id === selectedRoomId.value) {
            typingUsers.value = update.users;
          }
        }),
        onSessionExpired(() => {
          if (active) {
            resetSessionState();
            error.value = "Your session expired. Sign in again.";
          }
        }),
      ]);

      if (!active) {
        unlistenRooms();
        unlistenSync();
        unlistenTimeline();
        unlistenThread();
        unlistenTyping();
        unlistenExpired();
        return;
      }
      unlisteners.push(
        unlistenRooms,
        unlistenSync,
        unlistenTimeline,
        unlistenThread,
        unlistenTyping,
        unlistenExpired,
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

function resetSessionState(): void {
  clearMediaCache();
  timelineCache.clear();
  capabilitiesCache.clear();
  session.value = null;
  rooms.value = [];
  folders.value = [];
  selectedRoomId.value = null;
  roomCapabilities.value = null;
  capabilitiesLoading.value = false;
  activeThreadRoot.value = null;
  threadItems.value = [];
  threadLoading.value = false;
  threadPaginating.value = false;
  threadReachedStart.value = false;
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
): Promise<void> {
  if (selectedRoomId.value === roomId && timelineItems.value.length > 0) {
    if (targetEventId) {
      await focusRoomEvent(roomId, targetEventId);
    }
    return;
  }
  selectedRoomId.value = roomId;
  const cachedCaps = capabilitiesCache.get(roomId) ?? null;
  roomCapabilities.value = cachedCaps;
  capabilitiesLoading.value = cachedCaps === null;
  activeThreadRoot.value = null;
  threadItems.value = [];
  threadLoading.value = false;
  threadPaginating.value = false;
  threadReachedStart.value = false;
  highlightEventId.value = null;
  const cachedItems = timelineCache.get(roomId);
  timelineItems.value = cachedItems ? [...cachedItems] : [];
  typingUsers.value = [];
  timelineLoading.value = !cachedItems || cachedItems.length === 0;
  reachedStart.value = false;
  error.value = null;

  void getRoomCapabilities(roomId)
    .then((caps) => {
      setCapabilitiesCache(roomId, caps);
      if (selectedRoomId.value === roomId) {
        roomCapabilities.value = caps;
      }
    })
    .catch(warnQuiet("room capabilities"))
    .finally(() => {
      if (selectedRoomId.value === roomId) {
        capabilitiesLoading.value = false;
      }
    });

  try {
    const items = await openRoom(roomId, 40);
    touchTimelineCache(roomId, items);
    if (selectedRoomId.value === roomId) {
      timelineItems.value = items;
      void markRead(roomId).catch(warnQuiet("mark read"));
      if (targetEventId) {
        await focusRoomEvent(roomId, targetEventId);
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

async function focusRoomEvent(roomId: string, eventId: string): Promise<void> {
  for (let attempt = 0; attempt < 6; attempt += 1) {
    if (selectedRoomId.value !== roomId) {
      return;
    }
    if (timelineItems.value.some((it) => it.event_id === eventId)) {
      highlightEventId.value = eventId;
      return;
    }
    if (reachedStart.value) {
      return;
    }
    try {
      const hitStart = await paginateBack(roomId);
      if (selectedRoomId.value !== roomId) {
        return;
      }
      if (hitStart) {
        reachedStart.value = true;
      }
    } catch (err) {
      warnQuiet("focus event")(err);
      return;
    }
  }
  if (
    selectedRoomId.value === roomId &&
    timelineItems.value.some((it) => it.event_id === eventId)
  ) {
    highlightEventId.value = eventId;
  }
}

function clearHighlightEvent(): void {
  highlightEventId.value = null;
}

function clearSelectedRoom(): void {
  selectedRoomId.value = null;
  roomCapabilities.value = null;
  capabilitiesLoading.value = false;
  activeThreadRoot.value = null;
  threadItems.value = [];
  threadLoading.value = false;
  threadPaginating.value = false;
  threadReachedStart.value = false;
  highlightEventId.value = null;
  void ipcCloseThread().catch(warnQuiet("close thread"));
  timelineItems.value = [];
  typingUsers.value = [];
  timelineLoading.value = false;
  paginating.value = false;
  reachedStart.value = false;
}

async function openThreadDrawer(rootItem: TimelineItem): Promise<void> {
  const roomId = selectedRoomId.value;
  if (!roomId || !rootItem.event_id.startsWith("$")) {
    return;
  }
  activeThreadRoot.value = rootItem;
  threadItems.value = [];
  threadLoading.value = true;
  threadPaginating.value = false;
  threadReachedStart.value = false;
  error.value = null;
  try {
    const items = await ipcOpenThread(roomId, rootItem.event_id, 40);
    if (
      selectedRoomId.value === roomId &&
      activeThreadRoot.value?.event_id === rootItem.event_id
    ) {
      threadItems.value = items;
    }
  } catch (err) {
    if (activeThreadRoot.value?.event_id === rootItem.event_id) {
      error.value = formatError(err);
    }
  } finally {
    if (activeThreadRoot.value?.event_id === rootItem.event_id) {
      threadLoading.value = false;
    }
  }
}

function closeThreadDrawer(): void {
  activeThreadRoot.value = null;
  threadItems.value = [];
  threadLoading.value = false;
  threadPaginating.value = false;
  threadReachedStart.value = false;
  void ipcCloseThread().catch(warnQuiet("close thread"));
}

async function loadOlderThreadMessages(): Promise<void> {
  const roomId = selectedRoomId.value;
  const rootId = activeThreadRoot.value?.event_id;
  if (!roomId || !rootId || threadPaginating.value || threadReachedStart.value) {
    return;
  }
  threadPaginating.value = true;
  try {
    const hitStart = await ipcPaginateThreadBack(roomId, rootId);
    if (
      selectedRoomId.value === roomId &&
      activeThreadRoot.value?.event_id === rootId &&
      hitStart
    ) {
      threadReachedStart.value = true;
    }
  } catch (err) {
    error.value = formatError(err);
  } finally {
    threadPaginating.value = false;
  }
}

async function sendThreadMessage(body: string): Promise<boolean> {
  const roomId = selectedRoomId.value;
  const rootId = activeThreadRoot.value?.event_id;
  const trimmed = body.trim();
  if (!roomId || !rootId || !trimmed || threadSending.value) {
    return false;
  }
  threadSending.value = true;
  error.value = null;
  try {
    const formatted = markdownToMatrixHtml(body);
    await ipcSendThreadText(roomId, rootId, body, formatted);
    return true;
  } catch (err) {
    error.value = formatError(err);
    return false;
  } finally {
    threadSending.value = false;
  }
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
  if (!roomId || !trimmed) {
    return false;
  }
  error.value = null;
  try {
    const formatted = markdownToMatrixHtml(body);
    await sendText(roomId, body, formatted, replyTo);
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
    const formatted = markdownToMatrixHtml(body);
    await ipcEditMessage(roomId, eventId, body, formatted);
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
  };
}
