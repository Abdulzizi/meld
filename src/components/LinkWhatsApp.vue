<script setup lang="ts">
import { computed } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import CheckmarkCircle02Icon from "@hugeicons/core-free-icons/CheckmarkCircle02Icon";
import QrCodeIcon from "@hugeicons/core-free-icons/QrCodeIcon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import QrCode from "@/components/QrCode.vue";
import { Button } from "@/components/ui/button";
import type { EngineConnectionState } from "@/lib/ipc";

const props = defineProps<{
  state: EngineConnectionState;
  qrCode: string;
  accountId?: string;
  accountName?: string;
  error?: string | null;
  busy?: boolean;
}>();

const emit = defineEmits<{
  (e: "start"): void;
  (e: "cancel"): void;
}>();

const accountSummary = computed(() => {
  const name = props.accountName?.trim();
  const id = props.accountId?.trim();
  if (name && id && name !== id) {
    return `${name} (${id})`;
  }
  return name || id || "";
});
</script>

<template>
  <div class="flex flex-col gap-3">
    <div
      v-if="error"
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
      <span class="min-w-0 [overflow-wrap:anywhere]">{{ error }}</span>
    </div>

    <div v-if="state === 'logged_out'" class="flex flex-col gap-3">
      <p class="text-[0.8125rem] leading-[1.45] text-muted-foreground">
        Scan a QR code from your phone to link WhatsApp directly on this device.
      </p>
      <Button
        type="button"
        class="h-10 w-full gap-2"
        :disabled="busy"
        @click="emit('start')"
      >
        <HugeiconsIcon
          :icon="QrCodeIcon"
          :size="16"
          :stroke-width="1.85"
          aria-hidden="true"
        />
        <span>Link WhatsApp</span>
      </Button>
    </div>

    <div
      v-else-if="state === 'pairing'"
      class="flex flex-col items-center gap-3 text-center"
    >
      <template v-if="qrCode">
        <QrCode
          :value="qrCode"
          :size="184"
          ecc="M"
          label="WhatsApp pairing QR code"
        />
        <div class="space-y-1">
          <p class="text-[0.8125rem] font-medium leading-[1.4] text-foreground">
            Open WhatsApp &gt; Linked devices &gt; Link a device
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
          variant="outline"
          size="sm"
          class="h-8 gap-1.5 text-[0.75rem]"
          :disabled="busy"
          @click="emit('start')"
        >
          <HugeiconsIcon
            :icon="RefreshIcon"
            :size="13"
            :stroke-width="1.75"
            aria-hidden="true"
          />
          <span>Refresh QR</span>
        </Button>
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
        Connecting to WhatsApp…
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
          WhatsApp connected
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
