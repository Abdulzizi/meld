<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import Download01Icon from "@hugeicons/core-free-icons/Download01Icon";
import File01Icon from "@hugeicons/core-free-icons/File01Icon";
import Image01Icon from "@hugeicons/core-free-icons/Image01Icon";
import Mic01Icon from "@hugeicons/core-free-icons/Mic01Icon";
import PlayIcon from "@hugeicons/core-free-icons/PlayIcon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import type { TimelineItem } from "@/lib/ipc";
import {
  downloadMediaFile,
  formatDuration,
  formatFileSize,
  getCachedMediaUrl,
  loadMediaUrl,
  shortMimeLabel,
} from "@/lib/media";

const GIF_AUTOLOAD_MAX_BYTES = 8 * 1024 * 1024;
const PHOTO_THUMB_OPTS = {
  mode: "thumbnail" as const,
  width: 640,
  height: 640,
  crop: false,
};

const props = defineProps<{
  item: TimelineItem;
}>();

const emit = defineEmits<{
  (e: "open-lightbox", item: TimelineItem): void;
  (e: "video-controls", active: boolean): void;
}>();

const rootEl = ref<HTMLElement | null>(null);
const videoStickerEl = ref<HTMLVideoElement | null>(null);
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

let observer: IntersectionObserver | null = null;
let tokenCounter = 0;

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
    const opts = shouldAnimateImage.value
      ? { mode: "file" as const }
      : PHOTO_THUMB_OPTS;
    const cached = getCachedMediaUrl(att.source, opts);
    if (cached) {
      previewUrl.value = cached;
      return;
    }
    if (!isVisible.value) {
      return;
    }
    previewLoading.value = true;
    void loadMediaUrl(att.source, att.mime || "image/jpeg", opts)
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
  const expectedSource = att.source;
  void loadMediaUrl(att.source, att.mime, { mode: "file" })
    .then((url) => {
      if (media.value?.source === expectedSource) {
        fullUrl.value = url;
      }
    })
    .catch(() => {
      if (media.value?.source === expectedSource) {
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
  try {
    await downloadMediaFile(att.source, displayFilename.value, att.mime);
  } catch {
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
          Loading sticker...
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
          Loading photo...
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
        class="relative min-w-full max-w-full max-h-[360px] overflow-hidden bg-black"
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
              Loading video...
            </span>
            <span
              v-else-if="fullError"
              class="rounded-full bg-black/75 px-2.5 py-0.5 text-[0.75rem] font-medium"
            >
              Failed to load. Tap to retry
            </span>
          </button>
        </template>

        <span
          v-if="videoBadgeLine && !hasNativeVideoControls"
          class="pointer-events-none absolute bottom-2 left-2 max-w-[calc(100%-5.25rem)] truncate rounded-full bg-black/65 px-2 py-1 text-[0.6875rem] font-medium leading-none text-white tabular-nums"
        >
          {{ videoBadgeLine }}
        </span>
      </div>
    </template>

    <template v-else-if="item.kind === 'audio'">
      <div class="w-[min(250px,62vw)] sm:w-[276px] max-w-full">
        <audio
          v-if="fullUrl"
          :src="fullUrl"
          controls
          autoplay
          preload="auto"
          class="h-9 w-full"
        />
        <div v-else class="flex items-center gap-2.5 min-w-0">
          <button
            type="button"
            :disabled="!media?.source || fullLoading"
            :aria-label="fullLoading ? 'Loading audio' : `Play ${displayFilename}`"
            class="relative inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full transition-colors duration-150 before:content-[''] before:absolute before:-inset-1 md:before:hidden focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            :class="
              item.is_own
                ? 'bg-primary-foreground/20 text-primary-foreground hover:bg-primary-foreground/30'
                : 'bg-background text-foreground hover:bg-row-hover'
            "
            @click="loadFullMedia"
          >
            <HugeiconsIcon
              :icon="fullError ? RefreshIcon : media?.source ? PlayIcon : Mic01Icon"
              :size="16"
              :stroke-width="2"
              aria-hidden="true"
            />
          </button>
          <div class="min-w-0 flex-1 flex flex-col gap-0.5">
            <span class="truncate text-[0.875rem] font-medium leading-tight">
              {{ fullLoading ? "Loading audio..." : displayFilename }}
            </span>
            <span
              class="truncate text-[0.75rem] leading-tight tabular-nums"
              :class="item.is_own ? 'text-bubble-out-meta' : 'text-muted-foreground'"
            >
              {{ fullError ? "Failed to load. Tap to retry" : audioMetaLine || "Audio" }}
            </span>
          </div>
        </div>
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
                ? "Downloading..."
                : downloadError
                  ? "Download failed"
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
