<script lang="ts">
  import CategoryBadge from "#components/ui/CategoryBadge.svelte";
  import DifficultyBadge from "#components/ui/DifficultyBadge.svelte";
  import type { ChallengeFilter } from "#library/challenges/filters.js";
  import type { Challenge } from "#library/types.js";
  import { formatLabel } from "#library/utils.js";

  type Props = {
    challenge: Challenge;
    number: number;
    solved: boolean;
    onselect: () => void;
    onfilter: (filter: ChallengeFilter) => void;
    onsolves: () => void;
  };
  let { challenge, number, solved, onselect, onfilter, onsolves }: Props = $props();

  let difficulty = $derived(challenge.difficulty.toLowerCase());

  function filterFromCell(event: MouseEvent, filter: ChallengeFilter) {
    event.stopPropagation();
    onfilter(filter);
  }

  function showSolves(event: MouseEvent) {
    event.stopPropagation();
    onsolves();
  }
</script>

<tr
  onclick={onselect}
  class={[
    "cursor-pointer [&>td]:bg-elevated [&>td]:transition-colors",
    "hover:[&>td]:bg-[color-mix(in_oklab,var(--elevated-color),var(--text-color)_6%)]",
  ]}
>
  <td class={["td py-2 text-label text-center w-9 tabular-nums", solved ? "text-[var(--diff-easy)]" : "text-faint"]}>
    {number}
  </td>
  <td class={["td py-2 text-body font-medium", solved ? "text-dim" : "text-muted-text"]}>{challenge.title}</td>
  <td class="td py-2 text-center">
    <button
      onclick={(e) => filterFromCell(e, { cat: challenge.category })}
      title="Show all {formatLabel(challenge.category)} challenges"
      class="transition-opacity hover:opacity-75"
    >
      <CategoryBadge category={challenge.category} icon />
    </button>
  </td>
  <td class="td py-2 text-center">
    <button
      onclick={showSolves}
      title="See who solved {challenge.title}"
      class="px-2 py-1 rounded text-xs text-dim tabular-nums transition-colors hover:text-text hover:bg-text/10"
    >
      {challenge.solves}
    </button>
  </td>
  <td class="td py-2 text-body font-medium text-pts text-center tabular-nums">
    {challenge.points}
  </td>
  <td class="td py-2 text-center">
    <DifficultyBadge
      difficulty={challenge.difficulty}
      title="Show all {formatLabel(challenge.difficulty)} challenges"
      onclick={(e) => filterFromCell(e, { diff: [difficulty] })}
    />
  </td>
</tr>
