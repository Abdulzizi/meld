(() => {
  const STORAGE_KEY = "meld-site-theme";
  const root = document.documentElement;
  const toggleBtn = document.getElementById("theme-toggle");
  const themeLabel = document.getElementById("theme-label");
  const stageImages = Array.from(document.querySelectorAll(".stage-img"));
  const tabButtons = Array.from(document.querySelectorAll(".tab-btn"));
  const tabPanels = Array.from(document.querySelectorAll(".stage-panel"));
  const downloadBtn = document.getElementById("download-btn");

  function initialTheme() {
    try {
      const saved = window.localStorage.getItem(STORAGE_KEY);
      if (saved === "light" || saved === "dark") return saved;
    } catch {}
    return window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  }

  function applyTheme(theme) {
    root.setAttribute("data-theme", theme);
    if (themeLabel) {
      themeLabel.textContent = theme === "dark" ? "Light" : "Dark";
    }
    if (toggleBtn) {
      toggleBtn.setAttribute("aria-label", theme === "dark" ? "Switch to light mode" : "Switch to dark mode");
    }
    for (const img of stageImages) {
      const src = theme === "dark" ? img.dataset.dark : img.dataset.light;
      if (src && img.getAttribute("src") !== src) {
        img.setAttribute("src", src);
      }
    }
  }

  let currentTheme = initialTheme();
  applyTheme(currentTheme);

  if (toggleBtn) {
    toggleBtn.addEventListener("click", () => {
      currentTheme = currentTheme === "dark" ? "light" : "dark";
      try {
        window.localStorage.setItem(STORAGE_KEY, currentTheme);
      } catch {}
      applyTheme(currentTheme);
    });
  }

  for (const btn of tabButtons) {
    btn.addEventListener("click", () => {
      const target = btn.dataset.tab;
      for (const b of tabButtons) {
        const active = b === btn;
        b.classList.toggle("is-active", active);
        b.setAttribute("aria-selected", active ? "true" : "false");
      }
      for (const panel of tabPanels) {
        panel.classList.toggle("is-active", panel.dataset.panel === target);
      }
    });
  }

  if (downloadBtn) {
    fetch("https://api.github.com/repos/Abdulzizi/meld/releases?per_page=1")
      .then((res) => (res.ok ? res.json() : null))
      .then((releases) => {
        const latest = Array.isArray(releases) ? releases[0] : null;
        if (!latest || !Array.isArray(latest.assets)) return;
        const dmg = latest.assets.find((a) => typeof a.name === "string" && a.name.endsWith(".dmg"));
        if (dmg && typeof dmg.browser_download_url === "string") {
          downloadBtn.setAttribute("href", dmg.browser_download_url);
          if (typeof latest.tag_name === "string") {
            downloadBtn.textContent = `Download ${latest.tag_name} (.dmg)`;
          }
        }
      })
      .catch(() => {});
  }
})();
