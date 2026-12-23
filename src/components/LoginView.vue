<script setup lang="ts">
import { computed, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import appIcon from "../../src-tauri/icons/icon.svg";
import ComputerIcon from "@hugeicons/core-free-icons/ComputerIcon";
import Moon02Icon from "@hugeicons/core-free-icons/Moon02Icon";
import Sun02Icon from "@hugeicons/core-free-icons/Sun02Icon";
import TelegramIcon from "@hugeicons/core-free-icons/TelegramIcon";
import WhatsappIcon from "@hugeicons/core-free-icons/WhatsappIcon";
import LinkTelegram from "@/components/LinkTelegram.vue";
import LinkWhatsApp from "@/components/LinkWhatsApp.vue";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  engineStateMeta,
  isMidLinkState,
  useEngineAccounts,
} from "@/lib/engineAccounts";
import type { EngineConnectionState } from "@/lib/ipc";
import type { ThemePreference } from "@/lib/theme";

const props = defineProps<{
  submitting: boolean;
  error: string | null;
  theme: ThemePreference;
}>();

const isMacDesktop =
  typeof navigator !== "undefined" &&
  /Mac/i.test(navigator.platform || navigator.userAgent) &&
  !/iPhone|iPad|Android/i.test(navigator.userAgent);

const emit = defineEmits<{
  (e: "complete"): void;
  (e: "cycle-theme"): void;
}>();

const {
  whatsappAccounts,
  whatsappAdd,
  telegram,
  loadError,
  addWhatsAppAccount,
  loginWhatsApp,
  unlinkWhatsApp,
  runNetworkCommand,
} = useEngineAccounts();

const themeIcon = computed(() => {
  if (props.theme === "light") return Sun02Icon;
  if (props.theme === "dark") return Moon02Icon;
  return ComputerIcon;
});

const themeLabel = computed(() => {
  if (props.theme === "light") return "Theme: Light. Switch to Dark";
  if (props.theme === "dark") return "Theme: Dark. Switch to System";
  return "Theme: System. Switch to Light";
});

const waFocus = computed(
  () =>
    whatsappAccounts.value.find((entry) => isMidLinkState(entry.state)) ??
    whatsappAccounts.value[0] ??
    null,
);

const waState = computed<EngineConnectionState>(
  () => waFocus.value?.state ?? "logged_out",
);

const waMeta = computed(() => engineStateMeta(waState.value));
const tgMeta = computed(() => engineStateMeta(telegram.state));

const waConnected = computed(() =>
  whatsappAccounts.value.some((entry) => entry.state === "connected"),
);

const waMidLink = computed(() =>
  whatsappAccounts.value.some((entry) => isMidLinkState(entry.state)),
);

const hasConnected = computed(
  () => waConnected.value || telegram.state === "connected",
);

const otherMidLink = computed(
  () =>
    (waConnected.value && isMidLinkState(telegram.state)) ||
    (telegram.state === "connected" && waMidLink.value),
);

const topError = computed(() => {
  if (props.error && props.error.trim().length > 0) {
    return props.error;
  }
  return loadError.value;
});

function startWa(): void {
  if (waFocus.value) {
    void loginWhatsApp(waFocus.value.account);
  } else {
    void addWhatsAppAccount();
  }
}

function cancelWa(): void {
  if (waFocus.value) {
    void unlinkWhatsApp(waFocus.value.account);
  }
}

let autoTriggered = false;

watch(
  [waConnected, () => telegram.state],
  ([waNow, tgNow], [waPrev, tgPrev]) => {
    const waJustConnected = waNow && !waPrev;
    const tgJustConnected = tgNow === "connected" && tgPrev !== "connected";
    if (!waJustConnected && !tgJustConnected) {
      return;
    }
    if (!otherMidLink.value && !autoTriggered) {
      autoTriggered = true;
      emit("complete");
    }
  },
);

function handleContinue(): void {
  if (!hasConnected.value || props.submitting) {
    return;
  }
  emit("complete");
}
</script>

