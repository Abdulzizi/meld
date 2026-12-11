<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { encode } from "uqr";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import {
  engineCommand,
  onEngineEvent,
  type EngineConnectionState,
  type EngineEvent,
  type EngineMessageEvent,
  type EngineNetwork,
} from "@/lib/ipc";
import type { UnlistenFn } from "@tauri-apps/api/event";

const props = defineProps<{
  open: boolean;
}>();

const emit = defineEmits<{
  (e: "update:open", value: boolean): void;
}>();

const waState = ref<EngineConnectionState>("logged_out");
const waJid = ref("");
const waQrCode = ref("");

const tgState = ref<EngineConnectionState>("logged_out");
const tgUser = ref("");
const tgPhone = ref("");
const tgCode = ref("");
const tgPassword = ref("");

const messages = ref<EngineMessageEvent[]>([]);
const selectedChatKey = ref("");
const sendText = ref("");
const errorMessage = ref<string | null>(null);
const busy = ref(false);

let unlisten: UnlistenFn | null = null;

const qrVector = computed<{ size: number; path: string } | null>(() => {
  if (!waQrCode.value) return null;
  try {
    const encoded = encode(waQrCode.value, { border: 2, ecc: "M" });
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

interface ChatOption {
  key: string;
  network: EngineNetwork;
  chatId: string;
  label: string;
}

const chatOptions = computed<ChatOption[]>(() => {
  const seen = new Map<string, ChatOption>();
  for (const msg of messages.value) {
    const key = `${msg.network}:${msg.chat_id}`;
    if (!seen.has(key)) {
      seen.set(key, {
        key,
        network: msg.network,
        chatId: msg.chat_id,
        label: `[${msg.network}] ${msg.chat_name || msg.chat_id}`,
      });
    }
  }
  return Array.from(seen.values());
});

watch(chatOptions, (options) => {
  if (options.length > 0 && !options.some((opt) => opt.key === selectedChatKey.value)) {
    selectedChatKey.value = options[0].key;
  }
});

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      errorMessage.value = null;
      void runCommand({ cmd: "status" });
    }
  },
);

function handleEvent(event: EngineEvent): void {
  if (event.type === "wa_qr") {
    waQrCode.value = event.code;
  } else if (event.type === "wa_state") {
    waState.value = event.state;
    waJid.value = event.jid ?? "";
    if (event.state === "connected" || event.state === "logged_out") {
      waQrCode.value = "";
    }
  } else if (event.type === "tg_state") {
    tgState.value = event.state;
    tgUser.value = event.user ?? "";
    if (event.state === "connected" || event.state === "logged_out") {
      tgCode.value = "";
      tgPassword.value = "";
    }
  } else if (event.type === "message") {
    messages.value = [...messages.value, event].slice(-50);
  } else if (event.type === "error") {
    errorMessage.value = `[${event.network}] ${event.message}`;
  }
}

async function runCommand(cmd: Parameters<typeof engineCommand>[0]): Promise<void> {
  busy.value = true;
  errorMessage.value = null;
  try {
    await engineCommand(cmd);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : String(err);
  } finally {
    busy.value = false;
  }
}

async function handleSend(): Promise<void> {
  const target = chatOptions.value.find((opt) => opt.key === selectedChatKey.value);
  const text = sendText.value.trim();
  if (!target || !text) return;
  await runCommand({
    cmd: "send",
    network: target.network,
    chat_id: target.chatId,
    text,
  });
  sendText.value = "";
}

function toText(value: string | number | undefined): string {
  return value === undefined ? "" : String(value);
}

onMounted(async () => {
  unlisten = await onEngineEvent(handleEvent);
  if (props.open) {
    await runCommand({ cmd: "status" });
  }
});

onUnmounted(() => {
  if (unlisten) {
    unlisten();
    unlisten = null;
  }
});
</script>

