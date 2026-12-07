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
  unread_count: number;
  highlight_count: number;
  last_preview?: string;
  last_ts?: number;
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

export function onRoomsUpdated(
  handler: (rooms: RoomSummary[]) => void,
): Promise<UnlistenFn> {
  return listen<RoomSummary[]>("rooms_updated", (event) =>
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
