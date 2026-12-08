<script setup lang="ts">
import type {
  DropdownMenuCheckboxItemEmits,
  DropdownMenuCheckboxItemProps,
} from "reka-ui";
import type { HTMLAttributes } from "vue";
import { computed } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import Tick02Icon from "@hugeicons/core-free-icons/Tick02Icon";
import {
  DropdownMenuCheckboxItem,
  DropdownMenuItemIndicator,
  useForwardPropsEmits,
} from "reka-ui";
import { cn } from "@/lib/utils";

const props = defineProps<
  DropdownMenuCheckboxItemProps & { class?: HTMLAttributes["class"] }
>();
const emits = defineEmits<DropdownMenuCheckboxItemEmits>();

const delegatedProps = computed(() => {
  const { class: _, ...delegated } = props;
  return delegated;
});

const forwarded = useForwardPropsEmits(delegatedProps, emits);
</script>

<template>
  <DropdownMenuCheckboxItem
    v-bind="forwarded"
    :class="
      cn(
        'group relative flex min-h-[40px] md:min-h-[32px] items-center gap-2.5 rounded-[8px] px-2.5 py-1.5 text-[0.875rem] md:text-[0.8125rem] select-none outline-none transition-colors data-[highlighted]:bg-row-hover focus-visible:outline-2 focus-visible:outline-ring data-[disabled]:pointer-events-none data-[disabled]:opacity-45',
        props.class,
      )
    "
  >
    <span
      class="flex h-4 w-4 shrink-0 items-center justify-center rounded-[4px] border border-input group-data-[state=checked]:border-primary group-data-[state=checked]:bg-primary group-data-[state=checked]:text-primary-foreground"
    >
      <DropdownMenuItemIndicator>
        <HugeiconsIcon :icon="Tick02Icon" :size="15" :stroke-width="2" aria-hidden="true" />
      </DropdownMenuItemIndicator>
    </span>
    <slot />
  </DropdownMenuCheckboxItem>
</template>
