import { getCurrentWindow } from "@tauri-apps/api/window";
import {
  isPermissionGranted,
  onAction,
  requestPermission,
  sendNotification,
} from "@tauri-apps/plugin-notification";
import type { RoomSummary } from "@/lib/ipc";
import { notificationPreview, notificationsEnabled } from "@/lib/prefs";

const ROOM_COOLDOWN_MS = 5000;
const SUMMARY_THRESHOLD = 3;
const PREVIEW_MAX = 120;
const MAX_NOTIFICATION_MAP_SIZE = 100;

let previousUnread: Map<string, number> | null = null;
let permission: "unknown" | "granted" | "denied" = "unknown";
let nextId = 1;
const lastSentAt = new Map<string, number>();
const roomByNotificationId = new Map<number, string>();

async function canNotify(): Promise<boolean> {
  if (permission === "granted") {
    return true;
  }
  if (permission === "unknown") {
    const granted =
      (await isPermissionGranted()) ||
      (await requestPermission()) === "granted";
    permission = granted ? "granted" : "denied";
    return granted;
  }
  if (await isPermissionGranted()) {
    permission = "granted";
    return true;
  }
  return false;
}

function truncate(text: string): string {
  return text.length > PREVIEW_MAX ? `${text.slice(0, PREVIEW_MAX - 1)}…` : text;
}

function notify(title: string, body: string, roomId?: string): void {
  const id = nextId++;
  if (roomId) {
    roomByNotificationId.set(id, roomId);
    while (roomByNotificationId.size > MAX_NOTIFICATION_MAP_SIZE) {
      const oldestKey = roomByNotificationId.keys().next().value;
      if (oldestKey === undefined) {
        break;
      }
      roomByNotificationId.delete(oldestKey);
    }
  }
  sendNotification({ id, title, body });
}

export function resetNotifications(): void {
  previousUnread = null;
  lastSentAt.clear();
  roomByNotificationId.clear();
}

export async function startNotifications(
  openRoom: (roomId: string) => void,
): Promise<() => void> {
  const listener = await onAction(({ notification }) => {
    const roomId = notification?.id
      ? roomByNotificationId.get(notification.id)
      : undefined;
    const win = getCurrentWindow();
    void win.show();
    void win.setFocus();
    if (roomId) {
      openRoom(roomId);
    }
  });
  return () => {
    void listener.unregister();
  };
}

export async function notifyNewMessages(
  rooms: RoomSummary[],
  selectedRoomId: string | null,
  showAccountLabel = false,
): Promise<void> {
  const seen = previousUnread;
  previousUnread = new Map(rooms.map((r) => [r.room_id, r.unread_count]));
  if (!seen) {
    if (rooms.length === 0) {
      previousUnread = null;
    }
    return;
  }
  if (!notificationsEnabled.value) {
    return;
  }

  const focused = document.hasFocus();
  const changed = rooms.filter((r) => {
    const before = seen.get(r.room_id) ?? 0;
    return (
      r.unread_count > before &&
      !r.is_muted &&
      !r.is_archived &&
      !(focused && r.room_id === selectedRoomId)
    );
  });
  if (changed.length === 0 || !(await canNotify())) {
    return;
  }

  if (changed.length > SUMMARY_THRESHOLD) {
    const total = changed.reduce(
      (sum, r) => sum + r.unread_count - (seen.get(r.room_id) ?? 0),
      0,
    );
    notify("Meld", `${total} new messages in ${changed.length} chats`);
    return;
  }

  const now = Date.now();
  for (const room of changed) {
    if (now - (lastSentAt.get(room.room_id) ?? 0) < ROOM_COOLDOWN_MS) {
      continue;
    }
    lastSentAt.set(room.room_id, now);
    const text = notificationPreview.value
      ? room.last_preview?.trim() || "New message"
      : "New message";
    notify(
      room.name,
      truncate(
        showAccountLabel && room.network === "whatsapp" && room.account_label
          ? `${room.account_label}: ${text}`
          : text,
      ),
      room.room_id,
    );
  }
}
