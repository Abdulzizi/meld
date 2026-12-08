<script setup lang="ts">
import type { ContextMenuLabelProps } from "reka-ui";
import type { HTMLAttributes } from "vue";
import { computed } from "vue";
import { ContextMenuLabel, useForwardProps } from "reka-ui";
import { cn } from "@/lib/utils";

const props = defineProps<ContextMenuLabelProps & { class?: HTMLAttributes["class"] }>();

const delegatedProps = computed(() => {
  const { class: _, ...delegated } = props;
  return delegated;
});

const forwardedProps = useForwardProps(delegatedProps);
</script>

<template>
  <ContextMenuLabel
    v-bind="forwardedProps"
    :class="cn('px-2.5 py-1.5 text-[0.75rem] font-medium text-muted-foreground', props.class)"
  >
    <slot />
  </ContextMenuLabel>
</template>
