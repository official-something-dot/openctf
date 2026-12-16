<script lang="ts">
  let { percent, class: className = "" }: { percent: number; class?: string } = $props();
</script>

<div class={["rounded-full bg-text/10 overflow-hidden", className]}>
  <div class="h-full rounded-full bg-accent transition-[width] duration-300" style="width: {percent}%"></div>
</div>
