import { ref } from "vue";

export type ThemePreference = "system" | "light" | "dark";

const STORAGE_KEY = "meld-theme";
const theme = ref<ThemePreference>("system");
let initialized = false;

function applyThemeClass(pref: ThemePreference): void {
  const root = document.documentElement;
  root.classList.remove("light", "dark");
  if (pref === "light") {
    root.classList.add("light");
  } else if (pref === "dark") {
    root.classList.add("dark");
  }
}

export function initTheme(): void {
  if (initialized) {
    return;
  }
  initialized = true;
  try {
    const saved = window.localStorage.getItem(STORAGE_KEY);
    if (saved === "light" || saved === "dark" || saved === "system") {
      theme.value = saved;
    }
  } catch {
    theme.value = "system";
  }
  applyThemeClass(theme.value);
}

export function useTheme() {
  function setTheme(next: ThemePreference): void {
    theme.value = next;
    applyThemeClass(next);
    try {
      window.localStorage.setItem(STORAGE_KEY, next);
    } catch {}
  }

  function cycleTheme(): void {
    const order: ThemePreference[] = ["system", "light", "dark"];
    const next = order[(order.indexOf(theme.value) + 1) % order.length];
    setTheme(next);
  }

  return {
    theme,
    setTheme,
    cycleTheme,
  };
}
