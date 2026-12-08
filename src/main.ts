import { createApp } from "vue";
import "./assets/main.css";
import { initTheme } from "./lib/theme";
import App from "./App.vue";

initTheme();
createApp(App).mount("#app");
