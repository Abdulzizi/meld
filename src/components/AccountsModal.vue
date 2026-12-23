<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import Alert02Icon from "@hugeicons/core-free-icons/Alert02Icon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import PencilEdit01Icon from "@hugeicons/core-free-icons/PencilEdit01Icon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import TelegramIcon from "@hugeicons/core-free-icons/TelegramIcon";
import Tick02Icon from "@hugeicons/core-free-icons/Tick02Icon";
import WhatsappIcon from "@hugeicons/core-free-icons/WhatsappIcon";
import LinkTelegram from "@/components/LinkTelegram.vue";
import LinkWhatsApp from "@/components/LinkWhatsApp.vue";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import {
  engineStateMeta,
  isMidLinkState,
  useEngineAccounts,
  type WhatsAppAccountState,
} from "@/lib/engineAccounts";
import { setWaAccountLabel } from "@/lib/ipc";
import { showToast } from "@/lib/toast";

const props = defineProps<{
  open: boolean;
  embedded?: boolean;
}>();

const emit = defineEmits<{
  (e: "update:open", value: boolean): void;
}>();

const {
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
} = useEngineAccounts();

const TG_KEY = "telegram";

const linkingTelegram = ref(false);
const linkingWaAccounts = reactive(new Set<string>());
const confirmingUnlink = ref<string | null>(null);
const unlinkingKey = ref<string | null>(null);
const editingWaAccount = ref<string | null>(null);
const editingWaLabel = ref("");
const savingWaLabel = ref(false);

const tgMeta = computed(() => engineStateMeta(telegram.state));

const linkedWaCount = computed(
  () => whatsappAccounts.value.filter((entry) => entry.state === "connected").length,
);

function waUnlinkKey(account: string): string {
  return `wa:${account}`;
}

function showWaLinkFlow(entry: WhatsAppAccountState): boolean {
  return (
    linkingWaAccounts.has(entry.account) ||
    entry.state === "pairing" ||
    (entry.state === "connecting" && !entry.id)
  );
}

const showTgLinkFlow = computed(
  () =>
    linkingTelegram.value ||
    telegram.state === "wait_code" ||
    telegram.state === "wait_password" ||
    (telegram.state === "connecting" && !telegram.id),
);

const isEditingWa = computed(() => editingWaAccount.value !== null);

const isPairing = computed(
  () =>
    whatsappAdd.busy ||
    whatsappAccounts.value.some((entry) => showWaLinkFlow(entry)) ||
    linkingTelegram.value ||
    isMidLinkState(telegram.state),
);

function primaryLabel(name: string, id: string, fallback: string): string {
  return name.trim() || id.trim() || fallback;
}

function secondaryLabel(name: string, id: string): string {
  const n = name.trim();
  const i = id.trim();
  if (n && i && n !== i) {
    return i;
  }
  return "";
}

function waTitle(entry: WhatsAppAccountState): string {
  return (
    entry.label.trim() ||
    entry.name.trim() ||
    entry.id.trim() ||
    "New WhatsApp number"
  );
}

function startRenameWa(entry: WhatsAppAccountState): void {
  editingWaAccount.value = entry.account;
  editingWaLabel.value = entry.label.trim() || entry.name.trim() || "";
  void nextTick(() => {
    const input = document.getElementById(`wa-rename-${entry.account}`);
    if (input instanceof HTMLInputElement) {
      input.focus();
      input.select();
    }
  });
}

function cancelRenameWa(): void {
  editingWaAccount.value = null;
  editingWaLabel.value = "";
}

async function saveRenameWa(entry: WhatsAppAccountState): Promise<void> {
  if (savingWaLabel.value) {
    return;
  }
  savingWaLabel.value = true;
  try {
    await setWaAccountLabel(entry.account, editingWaLabel.value.trim());
    editingWaAccount.value = null;
    editingWaLabel.value = "";
    await refresh();
  } catch (err) {
    showToast(
      err instanceof Error ? err.message : "Could not rename account",
    );
  } finally {
    savingWaLabel.value = false;
  }
}

