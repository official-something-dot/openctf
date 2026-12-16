<script lang="ts" generics="T">
  let {
    options,
    value,
    onchange,
    class: className = "",
  }: {
    options: { label: string; value: T }[];
    value: T;
    onchange: (value: T) => void;
    class?: string;
  } = $props();
</script>

<div class={["grid grid-flow-col auto-cols-fr gap-1 h-9 p-1 rounded-lg bg-background", className]}>
  {#each options as option (option.label)}
    {@const selected = value === option.value}
    <button
      type="button"
      onclick={() => onchange(option.value)}
      aria-pressed={selected}
      class={[
        "py-1 px-4 rounded-md text-xs transition-colors",
        selected ? "text-strong bg-accent/15" : "bg-transparent text-dim hover:text-soft",
      ]}
    >
      {option.label}
    </button>
  {/each}
</div>
