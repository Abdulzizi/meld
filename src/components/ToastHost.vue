<script setup lang="ts">
import { dismissToast, toasts, type Toast } from "@/lib/toast";

function handleAction(toast: Toast): void {
  toast.action?.onClick();
  dismissToast(toast.id);
}
</script>

<template>
  <div
    class="pointer-events-none fixed inset-x-0 bottom-20 md:bottom-[76px] z-[60] flex justify-center px-4 pb-[env(safe-area-inset-bottom)] pl-[calc(1rem+env(safe-area-inset-left))] pr-[calc(1rem+env(safe-area-inset-right))]"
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
        class="pointer-events-auto flex items-center gap-3 rounded-[10px] bg-foreground px-3.5 py-2 text-[0.8125rem] font-medium text-background shadow-float"
      >
        <span>{{ toast.message }}</span>
        <button
          v-if="toast.action"
          type="button"
          class="shrink-0 rounded-[6px] bg-background/18 px-2 py-0.5 text-[0.75rem] font-semibold text-background hover:bg-background/28 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-background"
          @click="handleAction(toast)"
        >
          {{ toast.action.label }}
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
