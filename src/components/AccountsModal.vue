<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from "vue";
import { encode } from "uqr";
import { HugeiconsIcon } from "@hugeicons/vue";
import Alert02Icon from "@hugeicons/core-free-icons/Alert02Icon";
import ArrowLeft01Icon from "@hugeicons/core-free-icons/ArrowLeft01Icon";
import CheckmarkCircle02Icon from "@hugeicons/core-free-icons/CheckmarkCircle02Icon";
import Copy01Icon from "@hugeicons/core-free-icons/Copy01Icon";
import DiscordIcon from "@hugeicons/core-free-icons/DiscordIcon";
import PlusSignIcon from "@hugeicons/core-free-icons/PlusSignIcon";
import QrCodeIcon from "@hugeicons/core-free-icons/QrCodeIcon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import SmartPhone01Icon from "@hugeicons/core-free-icons/SmartPhone01Icon";
import TelegramIcon from "@hugeicons/core-free-icons/TelegramIcon";
import Tick02Icon from "@hugeicons/core-free-icons/Tick02Icon";
import WhatsappIcon from "@hugeicons/core-free-icons/WhatsappIcon";
import RoomAvatar from "@/components/RoomAvatar.vue";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import {
  provisionCancel,
  provisionLogout,
  provisionStart,
  provisionStep,
  provisionWhoami,
  type ProvisionFlow,
  type ProvisionInputField,
  type ProvisionLogin,
  type ProvisionStep,
  type ProvisionWhoami,
  type Session,
} from "@/lib/ipc";

type BridgeNetwork = "whatsapp" | "telegram";

interface NetworkState {
  loading: boolean;
  error: string | null;
  data: ProvisionWhoami | null;
}

const SUPPORTED_NETWORKS: BridgeNetwork[] = ["whatsapp", "telegram"];
const ALLOWED_FLOW_IDS = new Set(["qr", "phone"]);

const props = defineProps<{
  open: boolean;
  session: Session;
  embedded?: boolean;
}>();

const emit = defineEmits<{
  (e: "update:open", value: boolean): void;
}>();

const networkStates = ref<Record<BridgeNetwork, NetworkState>>({
  whatsapp: { loading: false, error: null, data: null },
  telegram: { loading: false, error: null, data: null },
});

const confirmingLogoutKey = ref<string | null>(null);
const loggingOutKey = ref<string | null>(null);
const actionError = ref<string | null>(null);

const pairingNetwork = ref<BridgeNetwork | null>(null);
const pairingFlowId = ref<string>("qr");
const pairingStep = ref<ProvisionStep | null>(null);
const pairingLoading = ref(false);
const pairingWaiting = ref(false);
const pairingSubmitting = ref(false);
const pairingError = ref<string | null>(null);
const formValues = ref<Record<string, string>>({});
const copiedCode = ref(false);

let flowToken = 0;
let activeProcess: { network: BridgeNetwork; processId: string } | null = null;
let copyTimer: number | null = null;

const isAnyLoading = computed(
  () =>
    networkStates.value.whatsapp.loading ||
    networkStates.value.telegram.loading,
);

const pairingFlows = computed<ProvisionFlow[]>(() => {
  const net = pairingNetwork.value;
  if (!net) {
    return [];
  }
  const raw = networkStates.value[net].data?.flows ?? [];
  const filtered = raw.filter((flow) => ALLOWED_FLOW_IDS.has(flow.id));
  const list = filtered.length > 0 ? filtered : [
    { id: "qr", name: "QR code", description: "" },
    { id: "phone", name: net === "whatsapp" ? "Pairing code" : "Phone number", description: "" },
  ];
  return [...list].sort((a, b) => {
    if (a.id === "qr" && b.id !== "qr") return -1;
    if (b.id === "qr" && a.id !== "qr") return 1;
    return 0;
  });
});

const qrVector = computed<{ size: number; path: string } | null>(() => {
  const wait = pairingStep.value?.display_and_wait;
  if (!wait || wait.wait_type !== "qr" || !wait.data) {
    return null;
  }
  try {
    const encoded = encode(wait.data, { border: 2, ecc: "M" });
    const parts: string[] = [];
    for (let y = 0; y < encoded.size; y += 1) {
      const row = encoded.data[y];
      if (!row) continue;
      let x = 0;
      while (x < encoded.size) {
        if (!row[x]) {
          x += 1;
          continue;
        }
        const start = x;
        while (x < encoded.size && row[x]) {
          x += 1;
        }
        parts.push(`M${start} ${y}h${x - start}v1h-${x - start}z`);
      }
    }
    return { size: encoded.size, path: parts.join("") };
  } catch {
    return null;
  }
});

