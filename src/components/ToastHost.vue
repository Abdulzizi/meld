<script setup lang="ts">
import { toasts } from "@/lib/toast";
</script>

<template>
  <div
    class="pointer-events-none fixed inset-x-0 bottom-0 z-[60] flex justify-center px-4 pb-[calc(1rem+env(safe-area-inset-bottom))] pl-[calc(1rem+env(safe-area-inset-left))] pr-[calc(1rem+env(safe-area-inset-right))]"
    role="status"
    aria-live="polite"
  >
    <TransitionGroup
      name="meld-toast"
      tag="div"
      class="relative flex flex-col items-center gap-2"
    >
      <div
        v-for="toast in toasts"
        :key="toast.id"
        class="rounded-[10px] bg-foreground px-3.5 py-2 text-[0.8125rem] font-medium text-background shadow-float"
      >
        {{ toast.message }}
      </div>
    </TransitionGroup>
  </div>
</template>
