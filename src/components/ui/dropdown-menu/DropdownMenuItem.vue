<script setup lang="ts">
import type { DropdownMenuItemEmits, DropdownMenuItemProps } from "reka-ui";
import type { HTMLAttributes } from "vue";
import { computed } from "vue";
import { DropdownMenuItem, useForwardPropsEmits } from "reka-ui";
import { cn } from "@/lib/utils";

const props = withDefaults(
  defineProps<
    DropdownMenuItemProps & {
      class?: HTMLAttributes["class"];
      variant?: "default" | "destructive" | "accent";
    }
  >(),
  {
    variant: "default",
  },
);
const emits = defineEmits<DropdownMenuItemEmits>();

const delegatedProps = computed(() => {
  const { class: _, variant: __, ...delegated } = props;
  return delegated;
});

const forwarded = useForwardPropsEmits(delegatedProps, emits);
</script>

<template>
  <DropdownMenuItem
    v-bind="forwarded"
    :class="
      cn(
        'relative flex min-h-[40px] md:min-h-[32px] items-center gap-2.5 rounded-[8px] px-2.5 py-1.5 text-[0.875rem] md:text-[0.8125rem] select-none outline-none transition-colors data-[highlighted]:bg-row-hover focus-visible:outline-2 focus-visible:outline-ring data-[disabled]:pointer-events-none data-[disabled]:opacity-45 [&_svg]:shrink-0',
        props.variant === 'destructive' &&
          'text-destructive data-[highlighted]:bg-destructive-subtle',
        props.variant === 'accent' && 'text-accent-text font-medium',
        props.class,
      )
    "
  >
    <slot />
  </DropdownMenuItem>
</template>
