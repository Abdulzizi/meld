import { onMounted, onUnmounted, reactive, ref } from "vue";
import type { UnlistenFn } from "@tauri-apps/api/event";
import {
  engineAccounts,
  engineCommand,
  onEngineEvent,
  type EngineCommand,
  type EngineConnectionState,
  type EngineEvent,
  type EngineNetwork,
} from "./ipc";

export interface NetworkAccountState {
  state: EngineConnectionState;
  id: string;
  name: string;
  qrCode: string;
  error: string | null;
  busy: boolean;
}

export function isMidLinkState(state: EngineConnectionState): boolean {
  return (
    state === "pairing" ||
    state === "wait_code" ||
    state === "wait_password" ||
    state === "connecting"
  );
}

export function engineStateMeta(state: EngineConnectionState): {
  label: string;
  dotClass: string;
} {
  switch (state) {
    case "connected":
      return { label: "Connected", dotClass: "bg-status-ok" };
    case "connecting":
      return { label: "Connecting…", dotClass: "bg-primary" };
    case "pairing":
      return { label: "Scan QR code", dotClass: "bg-primary" };
    case "wait_code":
      return { label: "Code required", dotClass: "bg-primary" };
    case "wait_password":
      return { label: "2FA required", dotClass: "bg-primary" };
    default:
      return { label: "Not linked", dotClass: "bg-status-idle" };
  }
}

function toErrorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "string") return err;
  return "Connection error.";
}

export function useEngineAccounts() {
  const whatsapp = reactive<NetworkAccountState>({
    state: "logged_out",
    id: "",
    name: "",
    qrCode: "",
    error: null,
    busy: false,
  });

  const telegram = reactive<NetworkAccountState>({
    state: "logged_out",
    id: "",
    name: "",
    qrCode: "",
    error: null,
    busy: false,
  });

  const loading = ref(true);
  const loadError = ref<string | null>(null);

  let active = true;
  let unlisten: UnlistenFn | null = null;

  async function refresh(): Promise<void> {
    loading.value = true;
    loadError.value = null;
    try {
      const list = await engineAccounts();
      if (!active) return;
      for (const acc of list) {
        if (acc.network === "whatsapp") {
          whatsapp.state = acc.state;
          whatsapp.id = acc.id;
          whatsapp.name = acc.name;
          if (acc.state !== "pairing") {
            whatsapp.qrCode = "";
          }
        } else if (acc.network === "telegram") {
          telegram.state = acc.state;
          telegram.id = acc.id;
          telegram.name = acc.name;
          if (acc.state !== "pairing") {
            telegram.qrCode = "";
          }
        }
      }
    } catch (err) {
      if (active) {
        loadError.value = toErrorMessage(err);
      }
    } finally {
      if (active) {
        loading.value = false;
      }
    }
  }

  function handleEvent(event: EngineEvent): void {
    if (!active) return;
    if (event.type === "wa_qr") {
      whatsapp.qrCode = event.code;
      whatsapp.error = null;
      return;
    }
    if (event.type === "wa_state") {
      whatsapp.state = event.state;
      if (event.jid !== undefined) {
        whatsapp.id = event.jid;
      }
      if (event.state === "connected" || event.state === "logged_out") {
        whatsapp.qrCode = "";
      }
      if (event.state === "logged_out") {
        whatsapp.id = "";
        whatsapp.name = "";
      }
      if (event.state === "connected") {
        whatsapp.error = null;
        void refresh();
      }
      return;
    }
    if (event.type === "tg_qr") {
      telegram.qrCode = event.url;
      telegram.error = null;
      return;
    }
    if (event.type === "tg_state") {
      telegram.state = event.state;
      if (event.user !== undefined) {
        telegram.name = event.user;
      }
      if (event.state === "connected" || event.state === "logged_out") {
        telegram.qrCode = "";
      }
      if (event.state === "logged_out") {
        telegram.id = "";
        telegram.name = "";
      }
      if (event.state === "connected") {
        telegram.error = null;
        void refresh();
      }
      return;
    }
    if (event.type === "error") {
      if (event.network === "whatsapp") {
        whatsapp.error = event.message;
      } else if (event.network === "telegram") {
        telegram.error = event.message;
      } else {
        loadError.value = event.message;
      }
    }
  }

  async function runNetworkCommand(
    network: EngineNetwork,
    cmd: EngineCommand,
  ): Promise<boolean> {
    const target = network === "whatsapp" ? whatsapp : telegram;
    target.busy = true;
    target.error = null;
    try {
      await engineCommand(cmd);
      return true;
    } catch (err) {
      target.error = toErrorMessage(err);
      return false;
    } finally {
      target.busy = false;
    }
  }

  onMounted(async () => {
    const stop = await onEngineEvent(handleEvent);
    if (!active) {
      stop();
      return;
    }
    unlisten = stop;
    await refresh();
  });

  onUnmounted(() => {
    active = false;
    unlisten?.();
    unlisten = null;
  });

  return {
    whatsapp,
    telegram,
    loading,
    loadError,
    refresh,
    runNetworkCommand,
  };
}
