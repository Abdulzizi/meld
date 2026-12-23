import type { IconSvgObject } from "@hugeicons/vue";
import Alert02Icon from "@hugeicons/core-free-icons/Alert02Icon";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Call02Icon from "@hugeicons/core-free-icons/Call02Icon";
import CheckmarkCircle02Icon from "@hugeicons/core-free-icons/CheckmarkCircle02Icon";
import InformationCircleIcon from "@hugeicons/core-free-icons/InformationCircleIcon";
import LockIcon from "@hugeicons/core-free-icons/LockIcon";
import LockOpenIcon from "@hugeicons/core-free-icons/LockOpenIcon";
import TelegramIcon from "@hugeicons/core-free-icons/TelegramIcon";
import Video01Icon from "@hugeicons/core-free-icons/Video01Icon";
import WhatsappIcon from "@hugeicons/core-free-icons/WhatsappIcon";
import type { Folder, Network, RoomSummary, TimelineItem } from "./ipc";
import { timeFormat } from "./prefs";

export type NoticeTone = "default" | "warning" | "error" | "success";

export interface NoticePresentation {
  icon: IconSvgObject | null;
  tone: NoticeTone;
  text: string;
}

const NOTICE_PREFIX_RULES: ReadonlyArray<{
  pattern: RegExp;
  icon: IconSvgObject;
  tone: NoticeTone;
}> = [
  { pattern: /^\s*\u26A0\uFE0F?\s*/, icon: Alert02Icon, tone: "warning" },
  { pattern: /^\s*(?:\u274C|\u2716\uFE0F?|\u{1F6AB})\s*/u, icon: AlertCircleIcon, tone: "error" },
  { pattern: /^\s*(?:\u2705|\u2714\uFE0F?)\s*/, icon: CheckmarkCircle02Icon, tone: "success" },
  { pattern: /^\s*\u2139\uFE0F?\s*/, icon: InformationCircleIcon, tone: "default" },
  { pattern: /^\s*\u{1F4DE}\s*/u, icon: Call02Icon, tone: "default" },
  { pattern: /^\s*\u{1F4F9}\s*/u, icon: Video01Icon, tone: "default" },
  { pattern: /^\s*\u{1F512}\s*/u, icon: LockIcon, tone: "default" },
  { pattern: /^\s*\u{1F513}\s*/u, icon: LockOpenIcon, tone: "default" },
];

export function parseNoticePresentation(body?: string): NoticePresentation {
  const raw = body ?? "";
  for (const rule of NOTICE_PREFIX_RULES) {
    if (rule.pattern.test(raw)) {
      const text = raw.replace(rule.pattern, "");
      const tone: NoticeTone =
        rule.tone === "warning" &&
        /(not bridged|failed|unsupported|rejected|error)/i.test(text)
          ? "error"
          : rule.tone;
      return { icon: rule.icon, tone, text };
    }
  }
  return { icon: null, tone: "default", text: raw };
}

export type ViewFilter =
  | { kind: "all" }
  | { kind: "unread" }
  | { kind: "network"; network: Network }
  | { kind: "account"; account: string }
  | { kind: "archived" }
  | { kind: "folder"; folderId: string };

export function filterRooms(
  rooms: RoomSummary[],
  folders: Folder[],
  activeFilter: ViewFilter,
  searchQuery: string,
): RoomSummary[] {
  const active = rooms.filter((room) => !room.is_archived);
  let base: RoomSummary[];

  if (activeFilter.kind === "archived") {
    base = rooms.filter((room) => room.is_archived);
  } else if (activeFilter.kind === "unread") {
    base = active.filter((room) => room.unread_count > 0);
  } else if (activeFilter.kind === "network") {
    base = active.filter((room) => room.network === activeFilter.network);
  } else if (activeFilter.kind === "account") {
    base = active.filter(
      (room) =>
        room.network === "whatsapp" && room.account === activeFilter.account,
    );
  } else if (activeFilter.kind === "folder") {
    const folder = folders.find((item) => item.id === activeFilter.folderId);
    const idSet = new Set(folder?.rooms ?? []);
    base = active.filter((room) => idSet.has(room.room_id));
  } else {
    base = active;
  }

  const query = searchQuery.trim().toLowerCase();
  if (!query) {
    return base;
  }
  return base.filter(
    (room) =>
      room.name.toLowerCase().includes(query) ||
      (room.last_preview?.toLowerCase().includes(query) ?? false),
  );
}

