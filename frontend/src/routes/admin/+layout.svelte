<script lang="ts">
  import { page } from "$app/state";
  import { ShieldCheck } from "lucide-svelte";

  let { children } = $props();

  const SECTIONS = [
    { name: "Settings", href: "/admin/settings" },
    { name: "Teams", href: "/admin/teams" },
    { name: "Challenges", href: "/admin/challenges" },
    { name: "Instances", href: "/admin/instances" },
  ];

  let crumbs = $derived.by(() => {
    const segments = page.url.pathname.split("/").filter(Boolean);
    if (segments.length <= 2) return [];
    return segments.slice(1).map((segment, index) => {
      const href = "/" + segments.slice(0, index + 2).join("/");
      const section = SECTIONS.find((item) => item.href === href);
      return { label: section?.name ?? page.data.crumb ?? "Details", href };
    });
  });
</script>

<div class="min-h-page mt-nav bg-raised text-text">
  <div class="flex flex-wrap items-center gap-x-4 gap-y-2 px-6 py-2 bg-elevated">
    <div class="flex items-center gap-1">
      <ShieldCheck size="0.875rem" class="shrink-0 mr-2 text-accent" />
      {#each SECTIONS as section (section.href)}
        <a
          href={section.href}
          class={[
            "px-4 py-1 rounded-full text-label tracking-caps transition-colors",
            page.url.pathname.startsWith(section.href) ? "text-strong bg-accent/15" : "text-dim hover:text-soft",
          ]}
        >
          {section.name}
        </a>
      {/each}
    </div>

    {#if crumbs.length > 0}
      <nav aria-label="Breadcrumb" class="flex items-center min-w-0 pl-4 border-l border-text/10 text-label">
        {#each crumbs as crumb, index (crumb.href)}
          {@const current = index === crumbs.length - 1}
          <svelte:element
            this={current ? "span" : "a"}
            href={current ? undefined : crumb.href}
            aria-current={current ? "page" : undefined}
            class={[
              "flex items-center h-7 pr-5 min-w-0 transition-colors",
              index === 0
                ? "pl-4 [clip-path:polygon(0_0,100%_0,calc(100%_-_0.5rem)_100%,0_100%)]"
                : "pl-5 -ml-1 [clip-path:polygon(0.5rem_0,100%_0,calc(100%_-_0.5rem)_100%,0_100%)]",
              current ? "text-strong bg-accent/15" : "bg-text/6 text-dim hover:bg-text/10 hover:text-text",
            ]}
          >
            <span class="truncate">{crumb.label}</span>
          </svelte:element>
        {/each}
      </nav>
    {/if}
  </div>

  {@render children()}
</div>
