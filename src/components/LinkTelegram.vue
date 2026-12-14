<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import CheckmarkCircle02Icon from "@hugeicons/core-free-icons/CheckmarkCircle02Icon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import QrCodeIcon from "@hugeicons/core-free-icons/QrCodeIcon";
import ViewIcon from "@hugeicons/core-free-icons/ViewIcon";
import ViewOffIcon from "@hugeicons/core-free-icons/ViewOffIcon";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import QrCode from "@/components/QrCode.vue";
import type { EngineConnectionState } from "@/lib/ipc";

const props = defineProps<{
  state: EngineConnectionState;
  accountId?: string;
  accountName?: string;
  qrCode?: string;
  error?: string | null;
  busy?: boolean;
  allowCancel?: boolean;
}>();

const emit = defineEmits<{
  (e: "submit-phone", phone: string): void;
  (e: "submit-code", code: string): void;
  (e: "submit-password", password: string): void;
  (e: "start-qr"): void;
  (e: "cancel"): void;
}>();

const phoneId = useId();
const codeId = useId();
const passwordId = useId();
const errorId = useId();

const mode = ref<"qr" | "phone">("qr");
const phone = ref("");
const code = ref("");
const password = ref("");
const showPassword = ref(false);
const validationError = ref<string | null>(null);

const displayError = computed(() => {
  if (validationError.value) {
    return validationError.value;
  }
  const message = props.error?.trim() ?? "";
  if (!message) {
    return null;
  }
  if (message.toLowerCase().includes("api_id and api_hash are required")) {
    return "This build is missing Telegram API credentials. Install an official release, or rebuild with MELD_TG_API_ID and MELD_TG_API_HASH exported.";
  }
  return message;
});

const accountSummary = computed(() => {
  const name = props.accountName?.trim();
  const id = props.accountId?.trim();
  if (name && id && name !== id) {
    return `${name} (${id})`;
  }
  return name || id || "";
});

function toText(value: string | number | undefined): string {
  return value === undefined ? "" : String(value);
}

watch(
  () => props.state,
  (nextState) => {
    validationError.value = null;
    if (nextState !== "wait_code") {
      code.value = "";
    }
    if (nextState !== "wait_password") {
      password.value = "";
      showPassword.value = false;
    }
    if (nextState === "wait_code" || nextState === "wait_password") {
      const targetId = nextState === "wait_code" ? codeId : passwordId;
      void nextTick(() => {
        const el = document.getElementById(targetId);
        if (el instanceof HTMLInputElement) {
          el.focus();
        }
      });
    }
  },
);

function handlePhoneSubmit(): void {
  if (props.busy) return;
  const trimmed = phone.value.trim();
  if (!trimmed) {
    validationError.value = "Enter your phone number with country code.";
    return;
  }
  validationError.value = null;
  emit("submit-phone", trimmed);
}

function handleCodeSubmit(): void {
  if (props.busy) return;
  const trimmed = code.value.trim();
  if (!trimmed) {
    validationError.value = "Enter the login code sent by Telegram.";
    return;
  }
  validationError.value = null;
  emit("submit-code", trimmed);
}

