import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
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

export interface WhatsAppAccountState extends NetworkAccountState {
  account: string;
  label: string;
}

export interface WhatsAppAddState {
  busy: boolean;
  error: string | null;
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
  const whatsappByAccount = reactive(new Map<string, WhatsAppAccountState>());
  const whatsappAccounts = computed(() => [...whatsappByAccount.values()]);
  const whatsappAdd = reactive<WhatsAppAddState>({
    busy: false,
    error: null,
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

  function upsertWhatsApp(account: string): WhatsAppAccountState {
    const existing = whatsappByAccount.get(account);
    if (existing) {
      return existing;
    }
    const entry = reactive<WhatsAppAccountState>({
      account,
      label: "",
      state: "logged_out",
      id: "",
      name: "",
      qrCode: "",
      error: null,
      busy: false,
    });
    whatsappByAccount.set(account, entry);
    return entry;
  }

  async function refresh(): Promise<void> {
    loading.value = true;
    loadError.value = null;
    try {
      const list = await engineAccounts();
      if (!active) return;
      const seen = new Set<string>();
      for (const acc of list) {
        if (acc.network === "whatsapp") {
          if (!acc.account) continue;
          seen.add(acc.account);
          const entry = upsertWhatsApp(acc.account);
          entry.state = acc.state;
          entry.id = acc.id;
          entry.name = acc.name;
          entry.label = acc.label;
          if (acc.state !== "pairing") {
            entry.qrCode = "";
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
      for (const [account, entry] of [...whatsappByAccount]) {
        if (
          !seen.has(account) &&
          !entry.qrCode &&
          !isMidLinkState(entry.state)
        ) {
          whatsappByAccount.delete(account);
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
      const existed = whatsappByAccount.has(event.account);
      const entry = upsertWhatsApp(event.account);
      entry.state = "pairing";
      entry.qrCode = event.code;
      entry.error = null;
      if (!existed) {
        void refresh();
      }
      return;
    }
    if (event.type === "wa_state") {
      const entry = whatsappByAccount.get(event.account);
      if (!entry) {
        void refresh();
        return;
      }
      entry.state = event.state;
      if (event.jid !== undefined) {
        entry.id = event.jid;
      }
      if (event.state === "connected" || event.state === "logged_out") {
        entry.qrCode = "";
      }
      if (event.state === "logged_out") {
        entry.id = "";
        entry.name = "";
      }
      if (event.state === "connected") {
        entry.error = null;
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
        const entry = event.account
          ? whatsappByAccount.get(event.account)
          : undefined;
        if (entry) {
          entry.error = event.message;
        } else {
          whatsappAdd.error = event.message;
        }
      } else if (event.network === "telegram") {
        telegram.error = event.message;
      } else {
        loadError.value = event.message;
      }
    }
  }

  type CommandTarget = { busy: boolean; error: string | null };

  function waCommandTarget(cmd: EngineCommand): CommandTarget {
    if (cmd.cmd === "wa_login" || cmd.cmd === "wa_logout") {
      const entry = cmd.account
        ? whatsappByAccount.get(cmd.account)
        : undefined;
      if (entry) {
        return entry;
      }
    }
    return whatsappAdd;
  }

  async function runNetworkCommand(
    network: EngineNetwork,
    cmd: EngineCommand,
  ): Promise<boolean> {
    const target = network === "whatsapp" ? waCommandTarget(cmd) : telegram;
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

  function addWhatsAppAccount(): Promise<boolean> {
    return runNetworkCommand("whatsapp", { cmd: "wa_login" }).then((ok) => {
      if (ok) {
        void refresh();
      }
      return ok;
    });
  }

  function loginWhatsApp(account: string): Promise<boolean> {
    return runNetworkCommand("whatsapp", { cmd: "wa_login", account });
  }

  function unlinkWhatsApp(account: string): Promise<boolean> {
    return runNetworkCommand("whatsapp", { cmd: "wa_logout", account });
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
    whatsappAccounts,
    whatsappAdd,
    telegram,
    loading,
    loadError,
    refresh,
    addWhatsAppAccount,
    loginWhatsApp,
    unlinkWhatsApp,
    runNetworkCommand,
  };
}