const safeWaitLink = computed<string | null>(() => {
  const wait = pairingStep.value?.display_and_wait;
  if (!wait || wait.wait_type !== "link") {
    return null;
  }
  try {
    const parsed = new URL(wait.data);
    return parsed.protocol === "https:" || parsed.protocol === "http:"
      ? parsed.toString()
      : null;
  } catch {
    return null;
  }
});

const qrHint = computed(() => {
  if (pairingNetwork.value === "whatsapp") {
    return "Open WhatsApp on your phone, go to Settings > Linked Devices > Link a Device, and scan this code.";
  }
  return "Open Telegram on your phone, go to Settings > Devices > Link Desktop Device, and scan this code.";
});

function networkTitle(network: BridgeNetwork): string {
  return network === "whatsapp" ? "WhatsApp" : "Telegram";
}

function networkBrandIcon(network: BridgeNetwork) {
  return network === "whatsapp" ? WhatsappIcon : TelegramIcon;
}

function flowLabel(network: BridgeNetwork, flow: ProvisionFlow): string {
  if (flow.id === "qr") return "QR code";
  if (flow.id === "phone") {
    return network === "whatsapp" ? "Pairing code" : "Phone number";
  }
  return flow.name;
}

function loginPrimaryName(login: ProvisionLogin): string {
  return login.display_name || login.name || login.phone || login.id;
}

function loginSubtitle(login: ProvisionLogin): string {
  const parts: string[] = [];
  const primary = loginPrimaryName(login);
  if (login.phone && login.phone !== primary) {
    parts.push(login.phone);
  }
  if (login.username) {
    const handle = login.username.startsWith("@")
      ? login.username
      : `@${login.username}`;
    if (handle !== primary) {
      parts.push(handle);
    }
  }
  if (parts.length === 0 && login.id !== primary) {
    parts.push(login.id);
  }
  return parts.join(" · ");
}

function loginStatusInfo(login: ProvisionLogin): {
  label: string;
  dotClass: string;
} {
  switch (login.state.toUpperCase()) {
    case "CONNECTED":
      return { label: "Connected", dotClass: "bg-status-ok" };
    case "CONNECTING":
    case "STARTING":
      return { label: "Connecting", dotClass: "bg-status-idle" };
    case "TRANSIENT_DISCONNECT":
      return { label: "Reconnecting", dotClass: "bg-status-idle" };
    case "BAD_CREDENTIALS":
      return { label: "Needs re-login", dotClass: "bg-destructive" };
    case "LOGGED_OUT":
      return { label: "Logged out", dotClass: "bg-status-idle" };
    case "UNKNOWN_ERROR":
      return { label: "Error", dotClass: "bg-destructive" };
    default:
      return {
        label: login.state
          .toLowerCase()
          .replace(/_/g, " ")
          .replace(/^\w/, (c) => c.toUpperCase()),
        dotClass: "bg-status-idle",
      };
  }
}

function logoutKey(network: BridgeNetwork, loginId: string): string {
  return `${network}:${loginId}`;
}

function fieldInputType(field: ProvisionInputField): string {
  const t = field.field_type.toLowerCase();
  if (t.includes("password") || t === "2fa" || field.id.toLowerCase().includes("password")) {
    return "password";
  }
  if (t.includes("phone")) {
    return "tel";
  }
  if (t.includes("email")) {
    return "email";
  }
  return "text";
}

function fieldInputMode(field: ProvisionInputField): "tel" | "numeric" | "text" {
  const t = field.field_type.toLowerCase();
  if (t.includes("phone")) return "tel";
  if (t.includes("code") || t.includes("otp") || t === "2fa_code") return "numeric";
  return "text";
}

function fieldAutocomplete(field: ProvisionInputField): string {
  const t = field.field_type.toLowerCase();
  if (t.includes("password")) return "current-password";
  if (t.includes("phone")) return "tel";
  if (t.includes("code") || t.includes("otp")) return "one-time-code";
  return "off";
}

function fieldPlaceholder(field: ProvisionInputField): string {
  const t = field.field_type.toLowerCase();
  if (t.includes("phone")) return "+[country code] [number]";
  if (t.includes("code") || t.includes("otp")) return "Verification code";
  if (t.includes("password")) return "Cloud password";
  return "";
}

function formatError(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "string") return err;
  return "Unexpected bridge error.";
}

async function refreshNetwork(network: BridgeNetwork): Promise<void> {
  networkStates.value[network] = {
    ...networkStates.value[network],
    loading: true,
    error: null,
  };
  try {
    const data = await provisionWhoami(network);
    networkStates.value[network] = {
      loading: false,
      error: null,
      data,
    };
  } catch (err) {
    networkStates.value[network] = {
      loading: false,
      error: formatError(err),
      data: networkStates.value[network].data,
    };
  }
}