function handlePasswordSubmit(): void {
  if (props.busy) return;
  if (!password.value) {
    validationError.value = "Enter your Telegram 2FA password.";
    return;
  }
  validationError.value = null;
  emit("submit-password", password.value);
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div
      v-if="displayError"
      :id="errorId"
      role="alert"
      class="flex items-start gap-2 rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] leading-[1.4] text-destructive"
    >
      <HugeiconsIcon
        :icon="AlertCircleIcon"
        :size="16"
        :stroke-width="1.75"
        class="mt-0.5 shrink-0"
        aria-hidden="true"
      />
      <span class="min-w-0 [overflow-wrap:anywhere]">{{ displayError }}</span>
    </div>

    <div v-if="state === 'logged_out'" class="flex flex-col gap-3">
      <div
        role="group"
        aria-label="Linking method"
        class="flex items-center gap-1 rounded-[10px] border border-border bg-sidebar p-1"
      >
        <button
          type="button"
          :aria-pressed="mode === 'qr'"
          class="h-8 flex-1 rounded-[7px] text-[0.75rem] font-medium transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          :class="
            mode === 'qr'
              ? 'bg-background text-foreground shadow-sm'
              : 'text-muted-foreground hover:bg-row-hover hover:text-foreground'
          "
          @click="mode = 'qr'"
        >
          QR code
        </button>
        <button
          type="button"
          :aria-pressed="mode === 'phone'"
          class="h-8 flex-1 rounded-[7px] text-[0.75rem] font-medium transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          :class="
            mode === 'phone'
              ? 'bg-background text-foreground shadow-sm'
              : 'text-muted-foreground hover:bg-row-hover hover:text-foreground'
          "
          @click="mode = 'phone'"
        >
          Phone number
        </button>
      </div>

      <template v-if="mode === 'qr'">
        <p class="text-[0.8125rem] leading-[1.45] text-muted-foreground">
          Link this device by confirming a QR code from the Telegram app on your
          phone.
        </p>
        <Button
          type="button"
          class="h-10 w-full gap-2"
          :disabled="busy"
          @click="emit('start-qr')"
        >
          <HugeiconsIcon
            :icon="QrCodeIcon"
            :size="16"
            :stroke-width="1.85"
            aria-hidden="true"
          />
          <span>Link with QR code</span>
        </Button>
      </template>

      <form
        v-else
        class="flex flex-col gap-3"
        novalidate
        @submit.prevent="handlePhoneSubmit"
      >
        <div class="flex flex-col gap-1.5">
          <label
            :for="phoneId"
            class="text-[0.8125rem] font-medium text-foreground"
          >
            Phone number
          </label>
          <Input
            :id="phoneId"
            :model-value="phone"
            type="tel"
            autocomplete="tel"
            placeholder="+[country code] [number]"
            :disabled="busy"
            :aria-describedby="displayError ? errorId : undefined"
            required
            @update:model-value="phone = toText($event); validationError = null"
          />
        </div>
        <div class="flex items-center gap-2">
          <Button
            type="submit"
            class="h-10 flex-1"
            :disabled="busy || !phone.trim()"
          >
            {{ busy ? "Sending…" : "Send code" }}
          </Button>
          <Button
            v-if="allowCancel"
            type="button"
            variant="ghost"
            class="h-10"
            :disabled="busy"
            @click="emit('cancel')"
          >
            Cancel
          </Button>
        </div>
      </form>
    </div>

    <div
      v-else-if="state === 'pairing'"
      class="flex flex-col items-center gap-3 text-center"
    >
      <template v-if="qrCode">
        <QrCode
          :value="qrCode"
          :size="240"
          ecc="L"
          label="Telegram pairing QR code"
        />
        <div class="space-y-1">
          <p class="text-[0.8125rem] font-medium leading-[1.4] text-foreground">
            Open Telegram &gt; Settings &gt; Devices &gt; Link Desktop Device
          </p>
          <p role="status" class="text-[0.75rem] text-muted-foreground">
            QR code refreshes automatically.
          </p>
        </div>
      </template>

      <div
        v-else
        role="status"
        class="flex min-h-[160px] flex-col items-center justify-center gap-2 text-[0.8125rem] text-muted-foreground"
      >
        <HugeiconsIcon
          :icon="RefreshIcon"
          :size="20"
          :stroke-width="1.75"
          class="motion-safe:animate-spin"
          aria-hidden="true"
        />
        <span>Generating QR code…</span>
      </div>

      <div class="flex w-full items-center justify-center gap-2 pt-0.5">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          class="h-8 text-[0.75rem]"
          :disabled="busy"
          @click="emit('cancel')"
        >
          Cancel
        </Button>
      </div>
    </div>

    <div
      v-else-if="state === 'connecting'"
      role="status"
      class="flex flex-col items-center gap-3 py-4 text-center"
    >
      <HugeiconsIcon
        :icon="RefreshIcon"
        :size="20"
        :stroke-width="1.75"
        class="text-muted-foreground motion-safe:animate-spin"
        aria-hidden="true"
      />
      <p class="text-[0.8125rem] text-muted-foreground">
        Connecting to Telegram…
      </p>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        class="h-8 text-[0.75rem]"
        :disabled="busy"
        @click="emit('cancel')"
      >
        Cancel
      </Button>
    </div>

    <form
      v-else-if="state === 'wait_code'"
      class="flex flex-col gap-3"
      novalidate
      @submit.prevent="handleCodeSubmit"
    >
      <div class="flex flex-col gap-1.5">
        <label :for="codeId" class="text-[0.8125rem] font-medium text-foreground">
          Login code
        </label>
        <Input
          :id="codeId"
          :model-value="code"
          type="text"
          inputmode="numeric"
          autocomplete="one-time-code"
          placeholder="Verification code"
          :disabled="busy"
          :aria-describedby="displayError ? errorId : undefined"
          required
          @update:model-value="code = toText($event); validationError = null"
        />
        <p class="text-[0.75rem] text-muted-foreground">
          Enter the code Telegram sent to your device or SMS.
        </p>
      </div>
      <div class="flex items-center gap-2">
        <Button
          type="submit"
          class="h-10 flex-1"
          :disabled="busy || !code.trim()"
        >
          {{ busy ? "Verifying…" : "Verify" }}
        </Button>
        <Button
          type="button"
          variant="ghost"
          class="h-10"
          :disabled="busy"
          @click="emit('cancel')"
        >
          Start over
        </Button>
      </div>
    </form>

    <form
      v-else-if="state === 'wait_password'"
      class="flex flex-col gap-3"
      novalidate
      @submit.prevent="handlePasswordSubmit"
    >
      <div class="flex flex-col gap-1.5">
        <label :for="passwordId" class="text-[0.8125rem] font-medium text-foreground">
          2FA password
        </label>
        <div class="relative flex items-center">
          <Input
            :id="passwordId"
            :model-value="password"
            :type="showPassword ? 'text' : 'password'"
            autocomplete="current-password"
            placeholder="Cloud password"
            class="pr-11 md:pr-10"
            :disabled="busy"
            :aria-describedby="displayError ? errorId : undefined"
            required
            @update:model-value="password = toText($event); validationError = null"
          />
          <button
            type="button"
            :aria-label="showPassword ? 'Hide password' : 'Show password'"
            :aria-pressed="showPassword"
            :disabled="busy"
            class="absolute right-0.5 inline-flex h-10 w-10 md:h-8 md:w-8 items-center justify-center rounded-[8px] text-muted-foreground transition-colors duration-150 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            @click="showPassword = !showPassword"
          >
            <HugeiconsIcon
              :icon="showPassword ? ViewOffIcon : ViewIcon"
              :size="16"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </button>
        </div>
      </div>
      <div class="flex items-center gap-2">
        <Button
          type="submit"
          class="h-10 flex-1"
          :disabled="busy || !password"
        >
          {{ busy ? "Unlocking…" : "Unlock" }}
        </Button>
        <Button
          type="button"
          variant="ghost"
          class="h-10"
          :disabled="busy"
          @click="emit('cancel')"
        >
          Start over
        </Button>
      </div>
    </form>

    <div
      v-else-if="state === 'connected'"
      class="flex items-start gap-2.5 rounded-[10px] border border-border bg-sidebar px-3 py-2.5"
    >
      <HugeiconsIcon
        :icon="CheckmarkCircle02Icon"
        :size="18"
        :stroke-width="1.75"
        class="mt-0.5 shrink-0 text-status-ok"
        aria-hidden="true"
      />
      <div class="min-w-0 flex-1">
        <p class="text-[0.8125rem] font-semibold text-foreground">
          Telegram connected
        </p>
        <p
          v-if="accountSummary"
          class="mt-0.5 truncate font-mono text-[0.75rem] text-muted-foreground"
        >
          {{ accountSummary }}
        </p>
      </div>
    </div>
  </div>
</template>
