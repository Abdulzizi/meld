import { invoke } from "@tauri-apps/api/core";
import { listen, type UnlistenFn } from "@tauri-apps/api/event";

export type Network = "matrix" | "whatsapp" | "telegram" | "discord";

export interface Session {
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

export interface RoomCapabilities {
  can_send_messages: boolean;
  can_send_voice: boolean;
  voice_unsupported_reason?: string;
  max_voice_duration_secs?: number;
}

export interface SearchHit {
  room_id: string;
  room_name: string;
  room_avatar_url?: string;
  event_id: string;
  network: Network;
  sender: string;
  sender_name?: string;
  ts: number;
  preview: string;
  rank?: number;
}

export interface SearchResponse {
  hits: SearchHit[];
  next_batch?: string;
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

export interface ReadReceipt {
  user_id: string;
  display_name?: string;
  ts?: number;
}

export interface TypingUser {
  user_id: string;
  display_name?: string;
}

export interface TypingUpdateEvent {
  room_id: string;
  users: TypingUser[];
}

export interface MediaAttachment {
  source: string;
  thumbnail_source?: string;
  thumbnail_mime?: string;
  mime?: string;
  filename?: string;
  size?: number;
  width?: number;
  height?: number;
  duration_ms?: number;
  is_animated: boolean;
  is_gif: boolean;
  is_voice: boolean;
  waveform?: number[];
}

export interface ThreadSummary {
  reply_count: number;
  latest_preview?: string;
  latest_sender_name?: string;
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
    | "sticker"
    | "video"
    | "file"
    | "audio"
    | "notice"
    | "redacted"
    | "unsupported";
  body?: string;
  formatted_body?: string;
  media?: MediaAttachment;
  reply_to?: ReplyTo;
  thread_summary?: ThreadSummary;
  reactions: ReactionGroup[];
  read_by: ReadReceipt[];
  edited: boolean;
  local_echo_id?: string;
  send_state?: "queued" | "sending" | "sent" | "failed";
  send_error?: string;
}

export interface TimelineUpdateEvent {
  room_id: string;
  items: TimelineItem[];
}

export interface ThreadUpdateEvent {
  room_id: string;
  root_event_id: string;
  items: TimelineItem[];
}

export interface SyncStateEvent {
  state: "running" | "offline" | "error";
  detail?: string;
}

export interface ProvisionFlow {
  id: string;
  name: string;
  description: string;
}

export interface ProvisionLogin {
  id: string;
  name: string;
  state: string;
  state_ts?: number;
  state_message?: string;
  phone?: string;
  username?: string;
  display_name?: string;
  avatar_url?: string;
}

export interface ProvisionWhoami {
  network: Network;
  display_name: string;
  bridge_bot?: string;
  flows: ProvisionFlow[];
  logins: ProvisionLogin[];
}

export interface ProvisionInputField {
  id: string;
  field_type: string;
  name: string;
  description?: string;
  pattern?: string;
  default_value?: string;
  options?: string[];
}

export interface ProvisionDisplayWait {
  wait_type: string;
  data: string;
  image_url?: string;
}

export interface ProvisionStep {
  network: Network;
  process_id: string;
  step_id: string;
  step_type: string;
  instructions?: string;
  display_and_wait?: ProvisionDisplayWait;
  fields?: ProvisionInputField[];
  completed_login_id?: string;
}

export interface ProvisionStepEvent {
  network: Network;
  process_id: string;
  step?: ProvisionStep;
  error?: string;
}

export function logout(): Promise<void> {
  return invoke<void>("logout");
}

export function setAppForeground(foreground: boolean): Promise<void> {
  return invoke<void>("set_app_foreground", { foreground });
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

export function getRoomCapabilities(roomId: string): Promise<RoomCapabilities> {
  return invoke<RoomCapabilities>("get_room_capabilities", { roomId });
}

export function openThread(
  roomId: string,
  rootEventId: string,
  limit?: number,
): Promise<TimelineItem[]> {
  return invoke<TimelineItem[]>("open_thread", { roomId, rootEventId, limit });
}

export function closeThread(): Promise<void> {
  return invoke<void>("close_thread");
}

export function paginateThreadBack(
  roomId: string,
  rootEventId: string,
): Promise<boolean> {
  return invoke<boolean>("paginate_thread_back", { roomId, rootEventId });
}

export function sendThreadText(
  roomId: string,
  rootEventId: string,
  body: string,
  formattedBody?: string,
): Promise<void> {
  return invoke<void>("send_thread_text", {
    roomId,
    rootEventId,
    body,
    formattedBody: formattedBody ?? null,
  });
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

export function fetchMedia(
  source: string,
  options?: {
    mode?: "file" | "thumbnail";
    width?: number;
    height?: number;
    crop?: boolean;
  },
): Promise<ArrayBuffer> {
  return invoke<ArrayBuffer>("fetch_media", {
    source,
    mode: options?.mode ?? "file",
    width: options?.width ?? null,
    height: options?.height ?? null,
    crop: options?.crop ?? false,
  });
}

export function sendMedia(payload: {
  roomId: string;
  bytes: Uint8Array;
  filename: string;
  mime: string;
  caption?: string;
  formattedCaption?: string;
  replyTo?: string;
  width?: number;
  height?: number;
  durationMs?: number;
}): Promise<void> {
  const headers: Record<string, string> = {
    "x-room-id": encodeURIComponent(payload.roomId),
    "x-filename": encodeURIComponent(payload.filename),
    "x-mime": encodeURIComponent(payload.mime),
  };
  if (payload.caption && payload.caption.trim().length > 0) {
    headers["x-caption"] = encodeURIComponent(payload.caption);
  }
  if (payload.formattedCaption && payload.formattedCaption.trim().length > 0) {
    headers["x-formatted-caption"] = encodeURIComponent(payload.formattedCaption);
  }
  if (payload.replyTo && payload.replyTo.trim().length > 0) {
    headers["x-reply-to"] = encodeURIComponent(payload.replyTo);
  }
  if (payload.width && payload.width > 0) {
    headers["x-width"] = String(Math.round(payload.width));
  }
  if (payload.height && payload.height > 0) {
    headers["x-height"] = String(Math.round(payload.height));
  }
  if (payload.durationMs && payload.durationMs > 0) {
    headers["x-duration-ms"] = String(Math.round(payload.durationMs));
  }
  return invoke<void>("send_media", payload.bytes, { headers });
}

export function prepareVoiceRecording(): Promise<string> {
  return invoke<string>("prepare_voice_recording");
}

export function discardVoiceNote(filePath: string): Promise<void> {
  return invoke<void>("discard_voice_note", { filePath });
}

export function sendVoiceNote(
  roomId: string,
  filePath: string,
  durationMs: number,
  replyTo?: string,
): Promise<void> {
  return invoke<void>("send_voice_note", {
    roomId,
    filePath,
    durationMs: Math.max(0, Math.round(durationMs)),
    replyTo: replyTo ?? null,
  });
}

export function markRead(roomId: string): Promise<void> {
  return invoke<void>("mark_read", { roomId });
}

export function setTyping(roomId: string, typing: boolean): Promise<void> {
  return invoke<void>("set_typing", { roomId, typing });
}

export function retrySend(roomId: string, localEchoId: string): Promise<boolean> {
  return invoke<boolean>("retry_send", { roomId, localEchoId });
}

export function cancelSend(roomId: string, localEchoId: string): Promise<boolean> {
  return invoke<boolean>("cancel_send", { roomId, localEchoId });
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

export function searchMessages(
  query: string,
  network?: Network,
  nextBatch?: string,
): Promise<SearchResponse> {
  return invoke<SearchResponse>("search_messages", {
    query,
    network: network ?? null,
    nextBatch: nextBatch ?? null,
  });
}

export function telegramChannelOptIn(target: string): Promise<string> {
  return invoke<string>("telegram_channel_opt_in", { target });
}

export function telegramSyncChats(): Promise<string> {
  return invoke<string>("telegram_sync_chats");
}

export function getFolders(): Promise<Folder[]> {
  return invoke<Folder[]>("get_folders");
}

export function saveFolders(folders: Folder[]): Promise<void> {
  return invoke<void>("save_folders", { folders });
}

export function provisionWhoami(network: Network): Promise<ProvisionWhoami> {
  return invoke<ProvisionWhoami>("provision_whoami", { network });
}

export function provisionFlows(network: Network): Promise<ProvisionFlow[]> {
  return invoke<ProvisionFlow[]>("provision_flows", { network });
}

export function provisionLogins(network: Network): Promise<ProvisionLogin[]> {
  return invoke<ProvisionLogin[]>("provision_logins", { network });
}

export function provisionStart(
  network: Network,
  flow: string,
): Promise<ProvisionStep> {
  return invoke<ProvisionStep>("provision_start", { network, flow });
}

export function provisionStep(
  network: Network,
  processId: string,
  stepId: string,
  stepType: string,
  input?: Record<string, string>,
): Promise<ProvisionStep> {
  return invoke<ProvisionStep>("provision_step", {
    network,
    processId,
    stepId,
    stepType,
    input: input ?? null,
  });
}

export function provisionCancel(
  network: Network,
  processId: string,
): Promise<void> {
  return invoke<void>("provision_cancel", { network, processId });
}

export function provisionLogout(
  network: Network,
  loginId: string,
): Promise<void> {
  return invoke<void>("provision_logout", { network, loginId });
}

export function onProvisionStep(
  handler: (event: ProvisionStepEvent) => void,
): Promise<UnlistenFn> {
  return listen<ProvisionStepEvent>("provision_step", (event) =>
    handler(event.payload),
  );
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

export function onThreadItems(
  handler: (update: ThreadUpdateEvent) => void,
): Promise<UnlistenFn> {
  return listen<ThreadUpdateEvent>("thread_items", (event) =>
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

export interface SessionExpiredEvent {
  soft_logout: boolean;
}

export function onSessionExpired(
  handler: (event: SessionExpiredEvent) => void,
): Promise<UnlistenFn> {
  return listen<SessionExpiredEvent>("session_expired", (event) =>
    handler(event.payload),
  );
}

export function onTypingUpdate(
  handler: (update: TypingUpdateEvent) => void,
): Promise<UnlistenFn> {
  return listen<TypingUpdateEvent>("typing_update", (event) =>
    handler(event.payload),
  );
}

export type EngineNetwork = "whatsapp" | "telegram";

export type EngineConnectionState =
  | "logged_out"
  | "pairing"
  | "wait_code"
  | "wait_password"
  | "connecting"
  | "connected";

export type EngineCommand =
  | { cmd: "wa_login" }
  | { cmd: "wa_logout" }
  | { cmd: "tg_login"; phone: string }
  | { cmd: "tg_code"; code: string }
  | { cmd: "tg_password"; password: string }
  | { cmd: "tg_logout" }
  | { cmd: "send"; network: EngineNetwork; chat_id: string; text: string }
  | { cmd: "status" };

export interface EngineMessageEvent {
  type: "message";
  network: EngineNetwork;
  chat_id: string;
  chat_name: string;
  sender: string;
  text: string;
  timestamp: number;
  from_me: boolean;
}

export type EngineEvent =
  | { type: "wa_qr"; code: string }
  | { type: "wa_state"; state: EngineConnectionState; jid?: string }
  | { type: "tg_state"; state: EngineConnectionState; user?: string }
  | EngineMessageEvent
  | { type: "error"; network: string; message: string };

export interface EngineAccount {
  network: EngineNetwork;
  state: EngineConnectionState;
  id: string;
  name: string;
}

export function engineAccounts(): Promise<EngineAccount[]> {
  return invoke<EngineAccount[]>("engine_accounts");
}

export function engineCommand(command: EngineCommand): Promise<void> {
  return invoke<void>("engine_command", { command });
}

export function onEngineEvent(
  handler: (event: EngineEvent) => void,
): Promise<UnlistenFn> {
  return listen<EngineEvent>("engine_event", (event) =>
    handler(event.payload),
  );
}
