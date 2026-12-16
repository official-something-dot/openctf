import { cubicOut } from "svelte/easing";
import { reducedMotion } from "#library/ui/motion.js";
import type { TransitionConfig } from "svelte/transition";

let origin: DOMRect | null = null;
let clickedAt = -Infinity;
const origins = new WeakMap<Element, DOMRect | null>();

if (typeof window !== "undefined") {
  window.addEventListener(
    "click",
    (event) => {
      if (!(event.target instanceof Element)) return;
      origin = (event.target.closest("tr, button, a, [role=button]") ?? event.target).getBoundingClientRect();
      clickedAt = performance.now();
    },
    true,
  );
}

export function morph(node: HTMLElement, { duration = 240 }: { duration?: number } = {}): TransitionConfig {
  if (!origins.has(node)) origins.set(node, performance.now() - clickedAt < 600 ? origin : null);
  const from = origins.get(node) ?? null;
  const box = node.getBoundingClientRect();
  const dx = from ? from.x + from.width / 2 - (box.x + box.width / 2) : 0;
  const dy = from ? from.y + from.height / 2 - (box.y + box.height / 2) : 0;
  const sx = from ? Math.max(from.width / box.width, 0.05) : 0.96;
  const sy = from ? Math.max(from.height / box.height, 0.05) : 0.96;

  return {
    duration: reducedMotion() ? 0 : duration,
    easing: cubicOut,
    css: (t, u) =>
      `transform: translate(${dx * u}px, ${dy * u}px) scale(${sx + (1 - sx) * t}, ${sy + (1 - sy) * t}); opacity: ${Math.min(1, t * 3)}`,
  };
}
