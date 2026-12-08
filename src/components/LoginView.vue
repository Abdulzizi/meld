<script setup lang="ts">
import { computed, ref } from "vue";
import { HugeiconsIcon } from "@hugeicons/vue";
import AlertCircleIcon from "@hugeicons/core-free-icons/AlertCircleIcon";
import BubbleChatIcon from "@hugeicons/core-free-icons/BubbleChatIcon";
import ComputerIcon from "@hugeicons/core-free-icons/ComputerIcon";
import Moon02Icon from "@hugeicons/core-free-icons/Moon02Icon";
import Sun02Icon from "@hugeicons/core-free-icons/Sun02Icon";
import ViewIcon from "@hugeicons/core-free-icons/ViewIcon";
import ViewOffIcon from "@hugeicons/core-free-icons/ViewOffIcon";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import type { ThemePreference } from "@/lib/theme";

const props = defineProps<{
  submitting: boolean;
  error: string | null;
  theme: ThemePreference;
}>();

const emit = defineEmits<{
  (
    e: "submit",
    payload: { homeserverUrl: string; username: string; password: string },
  ): void;
  (e: "cycle-theme"): void;
}>();

type FieldName = "homeserverUrl" | "username" | "password";

const homeserverUrl = ref("");
const username = ref("");
const password = ref("");
const showPassword = ref(false);
const validationError = ref<string | null>(null);
const invalidField = ref<FieldName | null>(null);

const displayError = computed(() => {
  if (validationError.value) {
    return validationError.value;
  }
  return props.error && props.error.trim().length > 0 ? props.error : null;
});

const showServerHint = computed(
  () =>
    !validationError.value &&
    Boolean(props.error && props.error.trim().length > 0),
);

const themeIcon = computed(() => {
  if (props.theme === "light") {
    return Sun02Icon;
  }
  if (props.theme === "dark") {
    return Moon02Icon;
  }
  return ComputerIcon;
});

const themeLabel = computed(() => {
  if (props.theme === "light") {
    return "Theme: Light. Switch to Dark";
  }
  if (props.theme === "dark") {
    return "Theme: Dark. Switch to System";
  }
  return "Theme: System. Switch to Light";
});

function toText(value: string | number | undefined): string {
  return value === undefined ? "" : String(value);
}

function clearValidation(): void {
  validationError.value = null;
  invalidField.value = null;
}

function handleHomeserverUpdate(value: string | number | undefined): void {
  homeserverUrl.value = toText(value);
  clearValidation();
}

function handleUsernameUpdate(value: string | number | undefined): void {
  username.value = toText(value);
  clearValidation();
}

function handlePasswordUpdate(value: string | number | undefined): void {
  password.value = toText(value);
  clearValidation();
}

function isValidHttpUrl(raw: string): boolean {
  if (!/^https?:\/\//i.test(raw)) {
    return false;
  }
  try {
    const parsed = new URL(raw);
    return parsed.hostname.length > 0;
  } catch {
    return false;
  }
}

function handleSubmit(): void {
  if (props.submitting) {
    return;
  }

  clearValidation();
  const trimmedUrl = homeserverUrl.value.trim();
  const trimmedUser = username.value.trim();

  if (!trimmedUrl) {
    validationError.value = "Enter your homeserver URL.";
    invalidField.value = "homeserverUrl";
    return;
  }

  if (!isValidHttpUrl(trimmedUrl)) {
    validationError.value =
      "Enter a valid homeserver URL starting with https:// or http://.";
    invalidField.value = "homeserverUrl";
    return;
  }

  if (!trimmedUser) {
    validationError.value = "Enter your username.";
    invalidField.value = "username";
    return;
  }

  if (!password.value) {
    validationError.value = "Enter your password.";
    invalidField.value = "password";
    return;
  }

  emit("submit", {
    homeserverUrl: trimmedUrl,
    username: trimmedUser,
    password: password.value,
  });
}
</script>

