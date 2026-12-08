<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { cn } from "@/lib/utils";

const props = defineProps<{
  defaultValue?: string | number;
  modelValue?: string | number;
  class?: HTMLAttributes["class"];
}>();

const emits = defineEmits<{
  (e: "update:modelValue", payload: string | number): void;
}>();

function handleInput(event: Event) {
  emits("update:modelValue", (event.target as HTMLInputElement).value);
}
</script>

<template>
  <input
    :value="props.modelValue ?? props.defaultValue"
    :class="
      cn(
        'flex h-11 md:h-10 w-full min-w-0 rounded-[10px] border border-input bg-background px-3 text-[0.9375rem] md:text-[0.875rem] text-foreground placeholder:text-muted-foreground transition-colors duration-150 focus-visible:border-ring focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:opacity-50',
        props.class,
      )
    "
    @input="handleInput"
  />
</template>