export function toEpochMs(ts: number): number {
  return ts < 1_000_000_000_000 ? ts * 1000 : ts;
}

export function networkBadge(network: Network): string {
  switch (network) {
    case "whatsapp":
      return "WA";
    case "telegram":
      return "TG";
  }
}

export function networkLabel(network: Network): string {
  switch (network) {
    case "whatsapp":
      return "WhatsApp";
    case "telegram":
      return "Telegram";
  }
}

export function networkIcon(network: Network): IconSvgObject {
  switch (network) {
    case "whatsapp":
      return WhatsappIcon;
    case "telegram":
      return TelegramIcon;
  }
}

export function isRemoteTimelineItem(item: TimelineItem): boolean {
  if (
    item.send_state === "sending" ||
    item.send_state === "failed"
  ) {
    return false;
  }
  return item.event_id.trim().length > 0 && !item.event_id.startsWith("local:");
}

export function isRenderableImageUrl(url?: string): boolean {
  if (!url) {
    return false;
  }
  return /^(https?:\/\/|data:image\/|blob:)/i.test(url.trim());
}

export function formatTime(ts: number): string {
  const date = new Date(toEpochMs(ts));
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  const options: Intl.DateTimeFormatOptions = {
    hour: "2-digit",
    minute: "2-digit",
  };
  if (timeFormat.value === "12h") {
    options.hour12 = true;
  } else if (timeFormat.value === "24h") {
    options.hour12 = false;
  }
  return date.toLocaleTimeString([], options);
}

export function dateKey(ts: number): string {
  const date = new Date(toEpochMs(ts));
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  return `${date.getFullYear()}-${date.getMonth() + 1}-${date.getDate()}`;
}

export function formatDateDivider(ts: number): string {
  const date = new Date(toEpochMs(ts));
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  const now = new Date();
  const key = dateKey(ts);
  if (key === dateKey(now.getTime())) {
    return "Today";
  }
  const yesterday = new Date(now);
  yesterday.setDate(now.getDate() - 1);
  if (key === dateKey(yesterday.getTime())) {
    return "Yesterday";
  }
  const options: Intl.DateTimeFormatOptions = {
    weekday: "short",
    month: "short",
    day: "numeric",
  };
  if (date.getFullYear() !== now.getFullYear()) {
    options.year = "numeric";
  }
  return date.toLocaleDateString([], options);
}

export function formatTimestamp(ts?: number): string {
  if (!ts) {
    return "";
  }
  const date = new Date(toEpochMs(ts));
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  const now = new Date();
  const key = dateKey(ts);
  if (key === dateKey(now.getTime())) {
    return formatTime(ts);
  }
  const yesterday = new Date(now);
  yesterday.setDate(now.getDate() - 1);
  if (key === dateKey(yesterday.getTime())) {
    return "Yesterday";
  }
  const options: Intl.DateTimeFormatOptions = {
    month: "short",
    day: "numeric",
  };
  if (date.getFullYear() !== now.getFullYear()) {
    options.year = "numeric";
  }
  return date.toLocaleDateString([], options);
}

export function avatarInitials(name: string): string {
  const cleaned = name.trim().replace(/^[@#!\s]+/, "").split(":")[0] ?? "";
  if (!cleaned || /^\+?[\d\s().-]+$/.test(cleaned)) {
    return "";
  }
  const tokens = cleaned.match(/[\p{L}\p{N}]+/gu) ?? [];
  const firstToken = tokens[0];
  if (!firstToken) {
    return "";
  }
  const secondToken = tokens[1];
  if (secondToken) {
    const first = Array.from(firstToken)[0] ?? "";
    const second = Array.from(secondToken)[0] ?? "";
    return `${first}${second}`.toUpperCase();
  }
  return Array.from(firstToken).slice(0, 2).join("").toUpperCase();
}

export function avatarToneIndex(seed: string): number {
  let hash = 2166136261;
  for (let i = 0; i < seed.length; i += 1) {
    hash ^= seed.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0) % 6;
}

export function senderLabel(item: TimelineItem): string {
  const trimmed = item.sender_name?.trim();
  if (trimmed) {
    return trimmed;
  }
  const localpart = item.sender.replace(/^@/, "").split(":")[0];
  return localpart || item.sender;
}
