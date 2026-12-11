import { reactive } from "vue";

export interface Toast {
  id: number;
  message: string;
}

const MAX_VISIBLE = 3;
const DISMISS_MS = 2200;

export const toasts = reactive<Toast[]>([]);

let nextId = 1;

export function showToast(message: string): void {
  const id = nextId++;
  toasts.push({ id, message });
  if (toasts.length > MAX_VISIBLE) {
    toasts.splice(0, toasts.length - MAX_VISIBLE);
  }
  setTimeout(() => {
    const idx = toasts.findIndex((t) => t.id === id);
    if (idx !== -1) {
      toasts.splice(idx, 1);
    }
  }, DISMISS_MS);
}

export function warnQuiet(scope: string): (err: unknown) => void {
  return (err) => console.warn(`[meld] ${scope}`, err);
}
