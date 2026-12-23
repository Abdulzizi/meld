import { ref } from "vue";

export type TimeFormatPreference = "system" | "12h" | "24h";

export const SIDEBAR_MIN = 240;
export const SIDEBAR_MAX = 420;
export const SIDEBAR_DEFAULT = 320;

const TIME_FORMAT_KEY = "meld-time-format";
const NOTIFICATIONS_ENABLED_KEY = "meld-notifications-enabled";
const NOTIFICATION_PREVIEW_KEY = "meld-notification-preview";
const SIDEBAR_WIDTH_KEY = "meld-sidebar-width";

function readStorage(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeStorage(key: string, value: string): void {
  try {
    window.localStorage.setItem(key, value);
  } catch {}
}

function loadTimeFormat(): TimeFormatPreference {
  const saved = readStorage(TIME_FORMAT_KEY);
  if (saved === "12h" || saved === "24h" || saved === "system") {
    return saved;
  }
  return "system";
}

function loadBool(key: string, fallback: boolean): boolean {
  const saved = readStorage(key);
  if (saved === "true") {
    return true;
  }
  if (saved === "false") {
    return false;
  }
  return fallback;
}

export function clampSidebarWidth(px: number): number {
  return Math.round(Math.min(SIDEBAR_MAX, Math.max(SIDEBAR_MIN, px)));
}

function loadSidebarWidth(): number {
  const saved = readStorage(SIDEBAR_WIDTH_KEY);
  if (!saved) {
    return SIDEBAR_DEFAULT;
  }
  const parsed = Number(saved);
  if (!Number.isFinite(parsed)) {
    return SIDEBAR_DEFAULT;
  }
  return clampSidebarWidth(parsed);
}

export const timeFormat = ref<TimeFormatPreference>(loadTimeFormat());
export const notificationsEnabled = ref<boolean>(
  loadBool(NOTIFICATIONS_ENABLED_KEY, true),
);
export const notificationPreview = ref<boolean>(
  loadBool(NOTIFICATION_PREVIEW_KEY, true),
);
export const sidebarWidth = ref<number>(loadSidebarWidth());

export function setTimeFormat(next: TimeFormatPreference): void {
  timeFormat.value = next;
  writeStorage(TIME_FORMAT_KEY, next);
}

export function setNotificationsEnabled(next: boolean): void {
  notificationsEnabled.value = next;
  writeStorage(NOTIFICATIONS_ENABLED_KEY, String(next));
}

export function setNotificationPreview(next: boolean): void {
  notificationPreview.value = next;
  writeStorage(NOTIFICATION_PREVIEW_KEY, String(next));
}

export function setSidebarWidth(next: number): void {
  const clamped = clampSidebarWidth(next);
  sidebarWidth.value = clamped;
  writeStorage(SIDEBAR_WIDTH_KEY, String(clamped));
}
