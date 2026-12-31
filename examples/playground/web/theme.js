// Sets the theme before the page is displayed. The system setting applies until
// the user selects a theme.
"use strict";

(() => {
  const root = document.documentElement;
  const system = matchMedia("(prefers-color-scheme: dark)");
  const key = "pele-go-theme";
  let selected = null;
  try {
    selected = localStorage.getItem(key);
  } catch {
    // Storage is blocked.
  }

  const apply = () => {
    const dark = selected ? selected === "dark" : system.matches;
    root.dataset.theme = dark ? "dark" : "light";
  };

  apply();
  system.addEventListener("change", apply);
  globalThis.toggleTheme = () => {
    selected = root.dataset.theme === "dark" ? "light" : "dark";
    apply();
    try {
      localStorage.setItem(key, selected);
    } catch {
      // The selection applies until the page is closed.
    }
  };
})();
