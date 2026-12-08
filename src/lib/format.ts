import type { IconSvgObject } from "@hugeicons/vue";
import BubbleChatIcon from "@hugeicons/core-free-icons/BubbleChatIcon";
import DiscordIcon from "@hugeicons/core-free-icons/DiscordIcon";
import TelegramIcon from "@hugeicons/core-free-icons/TelegramIcon";
import WhatsappIcon from "@hugeicons/core-free-icons/WhatsappIcon";
import type { Network, TimelineItem } from "./ipc";

export type ViewFilter =
  | { kind: "all" }
  | { kind: "unread" }
  | { kind: "network"; network: Network }
  | { kind: "archived" }
  | { kind: "folder"; folderId: string };

export function toEpochMs(ts: number): number {
  return ts < 1_000_000_000_000 ? ts * 1000 : ts;
}

export function networkBadge(network: Network): string {
  switch (network) {
    case "whatsapp":
      return "WA";
    case "telegram":
      return "TG";
    case "discord":
      return "DC";
    case "matrix":
      return "MX";
  }
}

export function networkLabel(network: Network): string {
  switch (network) {
    case "whatsapp":
      return "WhatsApp";
    case "telegram":
      return "Telegram";
    case "discord":
      return "Discord";
    case "matrix":
      return "Matrix";
  }
}

export function networkIcon(network: Network): IconSvgObject {
  switch (network) {
    case "whatsapp":
      return WhatsappIcon;
    case "telegram":
      return TelegramIcon;
    case "discord":
      return DiscordIcon;
    case "matrix":
      return BubbleChatIcon;
  }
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
  return date.toLocaleTimeString([], {
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  });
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
  return date.toLocaleDateString([], {
    weekday: "short",
    month: "short",
    day: "numeric",
  });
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
  return date.toLocaleDateString([], {
    month: "short",
    day: "numeric",
  });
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
