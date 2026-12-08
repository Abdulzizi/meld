<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import Download01Icon from "@hugeicons/core-free-icons/Download01Icon";
import RefreshIcon from "@hugeicons/core-free-icons/RefreshIcon";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { TimelineItem } from "@/lib/ipc";
import {
  downloadMediaFile,
  formatFileSize,
  loadMediaUrl,
} from "@/lib/media";

const props = defineProps<{
  item: TimelineItem | null;
}>();

const emit = defineEmits<{
  (e: "close"): void;
}>();

const fullUrl = ref<string | null>(null);
const loading = ref(false);
const error = ref<string | null>(null);
const downloading = ref(false);

let loadToken = 0;

const filename = computed(
  () => props.item?.media?.filename?.trim() || "image",
);

const details = computed(() => {
  const media = props.item?.media;
  if (!media) {
    return "";
  }
  const parts: string[] = [];
  if (media.width && media.height) {
    parts.push(`${media.width} x ${media.height}`);
  }
  const size = formatFileSize(media.size);
  if (size) {
    parts.push(size);
  }
  return parts.join(" · ");
});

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
        error.value =
          err instanceof Error ? err.message : "Could not load full photo.";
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
    await downloadMediaFile(media.source, filename.value, media.mime);
  } catch (err) {
    error.value =
      err instanceof Error ? err.message : "Could not download file.";
  } finally {
    downloading.value = false;
  }
}

watch(
  () => props.item?.event_id,
  () => {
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
  <Dialog
    :open="Boolean(item)"
    @update:open="(open) => { if (!open) emit('close'); }"
  >
    <DialogContent
      class="w-[calc(100%-1.5rem)] max-w-[920px] max-h-[calc(100dvh-2rem-env(safe-area-inset-top)-env(safe-area-inset-bottom))] gap-3 p-4 sm:p-5"
    >
      <DialogHeader class="pr-10">
        <div class="flex items-center justify-between gap-3">
          <div class="min-w-0 flex-1">
            <DialogTitle class="text-[0.9375rem] font-semibold truncate">
              {{ filename }}
            </DialogTitle>
            <DialogDescription
              v-if="details"
              class="text-[0.75rem] text-muted-foreground tabular-nums"
            >
              {{ details }}
            </DialogDescription>
            <DialogDescription v-else class="sr-only">
              Full resolution photo preview
            </DialogDescription>
          </div>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            :disabled="downloading || !item?.media?.source"
            @click="handleDownload"
          >
            <HugeiconsIcon
              :icon="Download01Icon"
              :size="15"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>{{ downloading ? "Saving..." : "Download" }}</span>
          </Button>
        </div>
      </DialogHeader>

      <div
        class="flex min-h-[220px] max-h-[70dvh] w-full items-center justify-center overflow-hidden rounded-[12px] border border-border bg-sidebar"
      >
        <p
          v-if="loading"
          role="status"
          class="text-[0.8125rem] text-muted-foreground"
        >
          Loading full photo...
        </p>

        <div
          v-else-if="error"
          role="alert"
          class="flex flex-col items-center gap-2.5 p-6 text-center"
        >
          <p class="text-[0.8125rem] text-destructive [overflow-wrap:anywhere]">
            {{ error }}
          </p>
          <Button type="button" variant="outline" size="sm" @click="loadFull">
            <HugeiconsIcon
              :icon="RefreshIcon"
              :size="15"
              :stroke-width="1.75"
              aria-hidden="true"
            />
            <span>Retry</span>
          </Button>
        </div>

        <img
          v-else-if="fullUrl"
          :src="fullUrl"
          :alt="item?.body || filename"
          :width="item?.media?.width"
          :height="item?.media?.height"
          class="max-h-[70dvh] w-auto max-w-full object-contain"
        />
      </div>

      <p
        v-if="item?.body && item.body.trim().length > 0"
        class="text-[0.875rem] leading-[1.42] text-foreground whitespace-pre-wrap [overflow-wrap:anywhere]"
      >
        {{ item.body }}
      </p>
    </DialogContent>
  </Dialog>
</template>