<template>
  <main
    class="min-h-[100dvh] bg-sidebar flex flex-col pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] pr-[env(safe-area-inset-right)]"
  >
    <div v-if="isMacDesktop" data-tauri-drag-region class="h-7 shrink-0" />
    <div data-tauri-drag-region class="flex items-center justify-end px-4 pt-3 pb-2 shrink-0">
      <Tooltip>
        <TooltipTrigger as-child>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            :aria-label="themeLabel"
            @click="emit('cycle-theme')"
          >
            <HugeiconsIcon
              :icon="themeIcon"
              :size="18"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </Button>
        </TooltipTrigger>
        <TooltipContent side="left">
          {{ themeLabel }}
        </TooltipContent>
      </Tooltip>
    </div>

    <div class="flex-1 grid place-items-center px-4 pb-10">
      <section
        aria-labelledby="onboarding-heading"
        class="w-full max-w-[740px] flex flex-col gap-5"
      >
        <header class="flex flex-col items-start gap-1.5 px-1">
          <div class="flex items-center gap-3">
            <img :src="appIcon" alt="" class="h-11 w-11" aria-hidden="true" />
            <div class="flex items-center gap-2">
              <h1
                id="onboarding-heading"
                class="text-[1.375rem] font-semibold leading-tight tracking-[-0.025em] text-foreground"
              >
                Meld
              </h1>
              <span
                class="inline-flex items-center rounded-full border border-border bg-card px-2 py-0.5 text-[0.6875rem] font-semibold tracking-wide text-muted-foreground"
              >
                Alpha
              </span>
            </div>
          </div>
          <p class="mt-1 text-[0.875rem] leading-[1.45] text-muted-foreground">
            WhatsApp and Telegram connect directly from this device.
          </p>
          <p class="text-[0.75rem] leading-[1.45] text-muted-foreground">
            Early alpha: expect bugs. WhatsApp and Telegram may restrict accounts that use unofficial apps.
          </p>
        </header>

        <div
          v-if="topError"
          role="alert"
          class="flex items-start gap-2.5 rounded-[12px] bg-destructive-subtle px-3.5 py-2.5 text-[0.8125rem] leading-[1.4] text-destructive"
        >
          <HugeiconsIcon
            :icon="AlertCircleIcon"
            :size="16"
            :stroke-width="1.75"
            class="mt-0.5 shrink-0"
            aria-hidden="true"
          />
          <span class="min-w-0 [overflow-wrap:anywhere]">{{ topError }}</span>
        </div>

        <div class="grid gap-4 md:grid-cols-2">
          <section
            aria-labelledby="wa-link-heading"
            class="flex flex-col gap-4 rounded-[18px] border border-border bg-card p-5 text-card-foreground shadow-float"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2.5 min-w-0">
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
                <h2
                  id="wa-link-heading"
                  class="text-[0.9375rem] font-semibold tracking-[-0.01em] text-foreground"
                >
                  Link WhatsApp
                </h2>
              </div>
              <span
                class="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-row-hover px-2 py-0.5 text-[0.6875rem] font-medium text-muted-foreground"
              >
                <span
                  class="h-1.5 w-1.5 rounded-full"
                  :class="waMeta.dotClass"
                  aria-hidden="true"
                />
                <span>{{ waMeta.label }}</span>
              </span>
            </div>

            <LinkWhatsApp
              :state="waState"
              :qr-code="waFocus?.qrCode ?? ''"
              :account-id="waFocus?.id ?? ''"
              :account-name="waFocus?.name ?? ''"
              :error="waFocus?.error ?? whatsappAdd.error"
              :busy="(waFocus?.busy ?? false) || whatsappAdd.busy"
              @start="startWa"
              @cancel="cancelWa"
            />
          </section>

          <section
            aria-labelledby="tg-link-heading"
            class="flex flex-col gap-4 rounded-[18px] border border-border bg-card p-5 text-card-foreground shadow-float"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2.5 min-w-0">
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
                <h2
                  id="tg-link-heading"
                  class="text-[0.9375rem] font-semibold tracking-[-0.01em] text-foreground"
                >
                  Link Telegram
                </h2>
              </div>
              <span
                class="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-row-hover px-2 py-0.5 text-[0.6875rem] font-medium text-muted-foreground"
              >
                <span
                  class="h-1.5 w-1.5 rounded-full"
                  :class="tgMeta.dotClass"
                  aria-hidden="true"
                />
                <span>{{ tgMeta.label }}</span>
              </span>
            </div>

            <LinkTelegram
              :state="telegram.state"
              :account-id="telegram.id"
              :account-name="telegram.name"
              :qr-code="telegram.qrCode"
              :error="telegram.error"
              :busy="telegram.busy"
              @submit-phone="runNetworkCommand('telegram', { cmd: 'tg_login', phone: $event })"
              @submit-code="runNetworkCommand('telegram', { cmd: 'tg_code', code: $event })"
              @submit-password="runNetworkCommand('telegram', { cmd: 'tg_password', password: $event })"
              @start-qr="runNetworkCommand('telegram', { cmd: 'tg_qr_login' })"
              @cancel="runNetworkCommand('telegram', { cmd: 'tg_logout' })"
            />
          </section>
        </div>

        <div
          v-if="hasConnected"
          class="flex flex-wrap items-center justify-between gap-3 rounded-[14px] border border-border bg-card px-4 py-3"
        >
          <p class="text-[0.8125rem] text-muted-foreground">
            {{
              otherMidLink
                ? "You can finish linking the other network or continue into Meld now."
                : "Account connected. Ready to open your chats."
            }}
          </p>
          <Button
            type="button"
            class="h-10 shrink-0 px-5"
            :disabled="submitting"
            @click="handleContinue"
          >
            {{ submitting ? "Opening…" : "Continue" }}
          </Button>
        </div>
      </section>
    </div>
  </main>
</template>
