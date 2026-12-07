import { ref } from "vue";
import type { UnlistenFn } from "@tauri-apps/api/event";
import {
  login,
  logout,
  onRoomsUpdated,
  onSyncState,
  restoreSession,
  roomsSnapshot,
  type RoomSummary,
  type Session,
  type SyncStateEvent,
} from "../lib/ipc";

const session = ref<Session | null>(null);
const rooms = ref<RoomSummary[]>([]);
const syncState = ref<SyncStateEvent>({ state: "offline" });
const booting = ref(true);
const submitting = ref(false);
const error = ref<string | null>(null);

function formatError(err: unknown): string {
  if (err instanceof Error) {
    return err.message;
  }
  if (typeof err === "string") {
    return err;
  }
  return "Unexpected error";
}

function setRooms(next: RoomSummary[]): void {
  rooms.value = [...next].sort((a, b) => (b.last_ts ?? 0) - (a.last_ts ?? 0));
}

function bootstrap(): () => void {
  let active = true;
  const unlisteners: UnlistenFn[] = [];

  void (async () => {
    booting.value = true;
    error.value = null;
    try {
      const [unlistenRooms, unlistenSync] = await Promise.all([
        onRoomsUpdated((next) => {
          if (active) {
            setRooms(next);
          }
        }),
        onSyncState((next) => {
          if (active) {
            syncState.value = next;
          }
        }),
      ]);

      if (!active) {
        unlistenRooms();
        unlistenSync();
        return;
      }
      unlisteners.push(unlistenRooms, unlistenSync);

      const restored = await restoreSession();
      if (!active) {
        return;
      }
      session.value = restored;
      if (restored) {
        const snapshot = await roomsSnapshot();
        if (active) {
          setRooms(snapshot);
        }
      }
    } catch (err) {
      if (active) {
        error.value = formatError(err);
      }
    } finally {
      if (active) {
        booting.value = false;
      }
    }
  })();

  return () => {
    active = false;
    while (unlisteners.length > 0) {
      const unlisten = unlisteners.pop();
      unlisten?.();
    }
  };
}

async function signIn(
  homeserverUrl: string,
  username: string,
  password: string,
): Promise<boolean> {
  const url = homeserverUrl.trim();
  const user = username.trim();

  if (!url || !user || !password) {
    error.value = "Homeserver URL, username, and password are required.";
    return false;
  }

  submitting.value = true;
  error.value = null;
  try {
    const nextSession = await login(url, user, password);
    session.value = nextSession;
    const snapshot = await roomsSnapshot();
    setRooms(snapshot);
    return true;
  } catch (err) {
    error.value = formatError(err);
    return false;
  } finally {
    submitting.value = false;
  }
}

async function signOut(): Promise<void> {
  submitting.value = true;
  error.value = null;
  try {
    await logout();
    session.value = null;
    rooms.value = [];
    syncState.value = { state: "offline" };
  } catch (err) {
    error.value = formatError(err);
  } finally {
    submitting.value = false;
  }
}

export function useSessionStore() {
  return {
    session,
    rooms,
    syncState,
    booting,
    submitting,
    error,
    bootstrap,
    signIn,
    signOut,
  };
}
