<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Download01Icon from "@hugeicons/core-free-icons/Download01Icon";
import File01Icon from "@hugeicons/core-free-icons/File01Icon";
import Image01Icon from "@hugeicons/core-free-icons/Image01Icon";
import Mic01Icon from "@hugeicons/core-free-icons/Mic01Icon";
import PauseIcon from "@hugeicons/core-free-icons/PauseIcon";
import PlayIcon from "@hugeicons/core-free-icons/PlayIcon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import type { TimelineItem } from "@/lib/ipc";
import {
  downloadMediaFile,
  formatDuration,
  formatFileSize,
  getCachedMediaUrl,
  getCachedPreviewUrl,
  loadMediaUrl,
  loadPreviewUrl,
  mediaTooLargeBytes,
  shortMimeLabel,
} from "@/lib/media";

const GIF_AUTOLOAD_MAX_BYTES = 8 * 1024 * 1024;

const props = defineProps<{
  item: TimelineItem;
}>();

const emit = defineEmits<{
  (e: "open-lightbox", item: TimelineItem): void;
  (e: "video-controls", active: boolean): void;
}>();

const rootEl = ref<HTMLElement | null>(null);
const videoStickerEl = ref<HTMLVideoElement | null>(null);
const audioEl = ref<HTMLAudioElement | null>(null);
const audioPlaying = ref(false);
const audioCurrentSec = ref(0);
const audioDurationSec = ref(0);
const audioRate = ref<1 | 1.5 | 2>(1);
const pendingAudioPlay = ref(false);
const isVisible = ref(false);
const previewUrl = ref<string | null>(null);
const previewLoading = ref(false);
const previewError = ref(false);
const fullUrl = ref<string | null>(null);
const fullLoading = ref(false);
const fullError = ref(false);
const videoStickerFallback = ref(false);
const stickerPaused = ref(false);
const downloading = ref(false);
const downloadError = ref(false);
const oversizeBytes = ref<number | null>(null);

let observer: IntersectionObserver | null = null;
let tokenCounter = 0;

const oversizeLabel = computed(() => {
  const bytes = oversizeBytes.value;
  return bytes ? `Too large to preview (${formatFileSize(bytes)})` : "";
});

const reducedMotion = computed(
  () =>
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches,
);

const media = computed(() => props.item.media);
const mimeLower = computed(() => media.value?.mime?.toLowerCase() ?? "");
const isVideoSticker = computed(
  () => props.item.kind === "sticker" && mimeLower.value.startsWith("video/"),
);
const isLottieSticker = computed(
  () =>
    props.item.kind === "sticker" &&
    (mimeLower.value === "application/x-tgsticker" ||
      mimeLower.value === "application/json"),
);
const shouldAnimateImage = computed(
  () =>
    Boolean(media.value?.is_gif) ||
    mimeLower.value === "image/gif" ||
    mimeLower.value === "image/apng",
);
const shouldAutoLoadGifVideo = computed(
  () =>
    props.item.kind === "video" &&
    Boolean(media.value?.is_gif) &&
    (media.value?.size === undefined ||
      media.value.size <= GIF_AUTOLOAD_MAX_BYTES),
);
const hasNativeVideoControls = computed(
  () =>
    props.item.kind === "video" &&
    Boolean(fullUrl.value) &&
    (!media.value?.is_gif || reducedMotion.value),
);

const stickerBox = computed(() => {
  const maxDim = 168;
  const minDim = 92;
  const w = media.value?.width;
  const h = media.value?.height;
  if (!w || !h || w <= 0 || h <= 0) {
    return { width: 152, height: 152 };
  }
  const scale = Math.min(maxDim / Math.max(w, h), 1);
  const scaledW = Math.round(w * scale);
  const scaledH = Math.round(h * scale);
  if (Math.max(scaledW, scaledH) < minDim) {
    const boost = minDim / Math.max(scaledW, scaledH);
    return {
      width: Math.round(scaledW * boost),
      height: Math.round(scaledH * boost),
    };
  }
  return { width: scaledW, height: scaledH };
});

const frameBoxStyle = computed(() => {
  const maxW = props.item.kind === "video" ? 320 : 300;
  const maxH = 360;
  const minW = 168;
  const w = media.value?.width;
  const h = media.value?.height;
  if (!w || !h || w <= 0 || h <= 0) {
    const ratio = props.item.kind === "video" ? 16 / 9 : 4 / 3;
    return {
      width: `min(${maxW}px, 68vw)`,
      aspectRatio: String(ratio),
    };
  }
  const clampedRatio = Math.min(2.2, Math.max(0.45, w / h));
  let targetW = maxW;
  let targetH = targetW / clampedRatio;
  if (targetH > maxH) {
    targetH = maxH;
    targetW = Math.max(minW, Math.round(targetH * clampedRatio));
  }
  return {
    width: `min(${Math.round(targetW)}px, 68vw)`,
    aspectRatio: String(clampedRatio),
  };
});

