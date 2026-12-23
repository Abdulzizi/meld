<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from "reka-ui";
import { HugeiconsIcon } from "@hugeicons/vue";
import ArrowLeft01Icon from "@hugeicons/core-free-icons/ArrowLeft01Icon";
import ArrowRight01Icon from "@hugeicons/core-free-icons/ArrowRight01Icon";
import Cancel01Icon from "@hugeicons/core-free-icons/Cancel01Icon";
import Copy01Icon from "@hugeicons/core-free-icons/Copy01Icon";
import Download01Icon from "@hugeicons/core-free-icons/Download01Icon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import type { TimelineItem } from "@/lib/ipc";
import {
  copyImageToClipboard,
  downloadMediaFile,
  formatFileSize,
  loadMediaUrl,
  mediaTooLargeBytes,
} from "@/lib/media";
import { showToast } from "@/lib/toast";

const GENERIC_IMAGE_NAME = /^(image|photo|img|picture|media)\.[a-z0-9]{2,5}$/i;

const props = defineProps<{
  item: TimelineItem | null;
  gallery?: TimelineItem[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "select", item: TimelineItem): void;
}>();

function mediaErrorMessage(err: unknown, fallback: string): string {
  const bytes = mediaTooLargeBytes(err);
  if (bytes) {
    return `Too large to preview (${formatFileSize(bytes)})`;
  }
  if (typeof err === "string" && err.trim()) {
    return err;
  }
  return err instanceof Error && err.message ? err.message : fallback;
}

const fullUrl = ref<string | null>(null);
const loading = ref(false);
const error = ref<string | null>(null);
const downloading = ref(false);
const copying = ref(false);
const zoomed = ref(false);
const panX = ref(0);
const panY = ref(0);
const dragging = ref(false);

let dragMoved = false;
let dragStartX = 0;
let dragStartY = 0;
let panStartX = 0;
let panStartY = 0;
let skipNextClick = false;
let loadToken = 0;

function resetZoom(): void {
  zoomed.value = false;
  panX.value = 0;
  panY.value = 0;
  dragging.value = false;
}

function onImagePointerDown(event: PointerEvent): void {
  if (!zoomed.value) {
    return;
  }
  dragging.value = true;
  dragMoved = false;
  dragStartX = event.clientX;
  dragStartY = event.clientY;
  panStartX = panX.value;
  panStartY = panY.value;
  (event.currentTarget as HTMLElement | null)?.setPointerCapture?.(
    event.pointerId,
  );
}

function onImagePointerMove(event: PointerEvent): void {
  if (!dragging.value) {
    return;
  }
  const dx = event.clientX - dragStartX;
  const dy = event.clientY - dragStartY;
  if (Math.abs(dx) > 4 || Math.abs(dy) > 4) {
    dragMoved = true;
  }
  panX.value = Math.max(-400, Math.min(400, panStartX + dx));
  panY.value = Math.max(-400, Math.min(400, panStartY + dy));
}

function onImagePointerUp(): void {
  if (!dragging.value) {
    return;
  }
  dragging.value = false;
  if (!dragMoved) {
    resetZoom();
    skipNextClick = true;
  }
}

function onImagePointerCancel(): void {
  dragging.value = false;
}

function onImageClick(): void {
  if (skipNextClick) {
    skipNextClick = false;
    return;
  }
  if (!zoomed.value) {
    zoomed.value = true;
    panX.value = 0;
    panY.value = 0;
  }
}

const galleryIndex = computed(() => {
  if (!props.item || !props.gallery || props.gallery.length <= 1) {
    return -1;
  }
  return props.gallery.findIndex((entry) => entry.event_id === props.item?.event_id);
});

const hasPrev = computed(() => galleryIndex.value > 0);
const hasNext = computed(
  () =>
    galleryIndex.value >= 0 &&
    props.gallery !== undefined &&
    galleryIndex.value < props.gallery.length - 1,
);

function stepGallery(delta: -1 | 1): void {
  if (!props.gallery || galleryIndex.value < 0) {
    return;
  }
  const next = props.gallery[galleryIndex.value + delta];
  if (next) {
    resetZoom();
    emit("select", next);
  }
}

function onLightboxKeydown(event: KeyboardEvent): void {
  if (!props.item) {
    return;
  }
  if (
    (event.metaKey || event.ctrlKey) &&
    !event.shiftKey &&
    event.key.toLowerCase() === "c"
  ) {
    const selection = window.getSelection()?.toString() ?? "";
    if (!selection) {
      event.preventDefault();
      void handleCopyImage();
    }
    return;
  }
  if (event.key === "ArrowLeft" && hasPrev.value) {
    event.preventDefault();
    stepGallery(-1);
  } else if (event.key === "ArrowRight" && hasNext.value) {
    event.preventDefault();
    stepGallery(1);
  }
}

