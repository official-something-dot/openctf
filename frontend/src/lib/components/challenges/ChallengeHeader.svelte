<script lang="ts">
  import { CATEGORY_ICONS } from "#library/challenges/categories.js";
  import type { ChallengeFilter } from "#library/challenges/filters.js";
  import type { Challenge } from "#library/types.js";
  import { formatLabel } from "#library/utils.js";
  import { User, Users, X } from "lucide-svelte";

  let {
    challenge,
    tab = $bindable(),
    onclose,
    onfilter,
  }: {
    challenge: Challenge;
    tab: "overview" | "solves";
    onclose: () => void;
    onfilter: (filter: ChallengeFilter) => void;
  } = $props();

  const TABS = [
    { id: "overview", label: "Overview" },
    { id: "solves", label: "Solves" },
  ] as const;

  let CatIcon = $derived(CATEGORY_ICONS[challenge.category]);
</script>

<div class="shrink-0 px-6 pt-5 pb-4 bg-elevated border-b border-text/5">
  <div class="flex items-start gap-2">
    <h2 class="flex-1 min-w-0 text-xl font-bold leading-tight text-text">
      {challenge.title}
    </h2>
    <button onclick={onclose} aria-label="Close" class="icon-btn -mt-1 -mr-2">
      <X size="1rem" />
    </button>
  </div>

  <div class="flex flex-wrap items-center gap-2 mt-4">
    <button
      onclick={() => onfilter({ cat: challenge.category })}
      title="Show all {formatLabel(challenge.category)} challenges"
      class="pill rounded gap-1.5 px-2.5 font-medium transition-opacity hover:opacity-75 cat-{challenge.category}"
    >
      {#if CatIcon}<CatIcon size="0.75rem" />{/if}
      {formatLabel(challenge.category)}
    </button>
    <span class="pill rounded gap-1.5 px-2.5 font-medium text-pts bg-text/6 tabular-nums">
      {challenge.points} pts
    </span>
    <button
      onclick={() => onfilter({ diff: [challenge.difficulty.toLowerCase()] })}
      title="Show all {formatLabel(challenge.difficulty)} challenges"
      class="pill rounded gap-1.5 px-2.5 font-medium transition-opacity hover:opacity-75 diff-{challenge.difficulty.toLowerCase()}"
    >
      {formatLabel(challenge.difficulty)}
    </button>
    {#if challenge.author}
      <button
        onclick={() => onfilter({ author: challenge.author })}
        title="Show challenges by {challenge.author}"
        class="pill rounded gap-1.5 px-2.5 text-soft transition-colors hover:text-text hover:bg-text/10"
      >
        <User size="0.6875rem" />
        {challenge.author}
      </button>
    {/if}
    <button
      onclick={() => (tab = "solves")}
      class="pill rounded gap-1.5 px-2.5 text-soft transition-colors hover:text-text hover:bg-text/10"
    >
      <Users size="0.6875rem" />
      {challenge.solves}
      {challenge.solves === 1 ? "solve" : "solves"}
    </button>
  </div>

  <div class="flex items-center gap-1 mt-4">
    {#each TABS as { id, label } (id)}
      <button
        onclick={() => (tab = id)}
        class="flex items-center px-4 py-1 rounded-full text-label tracking-caps
          transition-colors
          {tab === id ? 'text-strong bg-accent/15' : 'text-dim bg-transparent hover:text-soft'}"
      >
        {label}
      </button>
    {/each}
  </div>
</div>
