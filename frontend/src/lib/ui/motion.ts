export const reducedMotion = () =>
  typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;

export const flipParams = () => ({ duration: reducedMotion() ? 0 : 300 });