onMounted(() => {
  window.addEventListener("keydown", onLightboxKeydown);
});

onUnmounted(() => {
  window.removeEventListener("keydown", onLightboxKeydown);
});

const downloadFilename = computed(
  () => props.item?.media?.filename?.trim() || "image.jpg",
);

const visibleFilename = computed(() => {
  const raw = props.item?.media?.filename?.trim() ?? "";
  if (!raw || GENERIC_IMAGE_NAME.test(raw)) {
    return "";
  }
  return raw;
});

const details = computed(() => {
  const media = props.item?.media;
  if (!media) {
    return "";
  }
  const parts: string[] = [];
  if (visibleFilename.value) {
    parts.push(visibleFilename.value);
  }
  if (media.width && media.height) {
    parts.push(`${media.width} x ${media.height}`);
  }
  const size = formatFileSize(media.size);
  if (size) {
    parts.push(size);
  }
  return parts.join(" · ");
});

const caption = computed(() => props.item?.body?.trim() ?? "");

function loadFull(): void {
  const media = props.item?.media;
  loadToken += 1;
  const token = loadToken;
  fullUrl.value = null;
  error.value = null;

  if (!media?.source) {
    loading.value = false;
    return;
  }

  loading.value = true;
  void loadMediaUrl(media.source, media.mime, { mode: "file" })
    .then((url) => {
      if (token === loadToken) {
        fullUrl.value = url;
      }
    })
    .catch((err) => {
      if (token === loadToken) {
        error.value = mediaErrorMessage(err, "Could not load full photo.");
      }
    })
    .finally(() => {
      if (token === loadToken) {
        loading.value = false;
      }
    });
}

async function handleDownload(): Promise<void> {
  const media = props.item?.media;
  if (!media?.source || downloading.value) {
    return;
  }
  downloading.value = true;
  try {
    await downloadMediaFile(media.source, downloadFilename.value, media.mime);
  } catch (err) {
    error.value = mediaErrorMessage(err, "Could not download photo.");
  } finally {
    downloading.value = false;
  }
}

async function handleCopyImage(): Promise<void> {
  const media = props.item?.media;
  if (!media?.source || copying.value) {
    return;
  }
  copying.value = true;
  try {
    await copyImageToClipboard(media.source, media.mime);
    showToast("Image copied");
  } catch (err) {
    error.value = mediaErrorMessage(err, "Could not copy image.");
  } finally {
    copying.value = false;
  }
}

watch(
  () => props.item?.event_id,
  () => {
    resetZoom();
    if (props.item) {
      loadFull();
    } else {
      loadToken += 1;
      fullUrl.value = null;
      loading.value = false;
      error.value = null;
    }
  },
  { immediate: true },
);
</script>

