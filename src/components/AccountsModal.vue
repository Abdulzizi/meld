<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import Alert02Icon from "@hugeicons/core-free-icons/Alert02Icon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import TelegramIcon from "@hugeicons/core-free-icons/TelegramIcon";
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
import {
  engineStateMeta,
  isMidLinkState,
  useEngineAccounts,
} from "@/lib/engineAccounts";
import type { EngineNetwork } from "@/lib/ipc";

const props = defineProps<{
  open: boolean;
  embedded?: boolean;
}>();

const emit = defineEmits<{
  (e: "update:open", value: boolean): void;
}>();

const { whatsapp, telegram, loading, loadError, refresh, runNetworkCommand } =
  useEngineAccounts();

const linking = reactive<Record<EngineNetwork, boolean>>({
  whatsapp: false,
  telegram: false,
});

const confirmingUnlink = ref<EngineNetwork | null>(null);
const unlinkingNetwork = ref<EngineNetwork | null>(null);

const waMeta = computed(() => engineStateMeta(whatsapp.state));
const tgMeta = computed(() => engineStateMeta(telegram.state));

const showWaLinkFlow = computed(
  () =>
    linking.whatsapp ||
    whatsapp.state === "pairing" ||
    (whatsapp.state === "connecting" && !whatsapp.id),
);

const showTgLinkFlow = computed(
  () =>
    linking.telegram ||
    telegram.state === "wait_code" ||
    telegram.state === "wait_password" ||
    (telegram.state === "connecting" && !telegram.id),
);

const isPairing = computed(
  () =>
    linking.whatsapp ||
    linking.telegram ||
    isMidLinkState(whatsapp.state) ||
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

function startLink(network: EngineNetwork): void {
  confirmingUnlink.value = null;
  linking[network] = true;
  if (network === "whatsapp") {
    void runNetworkCommand("whatsapp", { cmd: "wa_login" });
  }
}

async function cancelLink(network: EngineNetwork): Promise<void> {
  linking[network] = false;
  const state = network === "whatsapp" ? whatsapp.state : telegram.state;
  if (isMidLinkState(state)) {
    await runNetworkCommand(network, {
      cmd: network === "whatsapp" ? "wa_logout" : "tg_logout",
    });
  }
}

async function confirmUnlink(network: EngineNetwork): Promise<void> {
  unlinkingNetwork.value = network;
  const ok = await runNetworkCommand(network, {
    cmd: network === "whatsapp" ? "wa_logout" : "tg_logout",
  });
  if (!ok) {
    unlinkingNetwork.value = null;
  }
}

function exitPairing(): void {
  if (linking.whatsapp || isMidLinkState(whatsapp.state)) {
    void cancelLink("whatsapp");
  }
  if (linking.telegram || isMidLinkState(telegram.state)) {
    void cancelLink("telegram");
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
  () => whatsapp.state,
  (next) => {
    if (next === "connected") {
      linking.whatsapp = false;
    }
    if (next === "logged_out" && unlinkingNetwork.value === "whatsapp") {
      unlinkingNetwork.value = null;
      confirmingUnlink.value = null;
    }
  },
);

watch(
  () => telegram.state,
  (next) => {
    if (next === "connected") {
      linking.telegram = false;
    }
    if (next === "logged_out" && unlinkingNetwork.value === "telegram") {
      unlinkingNetwork.value = null;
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
                      :class="waMeta.dotClass"
                      aria-hidden="true"
                    />
                    <span>{{ waMeta.label }}</span>
                  </span>
                </div>
                <p
                  v-if="whatsapp.state === 'connected' || whatsapp.id || whatsapp.name"
                  class="mt-0.5 truncate text-[0.75rem] text-foreground"
                >
                  {{ primaryLabel(whatsapp.name, whatsapp.id, "WhatsApp account") }}
                </p>
                <p
                  v-if="secondaryLabel(whatsapp.name, whatsapp.id)"
                  class="truncate font-mono text-[0.75rem] text-muted-foreground"
                >
                  {{ secondaryLabel(whatsapp.name, whatsapp.id) }}
                </p>
              </div>
            </div>

            <div
              v-if="!showWaLinkFlow"
              class="flex shrink-0 items-center gap-1.5"
            >
              <Button
                v-if="whatsapp.state === 'logged_out'"
                type="button"
                size="sm"
                class="h-8 px-3 text-[0.75rem]"
                :disabled="whatsapp.busy"
                @click="startLink('whatsapp')"
              >
                Link
              </Button>
              <template v-else-if="confirmingUnlink === 'whatsapp'">
                <Button
                  type="button"
                  variant="destructive"
                  size="sm"
                  class="h-8 px-2.5 text-[0.75rem]"
                  :disabled="whatsapp.busy || unlinkingNetwork === 'whatsapp'"
                  @click="confirmUnlink('whatsapp')"
                >
                  {{ unlinkingNetwork === "whatsapp" ? "Unlinking…" : "Confirm" }}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  class="h-8 px-2 text-[0.75rem]"
                  :disabled="whatsapp.busy || unlinkingNetwork === 'whatsapp'"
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
                :disabled="whatsapp.busy"
                @click="confirmingUnlink = 'whatsapp'"
              >
                Unlink
              </Button>
            </div>
          </div>

          <p
            v-if="confirmingUnlink === 'whatsapp' && !showWaLinkFlow"
            class="rounded-[10px] border border-border bg-background px-3 py-2 text-[0.75rem] text-muted-foreground"
          >
            Unlinking removes your WhatsApp device session from this computer.
          </p>

          <div
            v-if="whatsapp.error && !showWaLinkFlow"
            role="alert"
            class="rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] text-destructive [overflow-wrap:anywhere]"
          >
            {{ whatsapp.error }}
          </div>

          <div
            v-if="showWaLinkFlow"
            class="rounded-[12px] border border-border bg-background p-3.5"
          >
            <LinkWhatsApp
              :state="whatsapp.state"
              :qr-code="whatsapp.qrCode"
              :account-id="whatsapp.id"
              :account-name="whatsapp.name"
              :error="whatsapp.error"
              :busy="whatsapp.busy"
              @start="runNetworkCommand('whatsapp', { cmd: 'wa_login' })"
              @cancel="cancelLink('whatsapp')"
            />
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
                @click="startLink('telegram')"
              >
                Link
              </Button>
              <template v-else-if="confirmingUnlink === 'telegram'">
                <Button
                  type="button"
                  variant="destructive"
                  size="sm"
                  class="h-8 px-2.5 text-[0.75rem]"
                  :disabled="telegram.busy || unlinkingNetwork === 'telegram'"
                  @click="confirmUnlink('telegram')"
                >
                  {{ unlinkingNetwork === "telegram" ? "Unlinking…" : "Confirm" }}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  class="h-8 px-2 text-[0.75rem]"
                  :disabled="telegram.busy || unlinkingNetwork === 'telegram'"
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
                @click="confirmingUnlink = 'telegram'"
              >
                Unlink
              </Button>
            </div>
          </div>

          <p
            v-if="confirmingUnlink === 'telegram' && !showTgLinkFlow"
            class="rounded-[10px] border border-border bg-background px-3 py-2 text-[0.75rem] text-muted-foreground"
          >
            Unlinking deletes this device's Telegram session.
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
              @cancel="cancelLink('telegram')"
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