const displayFilename = computed(
  () =>
    media.value?.filename?.trim() ||
    (props.item.kind === "audio"
      ? "Audio"
      : props.item.kind === "video"
        ? "Video"
        : props.item.kind === "image"
          ? "Photo"
          : "File"),
);

const stickerAlt = computed(() => {
  const text = props.item.body?.trim();
  if (!text || /^sticker\.(webp|webm|gif|png|tgs)$/i.test(text)) {
    return "Sticker";
  }
  return `Sticker: ${text}`;
});

const stickerFallbackLabel = computed(() => {
  const text = props.item.body?.trim();
  if (!text || /^sticker\.(webp|webm|gif|png|tgs)$/i.test(text)) {
    return "";
  }
  return text;
});

const sizeLabel = computed(() => formatFileSize(media.value?.size));
const durationLabel = computed(() => formatDuration(media.value?.duration_ms));
const fileMetaLine = computed(() => {
  const parts: string[] = [];
  if (sizeLabel.value) {
    parts.push(sizeLabel.value);
  }
  parts.push(shortMimeLabel(media.value?.mime, media.value?.filename));
  return parts.join(" · ");
});

const audioMetaLine = computed(() => {
  const parts: string[] = [];
  if (durationLabel.value) {
    parts.push(durationLabel.value);
  }
  if (sizeLabel.value) {
    parts.push(sizeLabel.value);
  }
  return parts.join(" · ");
});

const isVoiceMessage = computed(
  () => props.item.kind === "audio" && Boolean(media.value?.is_voice),
);