<template>
  <Dialog :open="open" @update:open="emit('update:open', $event)">
    <DialogContent class="flex max-h-[85dvh] max-w-[640px] flex-col gap-4 overflow-y-auto p-5">
      <DialogHeader class="pr-8">
        <DialogTitle>On-device connections (experimental)</DialogTitle>
        <DialogDescription>
          Direct WhatsApp and Telegram connections running inside the app process.
        </DialogDescription>
      </DialogHeader>

      <div
        v-if="errorMessage"
        role="alert"
        class="rounded-[10px] bg-destructive-subtle px-3 py-2 text-[0.8125rem] text-destructive [overflow-wrap:anywhere]"
      >
        {{ errorMessage }}
      </div>

      <div class="grid gap-3 sm:grid-cols-2">
        <section class="flex flex-col gap-3 rounded-[12px] border border-border bg-sidebar p-3.5">
          <div class="flex items-center justify-between gap-2">
            <div class="min-w-0 flex-1">
              <h3 class="text-[0.875rem] font-semibold text-foreground">WhatsApp</h3>
              <p class="text-[0.75rem] text-muted-foreground">
                State: <span class="font-mono text-foreground">{{ waState }}</span>
              </p>
              <p v-if="waJid" class="truncate font-mono text-[0.75rem] text-muted-foreground">
                {{ waJid }}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-1.5">
              <Button
                v-if="waState === 'logged_out'"
                type="button"
                size="sm"
                :disabled="busy"
                @click="runCommand({ cmd: 'wa_login' })"
              >
                Link WhatsApp
              </Button>
              <Button
                v-else
                type="button"
                variant="outline"
                size="sm"
                :disabled="busy"
                @click="runCommand({ cmd: 'wa_logout' })"
              >
                Disconnect
              </Button>
            </div>
          </div>

          <div v-if="qrVector" class="flex justify-center rounded-[12px] border border-border bg-white p-3">
            <svg
              :viewBox="`0 0 ${qrVector.size} ${qrVector.size}`"
              width="176"
              height="176"
              role="img"
              aria-label="WhatsApp pairing QR code"
              shape-rendering="crispEdges"
              class="block h-[176px] w-[176px]"
            >
              <rect width="100%" height="100%" fill="#ffffff" />
              <path :d="qrVector.path" fill="#111111" />
            </svg>
          </div>
        </section>

        <section class="flex flex-col gap-3 rounded-[12px] border border-border bg-sidebar p-3.5">
          <div class="flex items-center justify-between gap-2">
            <div class="min-w-0 flex-1">
              <h3 class="text-[0.875rem] font-semibold text-foreground">Telegram</h3>
              <p class="text-[0.75rem] text-muted-foreground">
                State: <span class="font-mono text-foreground">{{ tgState }}</span>
              </p>
              <p v-if="tgUser" class="truncate font-mono text-[0.75rem] text-muted-foreground">
                {{ tgUser }}
              </p>
            </div>
            <Button
              v-if="tgState !== 'logged_out'"
              type="button"
              variant="outline"
              size="sm"
              class="shrink-0"
              :disabled="busy"
              @click="runCommand({ cmd: 'tg_logout' })"
            >
              Disconnect
            </Button>
          </div>

          <form
            v-if="tgState === 'logged_out'"
            class="flex items-center gap-2"
            @submit.prevent="runCommand({ cmd: 'tg_login', phone: tgPhone.trim() })"
          >
            <Input
              :model-value="tgPhone"
              type="tel"
              placeholder="+15551234567"
              class="flex-1 bg-background"
              :disabled="busy"
              @update:model-value="tgPhone = toText($event)"
            />
            <Button type="submit" size="sm" :disabled="busy || !tgPhone.trim()">
              Send code
            </Button>
          </form>

          <form
            v-else-if="tgState === 'wait_code'"
            class="flex items-center gap-2"
            @submit.prevent="runCommand({ cmd: 'tg_code', code: tgCode.trim() })"
          >
            <Input
              :model-value="tgCode"
              type="text"
              placeholder="Login code"
              class="flex-1 bg-background"
              :disabled="busy"
              @update:model-value="tgCode = toText($event)"
            />
            <Button type="submit" size="sm" :disabled="busy || !tgCode.trim()">
              Verify
            </Button>
          </form>

          <form
            v-else-if="tgState === 'wait_password'"
            class="flex items-center gap-2"
            @submit.prevent="runCommand({ cmd: 'tg_password', password: tgPassword })"
          >
            <Input
              :model-value="tgPassword"
              type="password"
              placeholder="2FA password"
              class="flex-1 bg-background"
              :disabled="busy"
              @update:model-value="tgPassword = toText($event)"
            />
            <Button type="submit" size="sm" :disabled="busy || !tgPassword">
              Unlock
            </Button>
          </form>
        </section>
      </div>

      <section class="flex flex-col gap-2 rounded-[12px] border border-border bg-sidebar p-3.5">
        <div class="flex items-center justify-between gap-2">
          <h3 class="text-[0.875rem] font-semibold text-foreground">
            Recent messages ({{ messages.length }})
          </h3>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            :disabled="busy"
            @click="runCommand({ cmd: 'status' })"
          >
            Refresh status
          </Button>
        </div>

        <div
          v-if="messages.length === 0"
          class="rounded-[10px] border border-dashed border-border bg-background px-3 py-4 text-center text-[0.8125rem] text-muted-foreground"
        >
          No incoming or outgoing messages yet.
        </div>

        <ul
          v-else
          class="flex max-h-[220px] flex-col gap-1.5 overflow-y-auto rounded-[10px] border border-border bg-background p-2.5"
        >
          <li
            v-for="(msg, idx) in messages"
            :key="`${msg.network}-${msg.chat_id}-${msg.timestamp}-${idx}`"
            class="rounded-[8px] bg-sidebar px-2.5 py-1.5 text-[0.8125rem]"
          >
            <div class="flex items-center justify-between gap-2 text-[0.75rem] text-muted-foreground">
              <span class="truncate font-medium text-foreground">
                [{{ msg.network }}] {{ msg.chat_name || msg.chat_id }}
              </span>
              <span class="shrink-0">{{ msg.from_me ? "You" : msg.sender }}</span>
            </div>
            <p class="mt-0.5 text-foreground [overflow-wrap:anywhere]">{{ msg.text }}</p>
          </li>
        </ul>

        <form class="flex flex-wrap items-center gap-2 pt-1" @submit.prevent="handleSend">
          <select
            v-model="selectedChatKey"
            aria-label="Target chat"
            :disabled="chatOptions.length === 0 || busy"
            class="h-10 max-w-[220px] rounded-[10px] border border-input bg-background px-2.5 text-[0.8125rem] text-foreground disabled:opacity-50"
          >
            <option v-if="chatOptions.length === 0" value="">No chats received</option>
            <option v-for="opt in chatOptions" :key="opt.key" :value="opt.key">
              {{ opt.label }}
            </option>
          </select>
          <Input
            :model-value="sendText"
            type="text"
            placeholder="Message text"
            class="min-w-[160px] flex-1 bg-background"
            :disabled="chatOptions.length === 0 || busy"
            @update:model-value="sendText = toText($event)"
          />
          <Button
            type="submit"
            size="sm"
            :disabled="chatOptions.length === 0 || !sendText.trim() || busy"
          >
            Send
          </Button>
        </form>
      </section>
    </DialogContent>
  </Dialog>
</template>