async function refreshAll(): Promise<void> {
  actionError.value = null;
  await Promise.all(SUPPORTED_NETWORKS.map((net) => refreshNetwork(net)));
}

function cancelActiveProcess(): void {
  flowToken += 1;
  pairingWaiting.value = false;
  pairingLoading.value = false;
  pairingSubmitting.value = false;
  const current = activeProcess;
  activeProcess = null;
  if (current) {
    void provisionCancel(current.network, current.processId).catch(() => {});
  }
}

function initFormForStep(step: ProvisionStep): void {
  const values: Record<string, string> = {};
  for (const field of step.fields ?? []) {
    values[field.id] = field.default_value ?? (field.options?.[0] ?? "");
  }
  formValues.value = values;
  const firstField = step.fields?.[0];
  if (firstField) {
    void nextTick(() => {
      const el = document.getElementById(`prov-field-${firstField.id}`);
      if (el instanceof HTMLInputElement || el instanceof HTMLSelectElement) {
        el.focus();
      }
    });
  }
}

async function handleIncomingStep(
  network: BridgeNetwork,
  step: ProvisionStep,
  token: number,
): Promise<void> {
  if (token !== flowToken) {
    return;
  }
  pairingStep.value = step;
  pairingError.value = null;

  if (step.step_type === "complete") {
    activeProcess = null;
    pairingWaiting.value = false;
    await refreshNetwork(network);
    return;
  }

  activeProcess = { network, processId: step.process_id };

  if (step.step_type === "user_input") {
    pairingWaiting.value = false;
    initFormForStep(step);
    return;
  }

  if (step.step_type === "display_and_wait") {
    pairingWaiting.value = true;
    try {
      const next = await provisionStep(
        network,
        step.process_id,
        step.step_id,
        "display_and_wait",
      );
      if (token !== flowToken) {
        return;
      }
      await handleIncomingStep(network, next, token);
    } catch (err) {
      if (token !== flowToken) {
        return;
      }
      const message = formatError(err);
      if (message === "cancelled") {
        return;
      }
      activeProcess = null;
      pairingWaiting.value = false;
      pairingError.value = message;
    }
  }
}

async function beginFlow(network: BridgeNetwork, flowId: string): Promise<void> {
  cancelActiveProcess();
  const token = flowToken;
  pairingNetwork.value = network;
  pairingFlowId.value = flowId;
  pairingStep.value = null;
  pairingError.value = null;
  pairingLoading.value = true;
  confirmingLogoutKey.value = null;
  actionError.value = null;

  try {
    const step = await provisionStart(network, flowId);
    if (token !== flowToken) {
      if (step.process_id && step.step_type !== "complete") {
        void provisionCancel(network, step.process_id).catch(() => {});
      }
      return;
    }
    pairingLoading.value = false;
    await handleIncomingStep(network, step, token);
  } catch (err) {
    if (token !== flowToken) {
      return;
    }
    pairingLoading.value = false;
    pairingError.value = formatError(err);
  }
}

function exitPairing(): void {
  cancelActiveProcess();
  pairingNetwork.value = null;
  pairingStep.value = null;
  pairingError.value = null;
  formValues.value = {};
}

async function submitUserInput(): Promise<void> {
  const network = pairingNetwork.value;
  const step = pairingStep.value;
  if (!network || !step || pairingSubmitting.value) {
    return;
  }
  const payload: Record<string, string> = {};
  for (const field of step.fields ?? []) {
    payload[field.id] = (formValues.value[field.id] ?? "").trim();
  }
  const token = flowToken;
  pairingSubmitting.value = true;
  pairingError.value = null;

  try {
    const next = await provisionStep(
      network,
      step.process_id,
      step.step_id,
      "user_input",
      payload,
    );
    if (token !== flowToken) {
      return;
    }
    pairingSubmitting.value = false;
    await handleIncomingStep(network, next, token);
  } catch (err) {
    if (token !== flowToken) {
      return;
    }
    pairingSubmitting.value = false;
    pairingError.value = formatError(err);
  }
}

async function copyPairingCode(code: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(code);
    copiedCode.value = true;
    if (copyTimer !== null) {
      window.clearTimeout(copyTimer);
    }
    copyTimer = window.setTimeout(() => {
      copiedCode.value = false;
      copyTimer = null;
    }, 1800);
  } catch {
    copiedCode.value = false;
  }
}

