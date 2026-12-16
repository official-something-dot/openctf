import { cubicOut } from "svelte/easing";
import type { TransitionConfig } from "svelte/transition";

export const reducedMotion = () =>
  typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;

export const flipParams = () => ({ duration: reducedMotion() ? 0 : 300 });

export function shake(node: HTMLElement) {
  if (reducedMotion()) return;
  node.animate(
    [
      { translate: "0" },
      { translate: "-6px" },
      { translate: "6px" },
      { translate: "-4px" },
      { translate: "4px" },
      { translate: "0" },
    ],
    { duration: 300, easing: "ease-out" },
  );
}

export function dropdown(_node: HTMLElement, { duration = 150 }: { duration?: number } = {}): TransitionConfig {
  return {
    duration: reducedMotion() ? 0 : duration,
    easing: cubicOut,
    css: (t, u) =>
      `transform-origin: top left; transform: translateY(${-6 * u}px) scale(${0.95 + 0.05 * t}); opacity: ${t}`,
  };
}
