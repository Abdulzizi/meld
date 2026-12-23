<script setup lang="ts">
import { computed, onUnmounted, ref } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import ArrowUp02Icon from "@hugeicons/core-free-icons/ArrowUp02Icon";
import Delete02Icon from "@hugeicons/core-free-icons/Delete02Icon";
import Mic01Icon from "@hugeicons/core-free-icons/Mic01Icon";
import PauseIcon from "@hugeicons/core-free-icons/PauseIcon";
import {
  checkPermission as checkMicPermission,
  getStatus as getRecorderStatus,
  pauseRecording,
  requestPermission as requestMicPermission,
  resumeRecording,
  startRecording,
  stopRecording,
} from "tauri-plugin-audio-recorder-api";
import { discardVoiceNote, prepareVoiceRecording } from "@/lib/ipc";
import { formatDuration } from "@/lib/media";
import { warnQuiet } from "@/lib/toast";

const props = defineProps<{
  roomId: string | null;
  sending: boolean;
}>();

const emit = defineEmits<{
  (e: "send-voice", filePath: string, durationMs: number): void;
  (e: "error", message: string | null): void;
}>();

const recordingState = ref<"idle" | "recording" | "paused">("idle");
const busy = ref(false);
const recordingMs = ref(0);

let recordingTimer: number | null = null;
let recordingStartedAt = 0;
let recordingAccumulatedMs = 0;
let recordingOutputBase: string | null = null;

const isRecording = computed(() => recordingState.value !== "idle");
const recordingLabel = computed(() => formatDuration(recordingMs.value) || "0:00");

function stopRecordingClock(): void {
  if (recordingTimer !== null) {
    window.clearInterval(recordingTimer);
    recordingTimer = null;
  }
}

function startRecordingClock(): void {
  stopRecordingClock();
  recordingTimer = window.setInterval(() => {
    if (recordingState.value === "recording") {
      recordingMs.value = recordingAccumulatedMs + (Date.now() - recordingStartedAt);
      void getRecorderStatus()
        .then((status) => {
          if (status.state === "recording" && status.durationMs > 0) {
            recordingMs.value = status.durationMs;
          }
        })
        .catch(warnQuiet("recorder status"));
    }
  }, 250);
}

async function begin(): Promise<void> {
  if (busy.value || recordingState.value !== "idle" || props.sending || !props.roomId) {
    return;
  }
  busy.value = true;
  emit("error", null);
  try {
    let perm = await checkMicPermission();
    if (!perm.granted) {
      if (!perm.canRequest) {
        emit(
          "error",
          "Microphone access is blocked. Enable microphone permission for Meld in system settings.",
        );
        return;
      }
      perm = await requestMicPermission();
      if (!perm.granted) {
        emit("error", "Microphone permission is required to record voice notes.");
        return;
      }
    }
    const outputPath = await prepareVoiceRecording();
    recordingOutputBase = outputPath;
    await startRecording({
      outputPath,
      quality: "medium",
      maxDuration: 300,
    });
    recordingAccumulatedMs = 0;
    recordingStartedAt = Date.now();
    recordingMs.value = 0;
    recordingState.value = "recording";
    startRecordingClock();
  } catch (err) {
    recordingOutputBase = null;
    recordingState.value = "idle";
    emit(
      "error",
      err instanceof Error
        ? err.message
        : typeof err === "string"
          ? err
          : "Could not start microphone recording.",
    );
  } finally {
    busy.value = false;
  }
}

async function togglePause(): Promise<void> {
  if (busy.value || recordingState.value === "idle") {
    return;
  }
  busy.value = true;
  try {
    if (recordingState.value === "recording") {
      await pauseRecording();
      recordingAccumulatedMs = recordingMs.value;
      recordingState.value = "paused";
      stopRecordingClock();
    } else {
      await resumeRecording();
      recordingStartedAt = Date.now();
      recordingState.value = "recording";
      startRecordingClock();
    }
  } catch (err) {
    emit(
      "error",
      err instanceof Error ? err.message : "Could not update recording state.",
    );
  } finally {
    busy.value = false;
  }
}