const voiceBars = computed<number[]>(() => {
  const raw = media.value?.waveform;
  if (raw && raw.length > 0) {
    const out: number[] = [];
    for (let i = 0; i < 32; i += 1) {
      const idx = Math.floor((i * raw.length) / 32);
      const val = raw[idx] ?? 20;
      out.push(Math.max(16, Math.min(100, val)));
    }
    return out;
  }
  const seedStr = props.item.event_id || "voice";
  let hash = 2166136261;
  for (let i = 0; i < seedStr.length; i += 1) {
    hash ^= seedStr.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  const bars: number[] = [];
  for (let i = 0; i < 32; i += 1) {
    hash ^= hash << 13;
    hash ^= hash >>> 17;
    hash ^= hash << 5;
    const envelope = Math.sin(((i + 1) / 33) * Math.PI);
    const rand = ((hash >>> 0) % 100) / 100;
    const h = Math.round(18 + (0.35 + 0.65 * envelope) * (24 + rand * 56));
    bars.push(Math.max(16, Math.min(96, h)));
  }
  return bars;
});

const effectiveAudioDurationSec = computed(() => {
  if (Number.isFinite(audioDurationSec.value) && audioDurationSec.value > 0) {
    return audioDurationSec.value;
  }
  const ms = media.value?.duration_ms;
  return ms && ms > 0 ? ms / 1000 : 0;
});

const audioProgress = computed(() => {
  const total = effectiveAudioDurationSec.value;
  if (total <= 0) return 0;
  return Math.max(0, Math.min(1, audioCurrentSec.value / total));
});

const audioTimeLabel = computed(() => {
  const total = effectiveAudioDurationSec.value;
  const current = audioCurrentSec.value;
  if (audioPlaying.value || current > 0) {
    const curStr = formatDuration(Math.round(current * 1000)) || "0:00";
    if (total > 0) {
      return `${curStr} / ${formatDuration(Math.round(total * 1000))}`;
    }
    return curStr;
  }
  if (total > 0) {
    return formatDuration(Math.round(total * 1000)) || "0:00";
  }
  return isVoiceMessage.value ? "Voice note" : sizeLabel.value || "Audio";
});

function toggleAudioPlayback(): void {
  if (!media.value?.source || fullLoading.value) {
    return;
  }
  if (!fullUrl.value) {
    pendingAudioPlay.value = true;
    loadFullMedia();
    return;
  }
  const el = audioEl.value;
  if (!el) {
    return;
  }
  if (el.paused) {
    el.playbackRate = audioRate.value;
    void el.play().catch(() => {
      audioPlaying.value = false;
    });
  } else {
    el.pause();
  }
}

function onAudioLoadedMetadata(): void {
  const el = audioEl.value;
  if (!el) return;
  if (Number.isFinite(el.duration) && el.duration > 0) {
    audioDurationSec.value = el.duration;
  }
  el.playbackRate = audioRate.value;
  if (pendingAudioPlay.value) {
    pendingAudioPlay.value = false;
    void el.play().catch(() => {
      audioPlaying.value = false;
    });
  }
}

function onAudioTimeUpdate(): void {
  const el = audioEl.value;
  if (!el) return;
  audioCurrentSec.value = el.currentTime;
}

function onAudioEnded(): void {
  audioPlaying.value = false;
  audioCurrentSec.value = 0;
}

function seekAudioRatio(ratio: number): void {
  const clamped = Math.max(0, Math.min(1, ratio));
  const total = effectiveAudioDurationSec.value;
  if (!fullUrl.value) {
    pendingAudioPlay.value = true;
    loadFullMedia();
    return;
  }
  const el = audioEl.value;
  if (!el || total <= 0) return;
  el.currentTime = clamped * total;
  audioCurrentSec.value = el.currentTime;
}

function onTrackClick(event: MouseEvent): void {
  const target = event.currentTarget;
  if (!(target instanceof HTMLElement)) return;
  const rect = target.getBoundingClientRect();
  if (rect.width <= 0) return;
  seekAudioRatio((event.clientX - rect.left) / rect.width);
}

function onTrackKeydown(event: KeyboardEvent): void {
  const total = effectiveAudioDurationSec.value;
  if (total <= 0) return;
  if (event.key === "ArrowRight") {
    event.preventDefault();
    seekAudioRatio((audioCurrentSec.value + 5) / total);
  } else if (event.key === "ArrowLeft") {
    event.preventDefault();
    seekAudioRatio((audioCurrentSec.value - 5) / total);
  }
}

function cycleAudioRate(): void {
  const next: 1 | 1.5 | 2 =
    audioRate.value === 1 ? 1.5 : audioRate.value === 1.5 ? 2 : 1;
  audioRate.value = next;
  if (audioEl.value) {
    audioEl.value.playbackRate = next;
  }
}

const videoBadgeLine = computed(() => {
  const parts: string[] = [];
  if (media.value?.is_gif) {
    parts.push("GIF");
  }
  if (durationLabel.value && !media.value?.is_gif) {
    parts.push(durationLabel.value);
  }
  if (sizeLabel.value) {
    parts.push(sizeLabel.value);
  }
  return parts.join(" · ");
});

function loadPreview(): void {
  const att = media.value;
  if (!att) {
    return;
  }
  tokenCounter += 1;
  const token = tokenCounter;
  previewError.value = false;

  if (props.item.kind === "sticker") {
    if (isLottieSticker.value || videoStickerFallback.value) {
      if (!att.thumbnail_source) {
        previewUrl.value = null;
        previewLoading.value = false;
        return;
      }
      const cached = getCachedMediaUrl(att.thumbnail_source, { mode: "file" });
      if (cached) {
        previewUrl.value = cached;
        return;
      }
      if (!isVisible.value) {
        return;
      }
      previewLoading.value = true;
      void loadMediaUrl(
        att.thumbnail_source,
        att.thumbnail_mime || "image/webp",
        { mode: "file" },
      )
        .then((url) => {
          if (token === tokenCounter) {
            previewUrl.value = url;
          }
        })
        .catch(() => {
          if (token === tokenCounter) {
            previewError.value = true;
          }
        })
        .finally(() => {
          if (token === tokenCounter) {
            previewLoading.value = false;
          }
        });
      return;
    }

    const cached = getCachedMediaUrl(att.source, { mode: "file" });
    if (cached) {
      previewUrl.value = cached;
      return;
    }
    if (!isVisible.value) {
      return;
    }
    previewLoading.value = true;
    void loadMediaUrl(att.source, att.mime || "image/webp", { mode: "file" })
      .then((url) => {
        if (token === tokenCounter) {
          previewUrl.value = url;
          stickerPaused.value = reducedMotion.value;
        }
      })
      .catch(() => {
        if (token === tokenCounter) {
          previewError.value = true;
        }
      })
      .finally(() => {
        if (token === tokenCounter) {
          previewLoading.value = false;
        }
      });
    return;
  }

  if (props.item.kind === "image") {
    const animate = shouldAnimateImage.value;
    const cached = animate
      ? getCachedMediaUrl(att.source, { mode: "file" })
      : getCachedPreviewUrl(att.source);
    if (cached) {
      previewUrl.value = cached;
      return;
    }
    if (!isVisible.value) {
      return;
    }
    previewLoading.value = true;
    const load = animate
      ? loadMediaUrl(att.source, att.mime || "image/gif", { mode: "file" })
      : loadPreviewUrl(att.source, att.mime || "image/jpeg");
    void load
      .then((url) => {
        if (token === tokenCounter) {
          previewUrl.value = url;
        }
      })
      .catch(() => {
        if (token === tokenCounter) {
          previewError.value = true;
        }
      })
      .finally(() => {
        if (token === tokenCounter) {
          previewLoading.value = false;
        }
      });
    return;
  }

  if (props.item.kind === "video") {
    if (shouldAutoLoadGifVideo.value && !fullUrl.value && !fullLoading.value) {
      const cachedGif = getCachedMediaUrl(att.source, { mode: "file" });
      if (cachedGif) {
        fullUrl.value = cachedGif;
        return;
      }
      if (isVisible.value) {
        loadFullMedia();
      }
    }
    if (!att.thumbnail_source) {
      return;
    }
    const cachedThumb = getCachedMediaUrl(att.thumbnail_source, {
      mode: "file",
    });
    if (cachedThumb) {
      previewUrl.value = cachedThumb;
      return;
    }
    if (!isVisible.value) {
      return;
    }
    void loadMediaUrl(
      att.thumbnail_source,
      att.thumbnail_mime || "image/jpeg",
      { mode: "file" },
    )
      .then((url) => {
        if (token === tokenCounter) {
          previewUrl.value = url;
        }
      })
      .catch(() => {});
  }
}

function loadFullMedia(): void {
  const att = media.value;
  if (!att?.source || fullLoading.value) {
    return;
  }
  const cached = getCachedMediaUrl(att.source, { mode: "file" });
  if (cached) {
    fullUrl.value = cached;
    fullError.value = false;
    return;
  }
  fullLoading.value = true;
  fullError.value = false;
  oversizeBytes.value = null;
  const expectedSource = att.source;
  void loadMediaUrl(att.source, att.mime, { mode: "file" })
    .then((url) => {
      if (media.value?.source === expectedSource) {
        fullUrl.value = url;
      }
    })
    .catch((err) => {
      if (media.value?.source === expectedSource) {
        oversizeBytes.value = mediaTooLargeBytes(err);
        fullError.value = true;
      }
    })
    .finally(() => {
      if (media.value?.source === expectedSource) {
        fullLoading.value = false;
      }
    });
}

function onVideoStickerError(): void {
  if (videoStickerFallback.value) {
    previewError.value = true;
    return;
  }
  videoStickerFallback.value = true;
  previewUrl.value = null;
  loadPreview();
}

function toggleVideoStickerPlayback(): void {
  const el = videoStickerEl.value;
  if (!el) {
    return;
  }
  if (el.paused) {
    void el.play().catch(() => {});
    stickerPaused.value = false;
  } else {
    el.pause();
    stickerPaused.value = true;
  }
}

async function handleFileDownload(): Promise<void> {
  const att = media.value;
  if (!att?.source || downloading.value) {
    return;
  }
  downloading.value = true;
  downloadError.value = false;
  oversizeBytes.value = null;
  try {
    await downloadMediaFile(att.source, displayFilename.value, att.mime);
  } catch (err) {
    oversizeBytes.value = mediaTooLargeBytes(err);
    downloadError.value = true;
  } finally {
    downloading.value = false;
  }
}

function resetState(): void {
  tokenCounter += 1;
  previewUrl.value = null;
  previewLoading.value = false;
  previewError.value = false;
  fullUrl.value = null;
  fullLoading.value = false;
  fullError.value = false;
  videoStickerFallback.value = false;
  stickerPaused.value = reducedMotion.value;
  downloading.value = false;
  downloadError.value = false;
  oversizeBytes.value = null;
  audioEl.value?.pause();
  audioPlaying.value = false;
  audioCurrentSec.value = 0;
  audioDurationSec.value = 0;
  audioRate.value = 1;
  pendingAudioPlay.value = false;
}

onMounted(() => {
  const el = rootEl.value;
  if (!el || typeof IntersectionObserver === "undefined") {
    isVisible.value = true;
    loadPreview();
    return;
  }
  observer = new IntersectionObserver(
    (entries) => {
      if (entries.some((entry) => entry.isIntersecting)) {
        isVisible.value = true;
        observer?.disconnect();
        observer = null;
        loadPreview();
      }
    },
    { rootMargin: "260px" },
  );
  observer.observe(el);
  loadPreview();
});

onUnmounted(() => {
  observer?.disconnect();
  observer = null;
  tokenCounter += 1;
  if (hasNativeVideoControls.value) {
    emit("video-controls", false);
  }
  audioEl.value?.pause();
});

watch(hasNativeVideoControls, (active) => {
  emit("video-controls", active);
});

watch(
  () => [props.item.event_id, props.item.media?.source] as const,
  () => {
    resetState();
    loadPreview();
  },
);
</script>

<template>
  <div ref="rootEl" class="min-w-0">
    <template v-if="item.kind === 'sticker'">
      <div
        v-if="!media"
        class="inline-flex items-center gap-2 rounded-[14px] border border-border bg-sidebar px-3 py-2 text-[0.8125rem] text-muted-foreground"
      >
        <HugeiconsIcon
          :icon="Image01Icon"
          :size="16"
          :stroke-width="1.75"
          aria-hidden="true"
        />
        <span>Sticker</span>
      </div>

      <div
        v-else-if="(isLottieSticker || videoStickerFallback) && !media.thumbnail_source"
        class="inline-flex items-center gap-2 rounded-[14px] border border-border bg-sidebar px-3.5 py-2.5 text-[0.8125rem] text-foreground"
      >
        <HugeiconsIcon
          :icon="Image01Icon"
          :size="18"
          :stroke-width="1.75"
          class="text-muted-foreground shrink-0"
          aria-hidden="true"
        />
        <span v-if="stickerFallbackLabel" class="text-[1.125rem] leading-none">
          {{ stickerFallbackLabel }}
        </span>
        <span class="text-muted-foreground">Animated sticker</span>
      </div>

      <div
        v-else
        class="relative flex items-center justify-center overflow-hidden rounded-[12px]"
        :style="{
          width: `${stickerBox.width}px`,
          height: `${stickerBox.height}px`,
        }"
      >
        <div
          v-if="previewLoading && !previewUrl"
          role="status"
          class="flex h-full w-full items-center justify-center rounded-[14px] border border-border bg-sidebar/70 text-[0.75rem] text-muted-foreground"
        >
          Loading sticker…
        </div>

        <button
          v-else-if="previewError"
          type="button"
          class="flex h-full w-full flex-col items-center justify-center gap-1.5 rounded-[14px] border border-border bg-sidebar px-3 text-[0.75rem] text-muted-foreground hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          @click="loadPreview"
        >
          <HugeiconsIcon
            :icon="RefreshIcon"
            :size="16"
            :stroke-width="1.75"
            aria-hidden="true"
          />
          <span>Retry sticker</span>
        </button>

        <template v-else-if="previewUrl && isVideoSticker && !videoStickerFallback">
          <video
            ref="videoStickerEl"
            :src="previewUrl"
            :width="stickerBox.width"
            :height="stickerBox.height"
            :autoplay="!reducedMotion"
            loop
            muted
            playsinline
            :aria-label="stickerAlt"
            class="h-full w-full object-contain"
            @error="onVideoStickerError"
          />
          <button
            v-if="reducedMotion"
            type="button"
            :aria-label="stickerPaused ? 'Play animated sticker' : 'Pause animated sticker'"
            class="absolute bottom-1.5 right-1.5 inline-flex h-7 w-7 items-center justify-center rounded-full bg-black/70 text-white hover:bg-black/85 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            @click="toggleVideoStickerPlayback"
          >
            <HugeiconsIcon
              :icon="PlayIcon"
              :size="13"
              :stroke-width="2"
              aria-hidden="true"
            />
          </button>
        </template>

        <img
          v-else-if="previewUrl"
          :src="previewUrl"
          :alt="stickerAlt"
          :width="stickerBox.width"
          :height="stickerBox.height"
          class="h-full w-full object-contain select-none"
          @error="previewError = true"
        />

        <div
          v-else
          class="h-full w-full rounded-[14px] bg-sidebar/50"
          aria-hidden="true"
        />
      </div>
    </template>

    <template v-else-if="item.kind === 'image'">
      <div
        v-if="!media"
        class="flex items-center gap-2.5 px-2.5 py-1.5 text-[0.875rem]"
      >
        <HugeiconsIcon
          :icon="Image01Icon"
          :size="16"
          :stroke-width="1.75"
          aria-hidden="true"
        />
        <span>Photo</span>
      </div>

      <div
        v-else
        class="relative min-w-full max-w-full max-h-[360px] overflow-hidden bg-sidebar/70"
        :style="frameBoxStyle"
      >
        <button
          v-if="previewUrl"
          type="button"
          :aria-label="`Open ${media.is_gif ? 'GIF' : 'photo'} ${displayFilename}`"
          class="block h-full w-full overflow-hidden p-0 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring"
          @click="emit('open-lightbox', item)"
        >
          <img
            :src="previewUrl"
            :alt="item.body || displayFilename"
            :width="media.width"
            :height="media.height"
            class="block h-full w-full object-cover"
            @error="previewError = true"
          />
        </button>

        <div
          v-else-if="previewLoading"
          role="status"
          class="flex h-full w-full items-center justify-center text-[0.75rem] text-muted-foreground"
        >
          Loading photo…
        </div>

        <button
          v-else-if="previewError"
          type="button"
          class="flex h-full w-full flex-col items-center justify-center gap-1.5 text-[0.75rem] text-muted-foreground hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring"
          @click="loadPreview"
        >
          <HugeiconsIcon
            :icon="RefreshIcon"
            :size="16"
            :stroke-width="1.75"
            aria-hidden="true"
          />
          <span>Failed to load. Retry</span>
        </button>

        <div v-else class="h-full w-full" aria-hidden="true" />

        <span
          v-if="media.is_gif"
          class="pointer-events-none absolute left-2 top-2 rounded-full bg-black/65 px-2 py-0.5 text-[0.6875rem] font-semibold leading-none text-white"
        >
          GIF
        </span>
      </div>
    </template>

    <template v-else-if="item.kind === 'video'">
      <div
        v-if="!media"
        class="flex items-center gap-2.5 px-2.5 py-1.5 text-[0.875rem]"
      >
        <HugeiconsIcon
          :icon="PlayIcon"
          :size="16"
          :stroke-width="1.75"
          aria-hidden="true"
        />
        <span>Video</span>
      </div>

      <div
        v-else
        class="group/video relative min-w-full max-w-full max-h-[360px] overflow-hidden bg-black"
        :style="frameBoxStyle"
      >
        <video
          v-if="fullUrl && media.is_gif"
          :src="fullUrl"
          :width="media.width"
          :height="media.height"
          :autoplay="!reducedMotion"
          :controls="reducedMotion"
          loop
          muted
          playsinline
          class="h-full w-full object-cover"
          @error="fullError = true"
        />

        <video
          v-else-if="fullUrl"
          :src="fullUrl"
          :poster="previewUrl ?? undefined"
          :width="media.width"
          :height="media.height"
          controls
          autoplay
          playsinline
          preload="auto"
          class="h-full w-full object-contain bg-black"
          @error="fullError = true"
        />

        <template v-else>
          <img
            v-if="previewUrl"
            :src="previewUrl"
            alt=""
            :width="media.width"
            :height="media.height"
            class="h-full w-full object-cover opacity-85"
          />
          <button
            type="button"
            :disabled="fullLoading"
            :aria-label="fullLoading ? 'Loading video' : `Play ${media.is_gif ? 'GIF' : 'video'} ${displayFilename}`"
            class="absolute inset-0 flex flex-col items-center justify-center gap-2 bg-black/30 text-white transition-colors duration-150 hover:bg-black/40 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring"
            @click="loadFullMedia"
          >
            <span
              class="inline-flex h-12 w-12 items-center justify-center rounded-full bg-black/75 text-white"
            >
              <HugeiconsIcon
                :icon="fullError ? RefreshIcon : PlayIcon"
                :size="20"
                :stroke-width="2"
                aria-hidden="true"
              />
            </span>
            <span
              v-if="fullLoading"
              role="status"
              class="rounded-full bg-black/75 px-2.5 py-0.5 text-[0.75rem] font-medium"
            >
              Loading video…
            </span>
            <span
              v-else-if="fullError"
              class="rounded-full bg-black/75 px-2.5 py-0.5 text-[0.75rem] font-medium"
            >
              {{ oversizeBytes ? oversizeLabel : "Failed to load. Tap to retry" }}
            </span>
          </button>
        </template>

        <button
          v-if="media?.source && !hasNativeVideoControls"
          type="button"
          :disabled="downloading"
          :aria-label="`Download ${displayFilename}`"
          :title="downloading ? 'Saving video' : 'Download video'"
          class="absolute right-2 top-2 z-10 inline-flex h-8 w-8 items-center justify-center rounded-full bg-black/65 text-white transition-[color,background-color,opacity] duration-150 hover:bg-black/80 disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white md:opacity-0 md:group-hover/video:opacity-100 md:focus-visible:opacity-100"
          @click.stop="handleFileDownload"
        >
          <HugeiconsIcon
            :icon="downloading || downloadError ? RefreshIcon : Download01Icon"
            :size="15"
            :stroke-width="1.75"
            :class="downloading ? 'motion-safe:animate-spin' : undefined"
            aria-hidden="true"
          />
        </button>

        <span
          v-if="videoBadgeLine && !hasNativeVideoControls"
          class="pointer-events-none absolute bottom-2 left-2 max-w-[calc(100%-5.25rem)] truncate rounded-full bg-black/65 px-2 py-1 text-[0.6875rem] font-medium leading-none text-white tabular-nums"
        >
          {{ videoBadgeLine }}
        </span>
      </div>
    </template>

    <template v-else-if="item.kind === 'audio'">
      <div class="flex w-[min(264px,64vw)] sm:w-[280px] max-w-full items-center gap-2.5 py-0.5">
        <audio
          v-if="fullUrl"
          ref="audioEl"
          :src="fullUrl"
          preload="auto"
          class="hidden"
          @loadedmetadata="onAudioLoadedMetadata"
          @timeupdate="onAudioTimeUpdate"
          @play="audioPlaying = true"
          @pause="audioPlaying = false"
          @ended="onAudioEnded"
          @error="fullError = true; audioPlaying = false; pendingAudioPlay = false"
        />

        <button
          type="button"
          :disabled="!media?.source || fullLoading"
          :aria-label="
            fullLoading
              ? 'Loading audio'
              : audioPlaying
                ? `Pause ${isVoiceMessage ? 'voice note' : displayFilename}`
                : `Play ${isVoiceMessage ? 'voice note' : displayFilename}`
          "
          class="relative inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full transition-colors duration-150 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:opacity-60"
          :class="
            item.is_own
              ? 'bg-primary-foreground/22 text-primary-foreground hover:bg-primary-foreground/32 active:bg-primary-foreground/38'
              : 'bg-background text-foreground hover:bg-row-hover border border-border/80'
          "
          @click="toggleAudioPlayback"
        >
          <HugeiconsIcon
            :icon="
              fullLoading
                ? RefreshIcon
                : fullError
                  ? RefreshIcon
                  : audioPlaying
                    ? PauseIcon
                    : media?.source
                      ? PlayIcon
                      : Mic01Icon
            "
            :size="16"
            :stroke-width="2"
            :class="fullLoading ? 'motion-safe:animate-spin' : undefined"
            aria-hidden="true"
          />
        </button>

        <div class="min-w-0 flex-1 flex flex-col gap-1.5">
          <span
            v-if="!isVoiceMessage"
            class="truncate text-[0.8125rem] font-medium leading-tight"
          >
            {{ displayFilename }}
          </span>

          <div
            v-if="isVoiceMessage"
            role="slider"
            tabindex="0"
            aria-label="Voice note position"
            :aria-valuemin="0"
            :aria-valuemax="Math.round(effectiveAudioDurationSec)"
            :aria-valuenow="Math.round(audioCurrentSec)"
            class="flex h-6 w-full cursor-pointer items-center gap-[2px] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring rounded"
            @click="onTrackClick"
            @keydown="onTrackKeydown"
          >
            <span
              v-for="(bar, idx) in voiceBars"
              :key="idx"
              class="flex-1 rounded-full transition-colors duration-100"
              :style="{ height: `${bar}%` }"
              :class="
                idx / voiceBars.length <= audioProgress && (audioPlaying || audioCurrentSec > 0)
                  ? item.is_own
                    ? 'bg-primary-foreground'
                    : 'bg-primary'
                  : item.is_own
                    ? 'bg-primary-foreground/38'
                    : 'bg-foreground/26'
              "
            />
          </div>

          <div
            v-else
            role="slider"
            tabindex="0"
            aria-label="Audio position"
            :aria-valuemin="0"
            :aria-valuemax="Math.round(effectiveAudioDurationSec)"
            :aria-valuenow="Math.round(audioCurrentSec)"
            class="relative flex h-4 w-full cursor-pointer items-center focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring rounded"
            @click="onTrackClick"
            @keydown="onTrackKeydown"
          >
            <span
              class="h-1 w-full overflow-hidden rounded-full"
              :class="item.is_own ? 'bg-primary-foreground/30' : 'bg-foreground/18'"
            >
              <span
                class="block h-full rounded-full"
                :style="{ width: `${Math.round(audioProgress * 100)}%` }"
                :class="item.is_own ? 'bg-primary-foreground' : 'bg-primary'"
              />
            </span>
          </div>

          <div class="flex items-center justify-between gap-2 text-[0.6875rem] leading-none tabular-nums">
            <span
              class="truncate"
              :class="item.is_own ? 'text-bubble-out-meta' : 'text-muted-foreground'"
            >
              {{
                fullLoading
                  ? "Loading…"
                  : fullError
                    ? "Failed to load. Tap to retry"
                    : isVoiceMessage
                      ? audioTimeLabel
                      : audioPlaying || audioCurrentSec > 0
                        ? audioTimeLabel
                        : audioMetaLine || "Audio"
              }}
            </span>
            <button
              v-if="fullUrl"
              type="button"
              :aria-label="`Playback speed ${audioRate}x`"
              class="shrink-0 rounded-full px-1.5 py-0.5 text-[0.6875rem] font-semibold leading-none transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
              :class="
                item.is_own
                  ? 'bg-primary-foreground/18 text-primary-foreground hover:bg-primary-foreground/28'
                  : 'bg-background/80 text-foreground hover:bg-row-hover'
              "
              @click="cycleAudioRate"
            >
              {{ audioRate }}x
            </button>
          </div>
        </div>

        <button
          v-if="media?.source"
          type="button"
          :disabled="downloading"
          :aria-label="`Download ${isVoiceMessage ? 'voice note' : displayFilename}`"
          :title="downloading ? 'Saving audio' : downloadError ? 'Retry download' : 'Download'"
          class="relative inline-flex h-8 w-8 md:h-7 md:w-7 shrink-0 items-center justify-center rounded-full transition-colors duration-150 before:content-[''] before:absolute before:-inset-1 md:before:hidden disabled:opacity-60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          :class="
            item.is_own
              ? 'bg-primary-foreground/18 text-primary-foreground hover:bg-primary-foreground/28'
              : 'bg-background text-foreground hover:bg-row-hover border border-border/80'
          "
          @click="handleFileDownload"
        >
          <HugeiconsIcon
            :icon="downloading || downloadError ? RefreshIcon : Download01Icon"
            :size="14"
            :stroke-width="1.75"
            :class="downloading ? 'motion-safe:animate-spin' : undefined"
            aria-hidden="true"
          />
        </button>
      </div>
    </template>

    <template v-else-if="item.kind === 'file'">
      <div class="flex items-center gap-2.5 min-w-[200px] max-w-[300px]">
        <span
          class="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px]"
          :class="
            item.is_own
              ? 'bg-primary-foreground/15 text-primary-foreground'
              : 'bg-background text-foreground'
          "
        >
          <HugeiconsIcon
            :icon="File01Icon"
            :size="18"
            :stroke-width="1.75"
            aria-hidden="true"
          />
        </span>
        <div class="min-w-0 flex-1 flex flex-col gap-0.5">
          <span class="truncate text-[0.875rem] font-medium leading-tight">
            {{ displayFilename }}
          </span>
          <span
            class="truncate text-[0.75rem] leading-tight tabular-nums"
            :class="item.is_own ? 'text-bubble-out-meta' : 'text-muted-foreground'"
          >
            {{
              downloading
                ? "Downloading…"
                : downloadError
                  ? oversizeBytes
                    ? oversizeLabel
                    : "Download failed"
                  : fileMetaLine
            }}
          </span>
        </div>
        <button
          v-if="media?.source"
          type="button"
          :disabled="downloading"
          :aria-label="`Download ${displayFilename}`"
          class="relative inline-flex h-9 w-9 md:h-8 md:w-8 shrink-0 items-center justify-center rounded-full transition-colors duration-150 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          :class="
            item.is_own
              ? 'bg-primary-foreground/20 text-primary-foreground hover:bg-primary-foreground/30'
              : 'bg-background text-foreground hover:bg-row-hover'
          "
          @click="handleFileDownload"
        >
          <HugeiconsIcon
            :icon="downloadError ? RefreshIcon : Download01Icon"
            :size="16"
            :stroke-width="1.75"
            aria-hidden="true"
          />
        </button>
      </div>
    </template>

    <div v-else class="flex items-center gap-2 min-w-0 text-[0.875rem]">
      <HugeiconsIcon
        :icon="AlertCircleIcon"
        :size="16"
        :stroke-width="1.75"
        class="shrink-0"
        aria-hidden="true"
      />
      <span class="[overflow-wrap:anywhere]">
        {{ item.body || "Unsupported message" }}
      </span>
    </div>
  </div>
</template>
