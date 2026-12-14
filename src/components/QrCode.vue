<script setup lang="ts">
import { computed } from "vue";
import { encode } from "uqr";

const props = withDefaults(
  defineProps<{
    value: string;
    size?: number;
    ecc?: "L" | "M" | "Q" | "H";
    label: string;
  }>(),
  {
    size: 184,
    ecc: "M",
  },
);

const qrVector = computed<{ size: number; path: string } | null>(() => {
  if (!props.value) return null;
  try {
    const encoded = encode(props.value, { border: 2, ecc: props.ecc });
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
</script>

<template>
  <div v-if="qrVector" class="rounded-[12px] border border-border bg-white p-3">
    <svg
      :viewBox="`0 0 ${qrVector.size} ${qrVector.size}`"
      :width="size"
      :height="size"
      role="img"
      :aria-label="label"
      shape-rendering="crispEdges"
      class="block"
      :style="{ width: `${size}px`, height: `${size}px` }"
    >
      <rect width="100%" height="100%" fill="#ffffff" />
      <path :d="qrVector.path" fill="#111111" />
    </svg>
  </div>
</template>