<template>
  <main
    class="min-h-[100dvh] bg-sidebar flex flex-col pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] pr-[env(safe-area-inset-right)]"
  >
    <div class="flex items-center justify-end px-4 pt-3 pb-2 shrink-0">
      <Tooltip>
        <TooltipTrigger as-child>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            :aria-label="themeLabel"
            @click="emit('cycle-theme')"
          >
            <HugeiconsIcon
              :icon="themeIcon"
              :size="18"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </Button>
        </TooltipTrigger>
        <TooltipContent side="left">
          {{ themeLabel }}
        </TooltipContent>
      </Tooltip>
    </div>

    <div class="flex-1 grid place-items-center px-4 pb-10">
      <section
        aria-labelledby="login-heading"
        class="w-full max-w-[384px] rounded-[18px] border border-border bg-card p-6 sm:p-8 text-card-foreground shadow-float"
      >
        <header class="mb-6 flex flex-col items-start">
          <span
            class="mb-4 inline-flex h-11 w-11 items-center justify-center rounded-[12px] bg-primary text-primary-foreground"
            aria-hidden="true"
          >
            <HugeiconsIcon
              :icon="BubbleChatIcon"
              :size="22"
              :stroke-width="1.85"
            />
          </span>
          <h1
            id="login-heading"
            class="text-[1.3125rem] font-semibold leading-tight tracking-[-0.025em] text-foreground"
          >
            Sign in to Meld
          </h1>
          <p class="mt-1 text-[0.8125rem] leading-[1.45] text-muted-foreground">
            Connect to your personal Matrix homeserver.
          </p>
        </header>

        <form
          class="flex flex-col gap-4"
          novalidate
          @submit.prevent="handleSubmit"
        >
        <div class="flex flex-col gap-1.5">
          <label
            for="homeserver-url"
            class="text-[0.8125rem] font-medium text-foreground"
          >
            Homeserver URL
          </label>
          <Input
            id="homeserver-url"
            :model-value="homeserverUrl"
            type="url"
            placeholder="https://host.tailnet.ts.net:8443"
            autocomplete="url"
            autocapitalize="none"
            :spellcheck="false"
            :disabled="submitting"
            :aria-invalid="invalidField === 'homeserverUrl' ? true : undefined"
            :aria-describedby="displayError ? 'login-error' : undefined"
            required
            @update:model-value="handleHomeserverUpdate"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label
            for="login-username"
            class="text-[0.8125rem] font-medium text-foreground"
          >
            Username
          </label>
          <Input
            id="login-username"
            :model-value="username"
            type="text"
            placeholder="username"
            autocomplete="username"
            autocapitalize="none"
            :spellcheck="false"
            :disabled="submitting"
            :aria-invalid="invalidField === 'username' ? true : undefined"
            :aria-describedby="displayError ? 'login-error' : undefined"
            required
            @update:model-value="handleUsernameUpdate"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label
            for="login-password"
            class="text-[0.8125rem] font-medium text-foreground"
          >
            Password
          </label>
          <div class="relative flex items-center">
            <Input
              id="login-password"
              :model-value="password"
              :type="showPassword ? 'text' : 'password'"
              placeholder="Enter password"
              autocomplete="current-password"
              class="pr-11 md:pr-10"
              :disabled="submitting"
              :aria-invalid="invalidField === 'password' ? true : undefined"
              :aria-describedby="displayError ? 'login-error' : undefined"
              required
              @update:model-value="handlePasswordUpdate"
            />
            <button
              type="button"
              :aria-label="showPassword ? 'Hide password' : 'Show password'"
              :aria-pressed="showPassword"
              :disabled="submitting"
              class="absolute right-0.5 inline-flex h-10 w-10 md:h-8 md:w-8 items-center justify-center rounded-[8px] text-muted-foreground transition-colors duration-150 hover:bg-row-hover hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              @click="showPassword = !showPassword"
            >
              <HugeiconsIcon
                :icon="showPassword ? ViewOffIcon : ViewIcon"
                :size="16"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>
          </div>
        </div>

        <div
          v-if="displayError"
          id="login-error"
          role="alert"
          class="rounded-[10px] bg-destructive-subtle px-3.5 py-2.5 text-[0.8125rem] leading-[1.4] text-destructive flex items-start gap-2.5"
        >
          <HugeiconsIcon
            :icon="AlertCircleIcon"
            :size="16"
            :stroke-width="1.75"
            class="shrink-0 mt-0.5"
            aria-hidden="true"
          />
          <div class="min-w-0 flex-1 flex flex-col gap-1">
            <p class="font-medium [overflow-wrap:anywhere]">{{ displayError }}</p>
            <p v-if="showServerHint" class="text-[0.75rem] leading-[1.4] [overflow-wrap:anywhere]">
              Check the server URL, network connection, and credentials, then try again.
            </p>
          </div>
        </div>

        <Button
          type="submit"
          class="mt-1 w-full h-11 md:h-10"
          :disabled="submitting"
        >
          {{ submitting ? "Signing in..." : "Sign in" }}
        </Button>
      </form>
      </section>
    </div>
  </main>
</template>