function startAdd(): void {
  confirmingUnlink.value = null;
  void addWhatsAppAccount();
}

function startWaLink(entry: WhatsAppAccountState): void {
  confirmingUnlink.value = null;
  linkingWaAccounts.add(entry.account);
  void loginWhatsApp(entry.account);
}

async function cancelWaLink(entry: WhatsAppAccountState): Promise<void> {
  linkingWaAccounts.delete(entry.account);
  if (isMidLinkState(entry.state)) {
    await unlinkWhatsApp(entry.account);
  }
}

function startTgLink(): void {
  confirmingUnlink.value = null;
  linkingTelegram.value = true;
}

async function cancelTgLink(): Promise<void> {
  linkingTelegram.value = false;
  if (isMidLinkState(telegram.state)) {
    await runNetworkCommand("telegram", { cmd: "tg_logout" });
  }
}

async function confirmUnlinkWa(entry: WhatsAppAccountState): Promise<void> {
  const key = waUnlinkKey(entry.account);
  unlinkingKey.value = key;
  const ok = await unlinkWhatsApp(entry.account);
  if (unlinkingKey.value === key) {
    unlinkingKey.value = null;
  }
  if (ok && confirmingUnlink.value === key) {
    confirmingUnlink.value = null;
  }
}

async function confirmUnlinkTg(): Promise<void> {
  unlinkingKey.value = TG_KEY;
  const ok = await runNetworkCommand("telegram", { cmd: "tg_logout" });
  if (unlinkingKey.value === TG_KEY) {
    unlinkingKey.value = null;
  }
  if (ok && confirmingUnlink.value === TG_KEY) {
    confirmingUnlink.value = null;
  }
}

function exitPairing(): void {
  for (const entry of whatsappAccounts.value) {
    if (showWaLinkFlow(entry)) {
      void cancelWaLink(entry);
    }
  }
  if (linkingTelegram.value || isMidLinkState(telegram.state)) {
    void cancelTgLink();
  }
}

function handleOpenChange(nextOpen: boolean): void {
  if (!nextOpen) {
    exitPairing();
    confirmingUnlink.value = null;
  }
  emit("update:open", nextOpen);
}

function handleDialogEscape(event: KeyboardEvent): void {
  if (editingWaAccount.value !== null) {
    event.preventDefault();
    cancelRenameWa();
    return;
  }
  if (isPairing.value) {
    event.preventDefault();
    exitPairing();
    return;
  }
  if (confirmingUnlink.value !== null) {
    event.preventDefault();
    confirmingUnlink.value = null;
  }
}

watch(
  whatsappAccounts,
  (list) => {
    for (const entry of list) {
      if (entry.state === "connected" || entry.state === "logged_out") {
        linkingWaAccounts.delete(entry.account);
      }
    }
  },
  { deep: true },
);

watch(
  () => telegram.state,
  (next) => {
    if (next === "connected") {
      linkingTelegram.value = false;
    }
    if (next === "logged_out" && unlinkingKey.value === TG_KEY) {
      unlinkingKey.value = null;
      confirmingUnlink.value = null;
    }
  },
);

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      confirmingUnlink.value = null;
      void refresh();
    } else {
      exitPairing();
      confirmingUnlink.value = null;
    }
  },
);