async function discard(): Promise<void> {
  if (recordingState.value === "idle" && !recordingOutputBase) {
    return;
  }
  stopRecordingClock();
  const prevState = recordingState.value;
  const fallbackBase = recordingOutputBase;
  recordingState.value = "idle";
  recordingMs.value = 0;
  recordingAccumulatedMs = 0;
  recordingOutputBase = null;
  if (prevState !== "idle") {
    try {
      const result = await stopRecording();
      if (result.filePath) {
        await discardVoiceNote(result.filePath);
      }
    } catch {
      if (fallbackBase) {
        void discardVoiceNote(`${fallbackBase}.wav`).catch(warnQuiet("discard voice note"));
        void discardVoiceNote(`${fallbackBase}.m4a`).catch(warnQuiet("discard voice note"));
      }
    }
  }
}

async function finish(): Promise<void> {
  if (busy.value || recordingState.value === "idle" || !props.roomId) {
    return;
  }
  busy.value = true;
  stopRecordingClock();
  const elapsedFallback = recordingMs.value;
  try {
    const result = await stopRecording();
    recordingState.value = "idle";
    recordingMs.value = 0;
    recordingAccumulatedMs = 0;
    recordingOutputBase = null;
    if (!result.filePath || result.fileSize === 0) {
      emit("error", "Voice recording was empty.");
      return;
    }
    const duration = result.durationMs > 0 ? result.durationMs : elapsedFallback;
    if (duration < 300) {
      await discardVoiceNote(result.filePath);
      emit("error", "Hold or record a little longer before sending.");
      return;
    }
    emit("send-voice", result.filePath, duration);
  } catch (err) {
    recordingState.value = "idle";
    recordingMs.value = 0;
    recordingAccumulatedMs = 0;
    recordingOutputBase = null;
    emit(
      "error",
      err instanceof Error
        ? err.message
        : typeof err === "string"
          ? err
          : "Could not finish voice recording.",
    );
  } finally {
    busy.value = false;
  }
}

onUnmounted(() => {
  void discard();
});

defineExpose({
  begin,
  discard,
  isRecording,
  busy,
});
</script>

<template>
  <div
    v-if="isRecording"
    class="flex items-center gap-2 rounded-[22px] border border-destructive/40 bg-background px-1.5 py-1.5"
  >
    <button
      type="button"
      aria-label="Discard voice note"
      title="Discard"
      :disabled="busy"
      class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full text-destructive transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-destructive-subtle before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      @click="discard"
    >
      <HugeiconsIcon
        :icon="Delete02Icon"
        :size="17"
        :stroke-width="1.75"
        aria-hidden="true"
      />
    </button>

    <div class="flex min-w-0 flex-1 items-center gap-2.5 px-1.5" role="status" aria-live="off">
      <span
        class="h-2.5 w-2.5 shrink-0 rounded-full"
        :class="recordingState === 'recording' ? 'bg-destructive' : 'bg-status-idle'"
        aria-hidden="true"
      />
      <span class="text-[0.875rem] font-semibold text-foreground tabular-nums">
        {{ recordingLabel }}
      </span>
      <span class="truncate text-[0.8125rem] text-muted-foreground">
        {{ recordingState === "paused" ? "Paused" : "Recording voice note" }}
      </span>
    </div>

    <button
      type="button"
      :aria-label="recordingState === 'paused' ? 'Resume recording' : 'Pause recording'"
      :title="recordingState === 'paused' ? 'Resume' : 'Pause'"
      :disabled="busy"
      class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-row-hover hover:text-foreground before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      @click="togglePause"
    >
      <HugeiconsIcon
        :icon="recordingState === 'paused' ? Mic01Icon : PauseIcon"
        :size="17"
        :stroke-width="1.85"
        aria-hidden="true"
      />
    </button>

    <button
      type="button"
      aria-label="Send voice note"
      title="Send voice note"
      :disabled="busy || sending"
      class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:brightness-95 active:brightness-90 disabled:opacity-60 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      @click="finish"
    >
      <HugeiconsIcon
        :icon="ArrowUp02Icon"
        :size="18"
        :stroke-width="2"
        aria-hidden="true"
      />
    </button>
  </div>
</template>