async function confirmLogout(
  network: BridgeNetwork,
  login: ProvisionLogin,
): Promise<void> {
  const key = logoutKey(network, login.id);
  loggingOutKey.value = key;
  actionError.value = null;
  try {
    await provisionLogout(network, login.id);
    confirmingLogoutKey.value = null;
    await refreshNetwork(network);
  } catch (err) {
    actionError.value = formatError(err);
  } finally {
    loggingOutKey.value = null;
  }
}

function handleOpenChange(nextOpen: boolean): void {
  if (!nextOpen) {
    exitPairing();
    confirmingLogoutKey.value = null;
    actionError.value = null;
  }
  emit("update:open", nextOpen);
}

function handleDialogEscape(event: KeyboardEvent): void {
  if (pairingNetwork.value !== null) {
    event.preventDefault();
    exitPairing();
    return;
  }
  if (confirmingLogoutKey.value !== null) {
    event.preventDefault();
    confirmingLogoutKey.value = null;
  }
}

function updateFieldValue(fieldId: string, value: string | number | undefined): void {
  formValues.value = {
    ...formValues.value,
    [fieldId]: value === undefined ? "" : String(value),
  };
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      void refreshAll();
    } else {
      exitPairing();
      confirmingLogoutKey.value = null;
      actionError.value = null;
    }
  },
  { immediate: true },
);

defineExpose({
  isPairing: computed(() => pairingNetwork.value !== null),
  exitPairing,
});

onUnmounted(() => {
  cancelActiveProcess();
  if (copyTimer !== null) {
    window.clearTimeout(copyTimer);
    copyTimer = null;
  }
});
</script>

