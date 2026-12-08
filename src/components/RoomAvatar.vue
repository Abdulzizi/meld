<script setup lang="ts">
import { computed, ref, watch } from "vue";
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

const imgFailed = ref(false);

watch(
  () => props.avatarUrl,
  () => {
    imgFailed.value = false;
  },
);

const px = computed(() => (props.size === "sm" ? 36 : 40));
const showImage = computed(
  () => isRenderableImageUrl(props.avatarUrl) && !imgFailed.value,
);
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
    class="relative inline-flex shrink-0 items-center justify-center rounded-full"
    :class="
      props.size === 'sm'
        ? 'h-9 w-9 text-[0.75rem]'
        : 'h-10 w-10 text-[0.8125rem]'
    "
  >
    <img
      v-if="showImage"
      :src="props.avatarUrl"
      alt=""
      :width="px"
      :height="px"
      class="h-full w-full rounded-full object-cover"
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
