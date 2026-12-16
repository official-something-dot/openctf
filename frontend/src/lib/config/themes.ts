import type { ThemeId } from "#library/types.js";

export const THEMES: { id: ThemeId; name: string; swatches: string[]; brand: string }[] = [
  { id: "betauia", name: "BETA UiA", swatches: ["#0e1218", "#141922", "#1c222c", "#0085ff"], brand: "#0085ff" },
  { id: "openctf", name: "OpenCTF", swatches: ["#0c0f1a", "#161b28", "#1f2535", "#7fa7f2"], brand: "#e6af65" },
];

export function applyTheme(theme: ThemeId) {
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem("theme", theme);
  } catch {}
}