<template>
  <component
    :is="embedded ? 'div' : Dialog"
    v-bind="embedded ? { class: 'flex min-h-0 flex-1 flex-col' } : { open }"
    @update:open="handleOpenChange"
  >
    <component
      :is="embedded ? 'div' : DialogContent"
      :class="
        embedded
          ? 'flex min-h-0 flex-1 flex-col gap-0 overflow-hidden'
          : 'flex max-h-[88dvh] max-w-[520px] flex-col gap-0 overflow-hidden p-0'
      "
      @escape-key-down="handleDialogEscape"
    >
      <template v-if="pairingNetwork === null">
        <div
          class="shrink-0 flex items-start justify-between gap-3"
          :class="embedded ? 'pb-4' : 'px-5 pb-4 pt-5 pr-12 sm:px-6 sm:pt-6 sm:pr-14'"
        >
          <div class="min-w-0">
            <h3
              v-if="embedded"
              class="text-[1.0625rem] font-semibold tracking-[-0.02em] text-foreground"
            >
              Accounts
            </h3>
            <DialogTitle
              v-else
              class="text-[1.0625rem] font-semibold tracking-[-0.02em]"
            >
              Accounts
            </DialogTitle>
            <p
              v-if="embedded"
              class="mt-1 text-[0.8125rem] text-muted-foreground"
            >
              Link WhatsApp and Telegram numbers with QR code or phone login.
            </p>
            <DialogDescription
              v-else
              class="mt-1 text-[0.8125rem] text-muted-foreground"
            >
              Link WhatsApp and Telegram numbers with QR code or phone login.
            </DialogDescription>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Refresh accounts"
            title="Refresh accounts"
            :disabled="isAnyLoading"
            @click="refreshAll"
          >
            <HugeiconsIcon
              :icon="RefreshIcon"
              :size="16"
              :stroke-width="1.75"
              :class="isAnyLoading ? 'motion-safe:animate-spin' : undefined"
              aria-hidden="true"
            />
          </Button>
        </div>

        <div
          class="min-h-0 flex-1 space-y-5 overflow-y-auto"
          :class="embedded ? 'pr-0.5 pb-2' : 'px-5 pb-6 sm:px-6'"
        >
          <div class="flex items-center justify-between gap-3 rounded-[12px] bg-row-hover/70 px-3.5 py-2.5 text-[0.8125rem]">
            <div class="min-w-0">
              <p class="truncate font-medium text-foreground">
                {{ session.user_id }}
              </p>
              <p class="truncate text-[0.75rem] text-muted-foreground">
                {{ session.homeserver_url }}
              </p>
            </div>
            <span class="shrink-0 rounded-full bg-background px-2 py-0.5 text-[0.6875rem] font-medium text-muted-foreground border border-border">
              Matrix
            </span>
          </div>

          <div
            v-if="actionError"
            role="alert"
            class="flex items-start gap-2 rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] text-destructive"
          >
            <HugeiconsIcon
              :icon="Alert02Icon"
              :size="16"
              :stroke-width="1.75"
              class="mt-0.5 shrink-0"
              aria-hidden="true"
            />
            <span class="min-w-0 [overflow-wrap:anywhere]">{{ actionError }}</span>
          </div>

          <section
            v-for="net in SUPPORTED_NETWORKS"
            :key="net"
            class="space-y-2"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2 min-w-0">
                <span
                  class="network-chip inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full"
                  :data-network="net"
                  aria-hidden="true"
                >
                  <HugeiconsIcon
                    :icon="networkBrandIcon(net)"
                    :size="13"
                    :stroke-width="1.85"
                  />
                </span>
                <h2 class="text-[0.875rem] font-semibold text-foreground">
                  {{ networkTitle(net) }}
                </h2>
                <span
                  v-if="networkStates[net].data"
                  class="text-[0.75rem] text-muted-foreground tabular-nums"
                >
                  {{ networkStates[net].data?.logins.length ?? 0 }}
                </span>
              </div>

              <Button
                type="button"
                variant="ghost"
                size="sm"
                class="h-8 gap-1.5 px-2.5 text-[0.8125rem]"
                @click="beginFlow(net, 'qr')"
              >
                <HugeiconsIcon
                  :icon="PlusSignIcon"
                  :size="14"
                  :stroke-width="2"
                  aria-hidden="true"
                />
                <span>Add number</span>
              </Button>
            </div>

            <div
              v-if="networkStates[net].loading && !networkStates[net].data"
              role="status"
              class="rounded-[12px] border border-border px-3.5 py-3 text-[0.8125rem] text-muted-foreground"
            >
              Checking {{ networkTitle(net) }} bridge...
            </div>

            <div
              v-else-if="networkStates[net].error && !networkStates[net].data"
              role="alert"
              class="flex items-center justify-between gap-3 rounded-[12px] border border-border bg-sidebar/60 px-3.5 py-3 text-[0.8125rem]"
            >
              <span class="min-w-0 text-muted-foreground [overflow-wrap:anywhere]">
                {{ networkStates[net].error }}
              </span>
              <Button
                type="button"
                variant="outline"
                size="sm"
                class="h-8 shrink-0 px-2.5 text-[0.75rem]"
                @click="refreshNetwork(net)"
              >
                Retry
              </Button>
            </div>

            <div
              v-else-if="(networkStates[net].data?.logins.length ?? 0) === 0"
              class="flex items-center justify-between gap-3 rounded-[12px] border border-dashed border-border px-3.5 py-3"
            >
              <p class="text-[0.8125rem] text-muted-foreground">
                No {{ networkTitle(net) }} accounts linked yet.
              </p>
              <Button
                type="button"
                size="sm"
                class="h-8 shrink-0 gap-1.5 px-3 text-[0.75rem]"
                @click="beginFlow(net, 'qr')"
              >
                <HugeiconsIcon
                  :icon="QrCodeIcon"
                  :size="14"
                  :stroke-width="1.85"
                  aria-hidden="true"
                />
                <span>Link via QR</span>
              </Button>
            </div>

            <ul
              v-else
              class="divide-y divide-border overflow-hidden rounded-[12px] border border-border bg-background"
            >
              <li
                v-for="login in networkStates[net].data?.logins ?? []"
                :key="login.id"
                class="flex items-center gap-3 px-3.5 py-2.5"
              >
                <RoomAvatar
                  :name="loginPrimaryName(login)"
                  :room-id="`${net}:${login.id}`"
                  :network="net"
                  :avatar-url="login.avatar_url"
                  size="sm"
                  cutout="canvas"
                />

                <div class="min-w-0 flex-1">
                  <div class="flex items-center gap-2 min-w-0">
                    <span class="truncate text-[0.875rem] font-medium text-foreground">
                      {{ loginPrimaryName(login) }}
                    </span>
                    <span
                      :title="login.state_message || loginStatusInfo(login).label"
                      class="inline-flex shrink-0 items-center gap-1 rounded-full bg-row-hover px-1.5 py-0.5 text-[0.6875rem] font-medium leading-none text-muted-foreground"
                    >
                      <span
                        class="h-1.5 w-1.5 rounded-full"
                        :class="loginStatusInfo(login).dotClass"
                        aria-hidden="true"
                      />
                      <span>{{ loginStatusInfo(login).label }}</span>
                    </span>
                  </div>
                  <p
                    v-if="loginSubtitle(login)"
                    class="mt-0.5 truncate text-[0.75rem] text-muted-foreground tabular-nums"
                  >
                    {{ loginSubtitle(login) }}
                  </p>
                  <p
                    v-if="login.state_message && login.state.toUpperCase() !== 'CONNECTED'"
                    class="mt-0.5 truncate text-[0.75rem] text-destructive"
                  >
                    {{ login.state_message }}
                  </p>
                </div>

                <div
                  v-if="confirmingLogoutKey === logoutKey(net, login.id)"
                  class="flex shrink-0 items-center gap-1"
                >
                  <Button
                    type="button"
                    size="sm"
                    class="h-7 bg-destructive px-2.5 text-[0.75rem] text-destructive-foreground hover:brightness-95 active:brightness-90"
                    :disabled="loggingOutKey === logoutKey(net, login.id)"
                    @click="confirmLogout(net, login)"
                  >
                    {{ loggingOutKey === logoutKey(net, login.id) ? "Removing..." : "Confirm" }}
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    class="h-7 px-2 text-[0.75rem]"
                    :disabled="loggingOutKey === logoutKey(net, login.id)"
                    @click="confirmingLogoutKey = null"
                  >
                    Cancel
                  </Button>
                </div>

                <Button
                  v-else
                  type="button"
                  variant="ghost"
                  size="sm"
                  class="h-8 shrink-0 px-2.5 text-[0.75rem] text-muted-foreground hover:text-destructive"
                  @click="confirmingLogoutKey = logoutKey(net, login.id)"
                >
                  Disconnect
                </Button>
              </li>
            </ul>
          </section>

          <div class="flex items-center justify-between gap-3 rounded-[12px] border border-border/80 px-3.5 py-2.5 text-[0.8125rem] text-muted-foreground">
            <div class="flex items-center gap-2 min-w-0">
              <span
                class="network-chip inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full opacity-70"
                data-network="discord"
                aria-hidden="true"
              >
                <HugeiconsIcon
                  :icon="DiscordIcon"
                  :size="13"
                  :stroke-width="1.85"
                />
              </span>
              <span class="font-medium text-foreground/80">Discord</span>
            </div>
            <span class="rounded-full bg-row-hover px-2 py-0.5 text-[0.6875rem] font-medium">
              On hold
            </span>
          </div>

          <p class="text-[0.75rem] leading-[1.45] text-muted-foreground">
            Third-party bridges can violate platform terms of service, especially on WhatsApp. Chats from extra numbers merge into the same network feed.
          </p>
        </div>
      </template>

      <template v-else>
        <div
          class="shrink-0 flex items-center gap-2"
          :class="embedded ? 'pb-3' : 'px-4 pb-3 pt-4 pr-12 sm:px-5 sm:pt-5 sm:pr-14'"
        >
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Back to accounts"
            @click="exitPairing"
          >
            <HugeiconsIcon
              :icon="ArrowLeft01Icon"
              :size="18"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </Button>
          <div class="min-w-0">
            <h3
              v-if="embedded"
              class="text-[1rem] font-semibold tracking-[-0.02em] text-foreground"
            >
              Add {{ networkTitle(pairingNetwork) }} number
            </h3>
            <DialogTitle
              v-else
              class="text-[1rem] font-semibold tracking-[-0.02em]"
            >
              Add {{ networkTitle(pairingNetwork) }} number
            </DialogTitle>
            <DialogDescription v-if="!embedded" class="sr-only">
              Pair a {{ networkTitle(pairingNetwork) }} account with your self-hosted bridge.
            </DialogDescription>
          </div>
        </div>

        <div
          class="min-h-0 flex-1 space-y-5 overflow-y-auto"
          :class="embedded ? 'pr-0.5 pb-2' : 'px-5 pb-6 sm:px-6'"
        >
          <div
            v-if="pairingFlows.length > 1 && pairingStep?.step_type !== 'complete'"
            class="grid grid-cols-2 gap-1 rounded-[10px] bg-row-hover p-1"
            role="tablist"
            aria-label="Login method"
          >
            <button
              v-for="flow in pairingFlows"
              :key="flow.id"
              type="button"
              role="tab"
              :aria-selected="pairingFlowId === flow.id"
              class="inline-flex h-8 items-center justify-center gap-1.5 rounded-[8px] px-3 text-[0.8125rem] font-medium transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
              :class="
                pairingFlowId === flow.id
                  ? 'bg-background text-foreground border border-border'
                  : 'border border-transparent text-muted-foreground hover:text-foreground'
              "
              @click="beginFlow(pairingNetwork, flow.id)"
            >
              <HugeiconsIcon
                :icon="flow.id === 'qr' ? QrCodeIcon : SmartPhone01Icon"
                :size="15"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <span>{{ flowLabel(pairingNetwork, flow) }}</span>
            </button>
          </div>

          <div
            v-if="pairingLoading"
            role="status"
            class="flex min-h-[240px] flex-col items-center justify-center gap-2 text-[0.875rem] text-muted-foreground"
          >
            <HugeiconsIcon
              :icon="RefreshIcon"
              :size="20"
              :stroke-width="1.75"
              class="motion-safe:animate-spin"
              aria-hidden="true"
            />
            <span>Starting {{ pairingFlowId === "qr" ? "QR pairing" : "login" }}...</span>
          </div>

          <div
            v-else-if="pairingStep?.step_type === 'complete'"
            class="flex min-h-[220px] flex-col items-center justify-center gap-3 text-center"
          >
            <HugeiconsIcon
              :icon="CheckmarkCircle02Icon"
              :size="40"
              :stroke-width="1.6"
              class="text-status-ok"
              aria-hidden="true"
            />
            <div class="space-y-1">
              <p class="text-[0.9375rem] font-semibold text-foreground">
                {{ networkTitle(pairingNetwork) }} account linked
              </p>
              <p class="text-[0.8125rem] text-muted-foreground">
                {{ pairingStep.instructions || "Your chats will begin syncing automatically." }}
              </p>
            </div>
            <div class="mt-2 flex items-center gap-2">
              <Button type="button" size="sm" @click="exitPairing">
                Done
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                @click="beginFlow(pairingNetwork, 'qr')"
              >
                Add another
              </Button>
            </div>
          </div>

          <div
            v-else-if="pairingError && !pairingStep?.fields"
            role="alert"
            class="flex min-h-[220px] flex-col items-center justify-center gap-3 text-center"
          >
            <HugeiconsIcon
              :icon="Alert02Icon"
              :size="28"
              :stroke-width="1.75"
              class="text-destructive"
              aria-hidden="true"
            />
            <p class="max-w-[340px] text-[0.8125rem] text-foreground [overflow-wrap:anywhere]">
              {{ pairingError }}
            </p>
            <div class="flex items-center gap-2">
              <Button
                type="button"
                size="sm"
                class="gap-1.5"
                @click="beginFlow(pairingNetwork, pairingFlowId)"
              >
                <HugeiconsIcon
                  :icon="RefreshIcon"
                  :size="14"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
                <span>Try again</span>
              </Button>
              <Button type="button" variant="ghost" size="sm" @click="exitPairing">
                Back
              </Button>
            </div>
          </div>

          <div
            v-else-if="pairingStep?.step_type === 'display_and_wait'"
            class="flex flex-col items-center gap-4 text-center"
          >
            <template v-if="pairingStep.display_and_wait?.wait_type === 'qr' && qrVector">
              <div class="rounded-[16px] border border-border bg-white p-3.5">
                <svg
                  :viewBox="`0 0 ${qrVector.size} ${qrVector.size}`"
                  width="216"
                  height="216"
                  role="img"
                  :aria-label="`${networkTitle(pairingNetwork)} pairing QR code`"
                  shape-rendering="crispEdges"
                  class="block h-[216px] w-[216px]"
                >
                  <rect width="100%" height="100%" fill="#ffffff" />
                  <path :d="qrVector.path" fill="#111111" />
                </svg>
              </div>
              <p class="max-w-[360px] text-[0.8125rem] leading-[1.45] text-foreground">
                {{ qrHint }}
              </p>
            </template>

            <template v-else-if="pairingStep.display_and_wait?.wait_type === 'code'">
              <div class="flex w-full flex-col items-center gap-3 rounded-[14px] border border-border bg-sidebar/60 px-5 py-6">
                <span class="font-mono text-[1.625rem] font-semibold tracking-[0.18em] text-foreground tabular-nums select-all">
                  {{ pairingStep.display_and_wait.data }}
                </span>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  class="h-8 gap-1.5 text-[0.75rem]"
                  @click="copyPairingCode(pairingStep.display_and_wait.data)"
                >
                  <HugeiconsIcon
                    :icon="copiedCode ? Tick02Icon : Copy01Icon"
                    :size="14"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <span>{{ copiedCode ? "Copied" : "Copy code" }}</span>
                </Button>
              </div>
              <p
                v-if="pairingStep.instructions"
                class="max-w-[360px] text-[0.8125rem] leading-[1.45] text-foreground"
              >
                {{ pairingStep.instructions }}
              </p>
            </template>

            <template v-else-if="pairingStep.display_and_wait?.wait_type === 'emoji'">
              <div class="rounded-[14px] border border-border bg-sidebar/60 px-6 py-5 text-[2.25rem] leading-none">
                {{ pairingStep.display_and_wait.data }}
              </div>
              <p
                v-if="pairingStep.instructions"
                class="max-w-[360px] text-[0.8125rem] leading-[1.45] text-foreground"
              >
                {{ pairingStep.instructions }}
              </p>
            </template>

            <template v-else-if="safeWaitLink">
              <a
                :href="safeWaitLink"
                target="_blank"
                rel="noopener noreferrer"
                class="inline-flex h-9 items-center justify-center rounded-[10px] bg-primary px-4 text-[0.8125rem] font-medium text-primary-foreground hover:opacity-90"
              >
                Continue in browser
              </a>
              <p
                v-if="pairingStep.instructions"
                class="max-w-[360px] text-[0.8125rem] leading-[1.45] text-foreground"
              >
                {{ pairingStep.instructions }}
              </p>
            </template>

            <template v-else>
              <div class="flex min-h-[160px] flex-col items-center justify-center gap-2">
                <HugeiconsIcon
                  :icon="RefreshIcon"
                  :size="20"
                  :stroke-width="1.75"
                  class="text-muted-foreground motion-safe:animate-spin"
                  aria-hidden="true"
                />
                <p class="max-w-[360px] text-[0.8125rem] text-foreground">
                  {{ pairingStep.instructions || "Waiting for confirmation on your phone..." }}
                </p>
              </div>
            </template>

            <div class="flex items-center gap-3 text-[0.75rem] text-muted-foreground">
              <span role="status" class="inline-flex items-center gap-1.5">
                <span class="h-1.5 w-1.5 rounded-full bg-primary" aria-hidden="true" />
                <span>
                  {{
                    pairingStep.display_and_wait?.wait_type === "qr"
                      ? "Waiting for scan. Refreshes automatically."
                      : "Waiting for confirmation..."
                  }}
                </span>
              </span>
              <button
                v-if="pairingStep.display_and_wait?.wait_type === 'qr'"
                type="button"
                class="font-medium text-foreground underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                @click="beginFlow(pairingNetwork, 'qr')"
              >
                Refresh
              </button>
            </div>
          </div>

          <form
            v-else-if="pairingStep?.step_type === 'user_input'"
            class="space-y-4"
            @submit.prevent="submitUserInput"
          >
            <p
              v-if="pairingStep.instructions"
              class="text-[0.8125rem] leading-[1.45] text-foreground"
            >
              {{ pairingStep.instructions }}
            </p>

            <div
              v-if="pairingError"
              role="alert"
              class="rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] text-destructive [overflow-wrap:anywhere]"
            >
              {{ pairingError }}
            </div>

            <div
              v-for="field in pairingStep.fields ?? []"
              :key="field.id"
              class="space-y-1.5"
            >
              <label
                :for="`prov-field-${field.id}`"
                class="block text-[0.8125rem] font-medium text-foreground"
              >
                {{ field.name }}
              </label>

              <select
                v-if="field.options && field.options.length > 0"
                :id="`prov-field-${field.id}`"
                :value="formValues[field.id] ?? ''"
                class="flex h-10 w-full rounded-[10px] border border-border bg-background px-3 text-[0.875rem] text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                @change="updateFieldValue(field.id, ($event.target as HTMLSelectElement).value)"
              >
                <option v-for="opt in field.options" :key="opt" :value="opt">
                  {{ opt }}
                </option>
              </select>

              <Input
                v-else
                :id="`prov-field-${field.id}`"
                :type="fieldInputType(field)"
                :inputmode="fieldInputMode(field)"
                :autocomplete="fieldAutocomplete(field)"
                :placeholder="fieldPlaceholder(field)"
                :model-value="formValues[field.id] ?? ''"
                :disabled="pairingSubmitting"
                required
                @update:model-value="updateFieldValue(field.id, $event)"
              />

              <p
                v-if="field.description"
                class="text-[0.75rem] leading-[1.4] text-muted-foreground"
              >
                {{ field.description }}
              </p>
            </div>

            <div class="flex items-center justify-end gap-2 pt-1">
              <Button
                type="button"
                variant="ghost"
                :disabled="pairingSubmitting"
                @click="exitPairing"
              >
                Cancel
              </Button>
              <Button type="submit" :disabled="pairingSubmitting">
                {{ pairingSubmitting ? "Submitting..." : "Continue" }}
              </Button>
            </div>
          </form>

          <p class="border-t border-border pt-3 text-[0.75rem] leading-[1.45] text-muted-foreground">
            Your Matrix token stays in Rust and is never stored with the bridge. Third-party bridge logins carry platform ToS risk, especially on WhatsApp.
          </p>
        </div>
      </template>
    </component>
  </component>
</template>
