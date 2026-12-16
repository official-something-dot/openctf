<script lang="ts">
  import { untrack } from "svelte";
  import { cubicOut } from "svelte/easing";
  import { Tween } from "svelte/motion";
  import { reducedMotion } from "#library/ui/motion.js";

  let { value }: { value: number } = $props();

  const shown = new Tween(
    untrack(() => value),
    { easing: cubicOut },
  );

  $effect(() => {
    shown.set(value, { duration: reducedMotion() ? 0 : 600 });
  });
</script>

{Math.round(shown.current)}
