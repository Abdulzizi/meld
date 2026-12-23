import { reactive } from "vue";

export interface ToastAction {
  label: string;
  onClick: () => void;
}

export interface Toast {
  id: number;
  message: string;
  action?: ToastAction;
}

const MAX_VISIBLE = 3;
const DISMISS_MS = 2200;
const ACTION_DISMISS_MS = 4500;

export const toasts = reactive<Toast[]>([]);

let nextId = 1;

export function dismissToast(id: number): void {
  const idx = toasts.findIndex((t) => t.id === id);
  if (idx !== -1) {
    toasts.splice(idx, 1);
  }
}

export function showToast(message: string, action?: ToastAction): void {
  const id = nextId++;
  toasts.push({ id, message, action });
  if (toasts.length > MAX_VISIBLE) {
    toasts.splice(0, toasts.length - MAX_VISIBLE);
  }
  setTimeout(() => {
    dismissToast(id);
  }, action ? ACTION_DISMISS_MS : DISMISS_MS);
}

export function warnQuiet(scope: string): (err: unknown) => void {
  return (err) => console.warn(`[meld] ${scope}`, err);
}