defineExpose({
  isPairing,
  exitPairing,
  isEditingWa,
  cancelRenameWa,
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
            WhatsApp and Telegram connect directly from this device.
          </p>
          <DialogDescription
            v-else
            class="mt-1 text-[0.8125rem] text-muted-foreground"
          >
            WhatsApp and Telegram connect directly from this device.
          </DialogDescription>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Refresh accounts"
          title="Refresh accounts"
          :disabled="loading"
          @click="refresh"
        >
          <HugeiconsIcon
            :icon="RefreshIcon"
            :size="16"
            :stroke-width="1.75"
            :class="loading ? 'motion-safe:animate-spin' : undefined"
            aria-hidden="true"
          />
        </Button>
      </div>

      <div
        class="min-h-0 flex-1 space-y-4 overflow-y-auto"
        :class="embedded ? 'pr-0.5 pb-2' : 'px-5 pb-6 sm:px-6'"
      >
        <div
          v-if="loadError"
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
          <span class="min-w-0 [overflow-wrap:anywhere]">{{ loadError }}</span>
        </div>

        <section class="rounded-[12px] border border-border bg-sidebar p-3.5 space-y-3">
          <div class="flex items-center justify-between gap-3">
            <div class="flex min-w-0 items-center gap-2.5">
              <span
                class="network-chip inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full"
                data-network="whatsapp"
                aria-hidden="true"
              >
                <HugeiconsIcon
                  :icon="WhatsappIcon"
                  :size="14"
                  :stroke-width="1.85"
                />
              </span>
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <h4 class="text-[0.875rem] font-semibold text-foreground">
                    WhatsApp
                  </h4>
                  <span
                    class="inline-flex shrink-0 items-center gap-1 rounded-full bg-background px-2 py-0.5 text-[0.6875rem] font-medium text-muted-foreground border border-border"
                  >
                    <span
                      class="h-1.5 w-1.5 rounded-full"
                      :class="linkedWaCount > 0 ? 'bg-status-ok' : 'bg-status-idle'"
                      aria-hidden="true"
                    />
                    <span>{{ linkedWaCount > 0 ? `${linkedWaCount} linked` : "Not linked" }}</span>
                  </span>
                </div>
                <p class="mt-0.5 truncate text-[0.75rem] text-muted-foreground">
                  Each number links as its own device.
                </p>
              </div>
            </div>

            <Button
              type="button"
              size="sm"
              class="h-8 shrink-0 px-3 text-[0.75rem]"
              :disabled="whatsappAdd.busy"
              @click="startAdd"
            >
              {{ whatsappAdd.busy ? "Adding…" : "Add account" }}
            </Button>
          </div>

          <p
            v-if="whatsappAccounts.length === 0 && !whatsappAdd.busy"
            class="rounded-[10px] border border-border bg-background px-3 py-2 text-[0.75rem] text-muted-foreground"
          >
            No WhatsApp numbers linked yet.
          </p>

          <div
            v-for="entry in whatsappAccounts"
            :key="entry.account"
            class="space-y-2"
          >
            <div class="flex items-center justify-between gap-3">
              <div class="min-w-0 flex-1">
                <form
                  v-if="editingWaAccount === entry.account"
                  class="flex items-center gap-1.5"
                  @submit.prevent="saveRenameWa(entry)"
                >
                  <Input
                    :id="`wa-rename-${entry.account}`"
                    v-model="editingWaLabel"
                    type="text"
                    maxlength="40"
                    placeholder="Account label"
                    aria-label="WhatsApp account label"
                    class="h-8 max-w-[14rem] text-[0.8125rem]"
                    :disabled="savingWaLabel"
                    @keydown.escape.prevent="cancelRenameWa"
                  />
                  <Button
                    type="submit"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Save account label"
                    :disabled="savingWaLabel"
                  >
                    <HugeiconsIcon
                      :icon="Tick02Icon"
                      :size="15"
                      :stroke-width="2"
                      aria-hidden="true"
                    />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Cancel rename"
                    :disabled="savingWaLabel"
                    @click="cancelRenameWa"
                  >
                    <HugeiconsIcon
                      :icon="Cancel01Icon"
                      :size="15"
                      :stroke-width="1.85"
                      aria-hidden="true"
                    />
                  </Button>
                </form>
                <div v-else class="flex items-center gap-2">
                  <p class="min-w-0 truncate text-[0.8125rem] font-medium text-foreground">
                    {{ waTitle(entry) }}
                  </p>
                  <button
                    type="button"
                    aria-label="Rename WhatsApp account"
                    title="Rename label"
                    class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[6px] text-muted-foreground hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
                    @click="startRenameWa(entry)"
                  >
                    <HugeiconsIcon
                      :icon="PencilEdit01Icon"
                      :size="13"
                      :stroke-width="1.75"
                      aria-hidden="true"
                    />
                  </button>
                  <span
                    class="inline-flex shrink-0 items-center gap-1 rounded-full bg-background px-2 py-0.5 text-[0.6875rem] font-medium text-muted-foreground border border-border"
                  >
                    <span
                      class="h-1.5 w-1.5 rounded-full"
                      :class="engineStateMeta(entry.state).dotClass"
                      aria-hidden="true"
                    />
                    <span>{{ engineStateMeta(entry.state).label }}</span>
                  </span>
                </div>
                <p
                  v-if="entry.id"
                  class="truncate font-mono text-[0.75rem] text-muted-foreground"
                >
                  {{ entry.id }}
                </p>
              </div>

              <div
                v-if="!showWaLinkFlow(entry)"
                class="flex shrink-0 items-center gap-1.5"
              >
                <Button
                  v-if="entry.state === 'logged_out'"
                  type="button"
                  size="sm"
                  class="h-8 px-3 text-[0.75rem]"
                  :disabled="entry.busy"
                  @click="startWaLink(entry)"
                >
                  Link
                </Button>
                <template v-else-if="confirmingUnlink === waUnlinkKey(entry.account)">
                  <Button
                    type="button"
                    variant="destructive"
                    size="sm"
                    class="h-8 px-2.5 text-[0.75rem]"
                    :disabled="entry.busy || unlinkingKey === waUnlinkKey(entry.account)"
                    @click="confirmUnlinkWa(entry)"
                  >
                    {{ unlinkingKey === waUnlinkKey(entry.account) ? "Unlinking…" : "Confirm" }}
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    class="h-8 px-2 text-[0.75rem]"
                    :disabled="entry.busy || unlinkingKey === waUnlinkKey(entry.account)"
                    @click="confirmingUnlink = null"
                  >
                    Cancel
                  </Button>
                </template>
                <Button
                  v-else
                  type="button"
                  variant="outline"
                  size="sm"
                  class="h-8 px-2.5 text-[0.75rem] text-destructive hover:bg-destructive-subtle hover:text-destructive"
                  :disabled="entry.busy"
                  @click="confirmingUnlink = waUnlinkKey(entry.account)"
                >
                  Unlink
                </Button>
              </div>
            </div>

            <p
              v-if="confirmingUnlink === waUnlinkKey(entry.account) && !showWaLinkFlow(entry)"
              class="rounded-[10px] border border-border bg-background px-3 py-2 text-[0.75rem] text-muted-foreground"
            >
              Unlinking removes this WhatsApp device session and deletes its local chats and cached media from this Mac.
            </p>

            <div
              v-if="entry.error && !showWaLinkFlow(entry)"
              role="alert"
              class="rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] text-destructive [overflow-wrap:anywhere]"
            >
              {{ entry.error }}
            </div>

            <div
              v-if="showWaLinkFlow(entry)"
              class="rounded-[12px] border border-border bg-background p-3.5"
            >
              <LinkWhatsApp
                :state="entry.state"
                :qr-code="entry.qrCode"
                :account-id="entry.id"
                :account-name="entry.name"
                :error="entry.error"
                :busy="entry.busy"
                @start="startWaLink(entry)"
                @cancel="cancelWaLink(entry)"
              />
            </div>
          </div>

          <div
            v-if="whatsappAdd.error"
            role="alert"
            class="rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] text-destructive [overflow-wrap:anywhere]"
          >
            {{ whatsappAdd.error }}
          </div>
        </section>

        <section class="rounded-[12px] border border-border bg-sidebar p-3.5 space-y-3">
          <div class="flex items-center justify-between gap-3">
            <div class="flex min-w-0 items-center gap-2.5">
              <span
                class="network-chip inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full"
                data-network="telegram"
                aria-hidden="true"
              >
                <HugeiconsIcon
                  :icon="TelegramIcon"
                  :size="14"
                  :stroke-width="1.85"
                />
              </span>
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <h4 class="text-[0.875rem] font-semibold text-foreground">
                    Telegram
                  </h4>
                  <span
                    class="inline-flex shrink-0 items-center gap-1 rounded-full bg-background px-2 py-0.5 text-[0.6875rem] font-medium text-muted-foreground border border-border"
                  >
                    <span
                      class="h-1.5 w-1.5 rounded-full"
                      :class="tgMeta.dotClass"
                      aria-hidden="true"
                    />
                    <span>{{ tgMeta.label }}</span>
                  </span>
                </div>
                <p
                  v-if="telegram.state === 'connected' || telegram.id || telegram.name"
                  class="mt-0.5 truncate text-[0.75rem] text-foreground"
                >
                  {{ primaryLabel(telegram.name, telegram.id, "Telegram account") }}
                </p>
                <p
                  v-if="secondaryLabel(telegram.name, telegram.id)"
                  class="truncate font-mono text-[0.75rem] text-muted-foreground"
                >
                  {{ secondaryLabel(telegram.name, telegram.id) }}
                </p>
              </div>
            </div>

            <div
              v-if="!showTgLinkFlow"
              class="flex shrink-0 items-center gap-1.5"
            >
              <Button
                v-if="telegram.state === 'logged_out'"
                type="button"
                size="sm"
                class="h-8 px-3 text-[0.75rem]"
                :disabled="telegram.busy"
                @click="startTgLink()"
              >
                Link
              </Button>
              <template v-else-if="confirmingUnlink === TG_KEY">
                <Button
                  type="button"
                  variant="destructive"
                  size="sm"
                  class="h-8 px-2.5 text-[0.75rem]"
                  :disabled="telegram.busy || unlinkingKey === TG_KEY"
                  @click="confirmUnlinkTg()"
                >
                  {{ unlinkingKey === TG_KEY ? "Unlinking…" : "Confirm" }}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  class="h-8 px-2 text-[0.75rem]"
                  :disabled="telegram.busy || unlinkingKey === TG_KEY"
                  @click="confirmingUnlink = null"
                >
                  Cancel
                </Button>
              </template>
              <Button
                v-else
                type="button"
                variant="outline"
                size="sm"
                class="h-8 px-2.5 text-[0.75rem] text-destructive hover:bg-destructive-subtle hover:text-destructive"
                :disabled="telegram.busy"
                @click="confirmingUnlink = TG_KEY"
              >
                Unlink
              </Button>
            </div>
          </div>

          <p
            v-if="confirmingUnlink === TG_KEY && !showTgLinkFlow"
            class="rounded-[10px] border border-border bg-background px-3 py-2 text-[0.75rem] text-muted-foreground"
          >
            Unlinking deletes this device's Telegram session along with its local chats and cached media from this Mac.
          </p>

          <div
            v-if="telegram.error && !showTgLinkFlow"
            role="alert"
            class="rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] text-destructive [overflow-wrap:anywhere]"
          >
            {{ telegram.error }}
          </div>

          <div
            v-if="showTgLinkFlow"
            class="rounded-[12px] border border-border bg-background p-3.5"
          >
            <LinkTelegram
              :state="telegram.state"
              :account-id="telegram.id"
              :account-name="telegram.name"
              :qr-code="telegram.qrCode"
              :error="telegram.error"
              :busy="telegram.busy"
              allow-cancel
              @submit-phone="runNetworkCommand('telegram', { cmd: 'tg_login', phone: $event })"
              @submit-code="runNetworkCommand('telegram', { cmd: 'tg_code', code: $event })"
              @submit-password="runNetworkCommand('telegram', { cmd: 'tg_password', password: $event })"
              @start-qr="runNetworkCommand('telegram', { cmd: 'tg_qr_login' })"
              @cancel="cancelTgLink()"
            />
          </div>
        </section>

        <p class="text-[0.75rem] leading-[1.45] text-muted-foreground">
          Unofficial clients can violate platform terms of service and get accounts restricted, especially on WhatsApp.
        </p>
      </div>
    </component>
  </component>
</template>
