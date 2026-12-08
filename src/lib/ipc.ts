import { invoke } from "@tauri-apps/api/core";
import { listen, type UnlistenFn } from "@tauri-apps/api/event";

export type Network = "matrix" | "whatsapp" | "telegram" | "discord";

export interface Session {
  homeserver_url: string;
  user_id: string;
  device_id: string;
}

export interface RoomSummary {
  room_id: string;
  name: string;
  avatar_url?: string;
  network: Network;
  is_dm: boolean;
  is_pinned: boolean;
  is_archived: boolean;
  is_muted: boolean;
  unread_count: number;
  highlight_count: number;
  last_preview?: string;
  last_ts?: number;
}

export interface Folder {
  id: string;
  name: string;
  position: number;
  rooms: string[];
}

export interface ReplyTo {
  event_id: string;
  sender: string;
  sender_name?: string;
  preview: string;
}

export interface ReactionGroup {
  key: string;
  count: number;
  mine: boolean;
}

export interface TimelineItem {
  event_id: string;
  sender: string;
  sender_name?: string;
  is_own: boolean;
  ts: number;
  kind:
    | "text"
    | "image"
    | "video"
    | "file"
    | "audio"
    | "notice"
    | "redacted"
    | "unsupported";
  body?: string;
  formatted_body?: string;
  reply_to?: ReplyTo;
  reactions: ReactionGroup[];
  edited: boolean;
  send_state?: "sending" | "sent" | "failed";
}

export interface TimelineUpdateEvent {
  room_id: string;
  items: TimelineItem[];
}

export interface SyncStateEvent {
  state: "running" | "offline" | "error";
  detail?: string;
}

export function login(
  homeserverUrl: string,
  username: string,
  password: string,
): Promise<Session> {
  return invoke<Session>("login", { homeserverUrl, username, password });
}

export function logout(): Promise<void> {
  return invoke<void>("logout");
}

export function restoreSession(): Promise<Session | null> {
  return invoke<Session | null>("restore_session");
}

export function roomsSnapshot(): Promise<RoomSummary[]> {
  return invoke<RoomSummary[]>("rooms_snapshot");
}

export function openRoom(roomId: string, limit?: number): Promise<TimelineItem[]> {
  return invoke<TimelineItem[]>("open_room", { roomId, limit });
}

export function paginateBack(roomId: string): Promise<boolean> {
  return invoke<boolean>("paginate_back", { roomId });
}

export function sendText(
  roomId: string,
  body: string,
  formattedBody?: string,
  replyTo?: string,
): Promise<void> {
  return invoke<void>("send_text", {
    roomId,
    body,
    formattedBody: formattedBody ?? null,
    replyTo: replyTo ?? null,
  });
}

export function sendReaction(
  roomId: string,
  eventId: string,
  key: string,
): Promise<boolean> {
  return invoke<boolean>("send_reaction", { roomId, eventId, key });
}

export function editMessage(
  roomId: string,
  eventId: string,
  body: string,
  formattedBody?: string,
): Promise<void> {
  return invoke<void>("edit_message", {
    roomId,
    eventId,
    body,
    formattedBody: formattedBody ?? null,
  });
}

export function deleteMessage(roomId: string, eventId: string): Promise<void> {
  return invoke<void>("delete_message", { roomId, eventId });
}

export function markRead(roomId: string): Promise<void> {
  return invoke<void>("mark_read", { roomId });
}

export function setRoomPinned(roomId: string, pinned: boolean): Promise<void> {
  return invoke<void>("set_room_pinned", { roomId, pinned });
}

export function setRoomArchived(roomId: string, archived: boolean): Promise<void> {
  return invoke<void>("set_room_archived", { roomId, archived });
}

export function setRoomMuted(roomId: string, muted: boolean): Promise<void> {
  return invoke<void>("set_room_muted", { roomId, muted });
}

export function getFolders(): Promise<Folder[]> {
  return invoke<Folder[]>("get_folders");
}

export function saveFolders(folders: Folder[]): Promise<void> {
  return invoke<void>("save_folders", { folders });
}

export function onRoomsUpdated(
  handler: (rooms: RoomSummary[]) => void,
): Promise<UnlistenFn> {
  return listen<RoomSummary[]>("rooms_updated", (event) =>
    handler(event.payload),
  );
}

export function onTimelineItems(
  handler: (update: TimelineUpdateEvent) => void,
): Promise<UnlistenFn> {
  return listen<TimelineUpdateEvent>("timeline_items", (event) =>
    handler(event.payload),
  );
}

export function onSyncState(
  handler: (state: SyncStateEvent) => void,
): Promise<UnlistenFn> {
  return listen<SyncStateEvent>("sync_state", (event) =>
    handler(event.payload),
  );
}
