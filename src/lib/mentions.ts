import type { ChatMember, MentionRange } from "./ipc";

export interface PendingMention {
  id: string;
  token: string;
}

export function findMentionQuery(
  text: string,
  caret: number,
): { start: number; query: string } | null {
  const before = text.slice(0, Math.max(0, caret));
  const match = /(^|\s)@([^\s@]{0,32})$/.exec(before);
  if (!match) {
    return null;
  }
  const query = match[2] ?? "";
  return { start: before.length - query.length - 1, query };
}

export function filterMentionCandidates(
  members: ChatMember[],
  query: string,
  limit = 8,
): ChatMember[] {
  const needle = query.trim().toLowerCase();
  const scored = members
    .map((member) => {
      const name = member.name.toLowerCase();
      const username = (member.username ?? "").toLowerCase();
      if (!needle) {
        return { member, score: 0 };
      }
      if (name.startsWith(needle) || username.startsWith(needle)) {
        return { member, score: 0 };
      }
      if (name.includes(needle) || username.includes(needle)) {
        return { member, score: 1 };
      }
      return null;
    })
    .filter((entry): entry is { member: ChatMember; score: number } => entry !== null);
  scored.sort((a, b) => {
    if (a.score !== b.score) {
      return a.score - b.score;
    }
    return a.member.name.localeCompare(b.member.name);
  });
  return scored.slice(0, limit).map((entry) => entry.member);
}

export function mentionToken(member: ChatMember): string {
  const label = member.name.trim() || member.username?.trim() || member.id;
  return `@${label}`;
}

export function buildMentionRanges(
  text: string,
  pending: PendingMention[],
): MentionRange[] {
  const ranges: MentionRange[] = [];
  const used: Array<[number, number]> = [];
  for (const mention of pending) {
    if (!mention.token) {
      continue;
    }
    let from = 0;
    while (from <= text.length - mention.token.length) {
      const index = text.indexOf(mention.token, from);
      if (index === -1) {
        break;
      }
      const end = index + mention.token.length;
      if (used.some(([s, e]) => index < e && end > s)) {
        from = index + 1;
        continue;
      }
      used.push([index, end]);
      ranges.push({ id: mention.id, offset: index, length: mention.token.length });
      break;
    }
  }
  ranges.sort((a, b) => a.offset - b.offset);
  return ranges;
}