<template>
  <DialogRoot
    :open="Boolean(item)"
    @update:open="(open) => { if (!open) emit('close'); }"
  >
    <DialogPortal>
      <DialogOverlay
        class="fixed inset-0 z-50 bg-black/90 motion-safe:data-[state=open]:animate-in motion-safe:data-[state=closed]:animate-out motion-safe:data-[state=closed]:fade-out-0 motion-safe:data-[state=open]:fade-in-0 duration-150"
      />
      <DialogContent
        class="fixed inset-0 z-50 flex flex-col justify-between outline-none pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] pr-[env(safe-area-inset-right)] motion-safe:data-[state=open]:animate-in motion-safe:data-[state=closed]:animate-out motion-safe:data-[state=closed]:fade-out-0 motion-safe:data-[state=open]:fade-in-0 motion-safe:data-[state=open]:zoom-in-95 motion-safe:data-[state=closed]:zoom-out-95 duration-180"
        @click.self="emit('close')"
        @escape-key-down="(event) => { if (zoomed) { event.preventDefault(); resetZoom(); } }"
      >
        <DialogTitle class="sr-only">
          {{ visibleFilename || "Photo preview" }}
        </DialogTitle>
        <DialogDescription class="sr-only">
          {{ details || "Full resolution photo preview" }}
        </DialogDescription>

        <div
          class="flex h-14 shrink-0 items-center justify-between gap-3 px-4"
          @click.self="emit('close')"
        >
          <div class="flex min-w-0 items-center gap-2">
            <span
              v-if="gallery && gallery.length > 1 && galleryIndex >= 0"
              class="shrink-0 rounded-full bg-white/14 px-2 py-0.5 text-[0.75rem] font-medium leading-none text-white/90 tabular-nums select-none"
            >
              {{ galleryIndex + 1 }} / {{ gallery.length }}
            </span>
            <span
              v-if="details"
              class="min-w-0 truncate text-[0.8125rem] text-white/80 tabular-nums select-none"
            >
              {{ details }}
            </span>
          </div>

          <div class="flex shrink-0 items-center gap-2">
            <button
              type="button"
              :disabled="copying || !item?.media?.source"
              aria-label="Copy image"
              title="Copy image"
              class="inline-flex h-11 w-11 md:h-9 md:w-9 items-center justify-center rounded-full bg-white/14 text-white transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-white/24 active:bg-white/30 disabled:opacity-45 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              @click="handleCopyImage"
            >
              <HugeiconsIcon
                :icon="Copy01Icon"
                :size="18"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>
            <button
              type="button"
              :disabled="downloading || !item?.media?.source"
              :aria-label="downloading ? 'Saving photo' : 'Download photo'"
              :title="downloading ? 'Saving photo' : 'Download photo'"
              class="inline-flex h-11 w-11 md:h-9 md:w-9 items-center justify-center rounded-full bg-white/14 text-white transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-white/24 active:bg-white/30 disabled:opacity-45 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              @click="handleDownload"
            >
              <HugeiconsIcon
                :icon="Download01Icon"
                :size="18"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>
            <DialogClose
              aria-label="Close photo preview"
              title="Close"
              class="inline-flex h-11 w-11 md:h-9 md:w-9 items-center justify-center rounded-full bg-white/14 text-white transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-white/24 active:bg-white/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
            >
              <HugeiconsIcon
                :icon="Cancel01Icon"
                :size="18"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </DialogClose>
          </div>
        </div>

        <div
          class="relative flex flex-1 min-h-0 items-center justify-center px-4 py-2 sm:px-8"
          @click.self="emit('close')"
        >
          <button
            v-if="hasPrev"
            type="button"
            aria-label="Previous photo"
            class="absolute left-3 sm:left-5 z-10 inline-flex h-11 w-11 items-center justify-center rounded-full bg-white/14 text-white transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-white/24 active:bg-white/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
            @click.stop="stepGallery(-1)"
          >
            <HugeiconsIcon
              :icon="ArrowLeft01Icon"
              :size="20"
              :stroke-width="1.85"
              aria-hidden="true"
            />
          </button>

          <button
            v-if="hasNext"
            type="button"
            aria-label="Next photo"
            class="absolute right-3 sm:right-5 z-10 inline-flex h-11 w-11 items-center justify-center rounded-full bg-white/14 text-white transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-95 hover:bg-white/24 active:bg-white/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
            @click.stop="stepGallery(1)"
          >
            <HugeiconsIcon
              :icon="ArrowRight01Icon"
              :size="20"
              :stroke-width="1.85"
              aria-hidden="true"
            />
          </button>

          <p
            v-if="loading"
            role="status"
            class="text-[0.875rem] text-white/80"
          >
            Loading photo…
          </p>

          <div
            v-else-if="error"
            role="alert"
            class="flex flex-col items-center gap-3 rounded-[14px] bg-white/10 px-6 py-5 text-center text-white"
          >
            <p class="max-w-[320px] text-[0.8125rem] [overflow-wrap:anywhere]">
              {{ error }}
            </p>
            <button
              type="button"
              class="inline-flex h-9 items-center gap-1.5 rounded-full bg-white/18 px-3.5 text-[0.8125rem] font-medium text-white transition-[color,background-color,transform] duration-150 motion-safe:active:scale-95 hover:bg-white/28 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              @click="loadFull"
            >
              <HugeiconsIcon
                :icon="RefreshIcon"
                :size="15"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <span>Retry</span>
            </button>
          </div>

          <img
            v-else-if="fullUrl"
            :src="fullUrl"
            :alt="caption || visibleFilename || 'Photo'"
            :width="item?.media?.width"
            :height="item?.media?.height"
            decoding="async"
            draggable="false"
            class="block max-h-full max-w-full w-auto h-auto rounded-[10px] object-contain shadow-media select-none"
            :class="[
              zoomed
                ? 'cursor-grab active:cursor-grabbing'
                : 'scale-100 cursor-zoom-in',
              dragging
                ? 'transition-none'
                : 'transition-transform duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
            ]"
            :style="
              zoomed
                ? {
                    transform: `translate3d(${panX}px, ${panY}px, 0) scale(1.75)`,
                  }
                : undefined
            "
            @click.stop="onImageClick"
            @pointerdown="onImagePointerDown"
            @pointermove="onImagePointerMove"
            @pointerup="onImagePointerUp"
            @pointercancel="onImagePointerCancel"
          />
        </div>

        <div
          class="flex min-h-10 shrink-0 items-center justify-center px-6 pb-4 pt-1"
          @click.self="emit('close')"
        >
          <p
            v-if="caption"
            class="max-w-[600px] text-center text-[0.875rem] leading-[1.45] text-white whitespace-pre-wrap [overflow-wrap:anywhere]"
          >
            {{ caption }}
          </p>
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
