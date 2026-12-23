import { describe, expect, it } from "vitest";
import type { ChatMember } from "../ipc";
import {
  buildMentionRanges,
  filterMentionCandidates,
  findMentionQuery,
  mentionToken,
} from "../mentions";

const members: ChatMember[] = [
  { id: "u1", name: "Alice Smith", username: "asmith" },
  { id: "u2", name: "Bob Jones", username: "bobj" },
  { id: "u3", name: "Charlie", username: "chalice" },
  { id: "u4", name: "   ", username: "dana" },
  { id: "u5", name: "", username: "" },
];

describe("mentions", () => {
  it("finds active mention queries at start or after whitespace", () => {
    expect(findMentionQuery("@al", 3)).toEqual({ start: 0, query: "al" });
    expect(findMentionQuery("hey @bo more", 7)).toEqual({ start: 4, query: "bo" });
    expect(findMentionQuery("email@domain.com", 16)).toBeNull();
    expect(findMentionQuery("hello @", 7)).toEqual({ start: 6, query: "" });
  });

  it("filters and ranks mention candidates by prefix then substring", () => {
    expect(filterMentionCandidates(members, "al").map((m) => m.id)).toEqual([
      "u1",
      "u3",
    ]);
    expect(filterMentionCandidates(members, "", 2)).toHaveLength(2);
  });

  it("builds mention token with fallback order name, username, id", () => {
    expect(mentionToken(members[0]!)).toBe("@Alice Smith");
    expect(mentionToken(members[3]!)).toBe("@dana");
    expect(mentionToken(members[4]!)).toBe("@u5");
  });

  it("builds sorted non-overlapping mention ranges for out-of-order and duplicate tokens", () => {
    const text = "Hey @Bob Jones and @Alice Smith and @Alice Smith!";
    const ranges = buildMentionRanges(text, [
      { id: "u1", token: "@Alice Smith" },
      { id: "u1", token: "@Alice Smith" },
      { id: "u2", token: "@Bob Jones" },
      { id: "u3", token: "@Missing" },
    ]);
    expect(ranges).toEqual([
      { id: "u2", offset: 4, length: 10 },
      { id: "u1", offset: 19, length: 12 },
      { id: "u1", offset: 36, length: 12 },
    ]);
  });
});
