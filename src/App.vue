<script setup lang="ts">
import { onMounted, ref } from "vue";
import { invoke } from "@tauri-apps/api/core";

const status = ref("Ready");

onMounted(async () => {
  try {
    const response = await invoke<string>("ping");
    if (response) {
      status.value = `Ready (${response})`;
    }
  } catch {
    status.value = "Ready";
  }
});
</script>

<template>
  <main class="shell">
    <section class="card">
      <h1>Meld</h1>
      <p class="status">{{ status }}</p>
    </section>
  </main>
</template>

<style>
:root {
  color-scheme: light dark;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
}

body {
  margin: 0;
}

.shell {
  min-height: 100dvh;
  display: grid;
  place-items: center;
  padding: 24px;
  box-sizing: border-box;
}

.card {
  text-align: center;
}

h1 {
  margin: 0 0 8px;
  font-size: 1.75rem;
  font-weight: 600;
  letter-spacing: -0.02em;
}

.status {
  margin: 0;
  font-size: 0.9375rem;
  opacity: 0.72;
}
</style>
