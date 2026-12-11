<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import UserGroupIcon from "@hugeicons/core-free-icons/UserGroupIcon";
import UserIcon from "@hugeicons/core-free-icons/UserIcon";
import {
  avatarInitials,
  avatarToneIndex,
  isRenderableImageUrl,
  networkIcon,
} from "@/lib/format";
import type { Network } from "@/lib/ipc";
import { getCachedMediaUrl, loadMediaUrl } from "@/lib/media";

const AVATAR_THUMB_OPTS = {
  mode: "thumbnail" as const,
  width: 96,
  height: 96,
  crop: true,
};

const props = withDefaults(
  defineProps<{
    name: string;
    roomId: string;
    network: Network;
    avatarUrl?: string;
    isDm?: boolean;
    size?: "sm" | "md";
    cutout?: "sidebar" | "canvas";
  }>(),
  {
    isDm: true,
    size: "md",
    cutout: "sidebar",
  },
);

const rootEl = ref<HTMLElement | null>(null);
const resolvedUrl = ref<string | null>(null);
const imgLoaded = ref(false);
const imgFailed = ref(false);
const isVisible = ref(false);

let observer: IntersectionObserver | null = null;
let loadToken = 0;

function setResolvedUrl(url: string | null): void {
  if (url !== resolvedUrl.value) {
    imgLoaded.value = false;
    resolvedUrl.value = url;
  }
}

function syncAvatar(): void {
  const raw = props.avatarUrl?.trim();
  imgFailed.value = false;
  loadToken += 1;
  const currentToken = loadToken;

  if (!raw) {
    setResolvedUrl(null);
    return;
  }
  if (isRenderableImageUrl(raw)) {
    setResolvedUrl(raw);
    return;
  }
  if (!raw.startsWith("meld-media://")) {
    setResolvedUrl(null);
    return;
  }

  const cached = getCachedMediaUrl(raw, AVATAR_THUMB_OPTS);
  if (cached) {
    setResolvedUrl(cached);
    return;
  }

  setResolvedUrl(null);
  if (!isVisible.value) {
    return;
  }

  void loadMediaUrl(raw, "image/webp", AVATAR_THUMB_OPTS)
    .then((url) => {
      if (currentToken === loadToken) {
        setResolvedUrl(url);
      }
    })
    .catch(() => {
      if (currentToken === loadToken) {
        imgFailed.value = true;
      }
    });
}

onMounted(() => {
  const el = rootEl.value;
  if (!el || typeof IntersectionObserver === "undefined") {
    isVisible.value = true;
    syncAvatar();
    return;
  }
  observer = new IntersectionObserver(
    (entries) => {
      if (entries.some((entry) => entry.isIntersecting)) {
        isVisible.value = true;
        observer?.disconnect();
        observer = null;
        syncAvatar();
      }
    },
    { rootMargin: "160px" },
  );
  observer.observe(el);
  syncAvatar();
});

onUnmounted(() => {
  observer?.disconnect();
  observer = null;
  loadToken += 1;
});

watch(
  () => props.avatarUrl,
  () => {
    syncAvatar();
  },
);

const px = computed(() => (props.size === "sm" ? 36 : 40));
const showImage = computed(() => Boolean(resolvedUrl.value) && !imgFailed.value);
const tone = computed(() => avatarToneIndex(props.roomId || props.name));
const initials = computed(() => avatarInitials(props.name));
const badgeIcon = computed(() => networkIcon(props.network));
const fallbackIcon = computed(() => (props.isDm ? UserIcon : UserGroupIcon));
const fallbackStyle = computed(() => ({
  backgroundColor: `var(--avatar-${tone.value}-bg)`,
  color: `var(--avatar-${tone.value}-fg)`,
}));
</script>

<template>
  <span
    ref="rootEl"
    class="relative inline-flex shrink-0 items-center justify-center rounded-full"
    :class="
      props.size === 'sm'
        ? 'h-9 w-9 text-[0.75rem]'
        : 'h-10 w-10 text-[0.8125rem]'
    "
  >
    <img
      v-if="showImage && resolvedUrl"
      :src="resolvedUrl"
      alt=""
      :width="px"
      :height="px"
      decoding="async"
      class="h-full w-full rounded-full object-cover transition-opacity duration-150"
      :class="imgLoaded ? 'opacity-100' : 'opacity-0'"
      @load="imgLoaded = true"
      @error="imgFailed = true"
    />
    <span
      v-else
      class="inline-flex h-full w-full items-center justify-center rounded-full font-semibold leading-none tracking-[-0.01em] select-none"
      :style="fallbackStyle"
      aria-hidden="true"
    >
      <template v-if="initials">{{ initials }}</template>
      <HugeiconsIcon
        v-else
        :icon="fallbackIcon"
        :size="props.size === 'sm' ? 16 : 18"
        :stroke-width="1.75"
        aria-hidden="true"
      />
    </span>
    <span
      class="network-chip absolute -bottom-0.5 -right-0.5 inline-flex items-center justify-center rounded-full ring-2 select-none"
      :class="[
        props.cutout === 'canvas' ? 'ring-background' : 'ring-sidebar',
        props.size === 'sm' ? 'h-4 w-4' : 'h-[18px] w-[18px]',
      ]"
      :data-network="props.network"
      aria-hidden="true"
    >
      <HugeiconsIcon
        :icon="badgeIcon"
        :size="props.size === 'sm' ? 10 : 11"
        :stroke-width="2"
        aria-hidden="true"
      />
    </span>
  </span>
</template>
