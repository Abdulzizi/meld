import { describe, expect, it } from "vitest";
import type { Folder, RoomSummary, TimelineItem } from "../ipc";
import {
  avatarInitials,
  filterRooms,
  isRemoteTimelineItem,
  parseNoticePresentation,
  toEpochMs,
} from "../format";

function makeRoom(overrides: Partial<RoomSummary>): RoomSummary {
  return {
    room_id: "r1",
    name: "Room",
    network: "whatsapp",
    account: "default",
    account_label: "",
    is_dm: true,
    unread_count: 0,
    highlight_count: 0,
    is_pinned: false,
    is_muted: false,
    is_archived: false,
    last_ts: 1700000000000,
    ...overrides,
  };
}

function makeItem(overrides: Partial<TimelineItem>): TimelineItem {
  return {
    event_id: "ev1",
    sender: "@alice:example",
    ts: 1700000000000,
    is_own: false,
    kind: "text",
    reactions: [],
    read_by: [],
    edited: false,
    ...overrides,
  };
}

describe("format helpers", () => {
  it("filters rooms across all 6 ViewFilter kinds and search query", () => {
    const rooms: RoomSummary[] = [
      makeRoom({ room_id: "wa-1", name: "Alice", network: "whatsapp", account: "acc1", unread_count: 2, last_preview: "lunch" }),
      makeRoom({ room_id: "wa-2", name: "Bob", network: "whatsapp", account: "acc2", unread_count: 0, last_preview: "notes" }),
      makeRoom({ room_id: "tg-1", name: "Carol", network: "telegram", unread_count: 1, last_preview: "deploy" }),
      makeRoom({ room_id: "arch-1", name: "Old Chat", network: "whatsapp", is_archived: true, unread_count: 5 }),
    ];
    const folders: Folder[] = [{ id: "work", name: "Work", position: 0, rooms: ["wa-2", "tg-1", "arch-1"] }];

    expect(filterRooms(rooms, folders, { kind: "all" }, "").map((r) => r.room_id)).toEqual([
      "wa-1",
      "wa-2",
      "tg-1",
    ]);
    expect(filterRooms(rooms, folders, { kind: "unread" }, "").map((r) => r.room_id)).toEqual([
      "wa-1",
      "tg-1",
    ]);
    expect(filterRooms(rooms, folders, { kind: "network", network: "telegram" }, "").map((r) => r.room_id)).toEqual([
      "tg-1",
    ]);
    expect(filterRooms(rooms, folders, { kind: "account", account: "acc2" }, "").map((r) => r.room_id)).toEqual([
      "wa-2",
    ]);
    expect(filterRooms(rooms, folders, { kind: "archived" }, "").map((r) => r.room_id)).toEqual([
      "arch-1",
    ]);
    expect(filterRooms(rooms, folders, { kind: "folder", folderId: "work" }, "").map((r) => r.room_id)).toEqual([
      "wa-2",
      "tg-1",
    ]);
    expect(filterRooms(rooms, folders, { kind: "all" }, "DEPLOY").map((r) => r.room_id)).toEqual([
      "tg-1",
    ]);
    expect(filterRooms(rooms, folders, { kind: "all" }, "alice").map((r) => r.room_id)).toEqual([
      "wa-1",
    ]);
  });

  it("parses notice presentation prefixes and escalates warning errors", () => {
    const warn = parseNoticePresentation("⚠️ Sync paused");
    expect(warn.tone).toBe("warning");
    expect(warn.icon).not.toBeNull();
    expect(warn.text).toBe("Sync paused");

    const escalated = parseNoticePresentation("⚠️ Message failed to send");
    expect(escalated.tone).toBe("error");
    expect(escalated.text).toBe("Message failed to send");

    const ok = parseNoticePresentation("✅ Connected");
    expect(ok.tone).toBe("success");
    expect(ok.text).toBe("Connected");

    const plain = parseNoticePresentation("Plain notice");
    expect(plain.tone).toBe("default");
    expect(plain.icon).toBeNull();
    expect(plain.text).toBe("Plain notice");
  });

  it("computes avatar initials", () => {
    expect(avatarInitials("Alice Bob")).toBe("AB");
    expect(avatarInitials("Madonna")).toBe("MA");
    expect(avatarInitials("@charlie:server")).toBe("CH");
    expect(avatarInitials("+1 (555) 123-4567")).toBe("");
    expect(avatarInitials("   ")).toBe("");
  });

  it("normalizes timestamps to epoch milliseconds", () => {
    expect(toEpochMs(1700000000)).toBe(1700000000000);
    expect(toEpochMs(1700000000000)).toBe(1700000000000);
  });

  it("identifies remote timeline items", () => {
    expect(isRemoteTimelineItem(makeItem({ event_id: "ev1" }))).toBe(true);
    expect(isRemoteTimelineItem(makeItem({ event_id: "local:123" }))).toBe(false);
    expect(isRemoteTimelineItem(makeItem({ event_id: "  " }))).toBe(false);
    expect(isRemoteTimelineItem(makeItem({ send_state: "sending" }))).toBe(false);
    expect(isRemoteTimelineItem(makeItem({ send_state: "failed" }))).toBe(false);
  });
});
