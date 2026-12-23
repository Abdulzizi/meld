import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

function createMemoryStorage(): Storage {
  const store = new Map<string, string>();
  return {
    get length() {
      return store.size;
    },
    clear() {
      store.clear();
    },
    getItem(key: string) {
      return store.get(key) ?? null;
    },
    key(index: number) {
      return Array.from(store.keys())[index] ?? null;
    },
    removeItem(key: string) {
      store.delete(key);
    },
    setItem(key: string, value: string) {
      store.set(key, value);
    },
  };
}

describe("prefs", () => {
  let storage: Storage;

  beforeEach(() => {
    storage = createMemoryStorage();
    vi.stubGlobal("window", { localStorage: storage });
    vi.resetModules();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("persists time format, notification toggles, and clamps sidebar width", async () => {
    const prefs = await import("../prefs");

    expect(prefs.timeFormat.value).toBe("system");
    expect(prefs.notificationsEnabled.value).toBe(true);
    expect(prefs.notificationPreview.value).toBe(true);
    expect(prefs.sidebarWidth.value).toBe(prefs.SIDEBAR_DEFAULT);

    prefs.setTimeFormat("24h");
    prefs.setNotificationsEnabled(false);
    prefs.setNotificationPreview(false);
    prefs.setSidebarWidth(100);
    expect(prefs.sidebarWidth.value).toBe(240);
    expect(storage.getItem("meld-sidebar-width")).toBe("240");

    prefs.setSidebarWidth(900);
    expect(prefs.sidebarWidth.value).toBe(420);
    expect(storage.getItem("meld-sidebar-width")).toBe("420");

    prefs.setSidebarWidth(333.6);
    expect(prefs.sidebarWidth.value).toBe(334);
    expect(storage.getItem("meld-time-format")).toBe("24h");
    expect(storage.getItem("meld-notifications-enabled")).toBe("false");
    expect(storage.getItem("meld-notification-preview")).toBe("false");
    expect(storage.getItem("meld-sidebar-width")).toBe("334");
  });

  it("loads stored values and clamps out-of-range sidebar width on boot", async () => {
    storage.setItem("meld-time-format", "12h");
    storage.setItem("meld-notifications-enabled", "false");
    storage.setItem("meld-notification-preview", "true");
    storage.setItem("meld-sidebar-width", "999");

    const prefs = await import("../prefs");
    expect(prefs.timeFormat.value).toBe("12h");
    expect(prefs.notificationsEnabled.value).toBe(false);
    expect(prefs.notificationPreview.value).toBe(true);
    expect(prefs.sidebarWidth.value).toBe(420);
  });
});
