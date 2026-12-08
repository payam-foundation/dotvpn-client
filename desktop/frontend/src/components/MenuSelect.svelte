<script lang="ts">
  type Option<T extends string> = { value: T; label: string };

  let {
    value,
    options,
    label,
    onchange,
  }: {
    value: string;
    options: Option<string>[];
    label: string;
    onchange: (v: string) => void;
  } = $props();

  let open = $state(false);
  const current = $derived(options.find((o) => o.value === value)?.label ?? value);

  function pick(v: string) {
    open = false;
    if (v !== value) onchange(v);
  }
</script>

<div class="wrap">
  <button
    type="button"
    class="trigger field"
    aria-haspopup="listbox"
    aria-expanded={open}
    aria-label={label}
    onclick={() => (open = !open)}
  >
    <span class="current small">{current}</span>
    <span class="chev" aria-hidden="true">▾</span>
  </button>
  {#if open}
    <button type="button" class="scrim" aria-label="Close" onclick={() => (open = false)}></button>
    <ul class="menu card" role="listbox" aria-label={label}>
      {#each options as o}
        <li>
          <button
            type="button"
            role="option"
            aria-selected={o.value === value}
            class="opt small"
            class:on={o.value === value}
            onclick={() => pick(o.value)}
          >
            {o.label}
          </button>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .wrap { position: relative; }
  .trigger {
    display: flex; align-items: center; justify-content: space-between; gap: var(--dot-space-2);
    width: 100%; text-align: start; cursor: pointer;
    /* .field chrome only; text size comes from .small on the value/options. */
    font: inherit; font-size: 14px; line-height: 1.25;
  }
  .current { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .chev { flex: none; color: var(--dot-fg-muted); font-size: 12px; }
  .scrim { position: fixed; inset: 0; z-index: 30; border: 0; background: transparent; }
  .menu {
    position: absolute; inset-inline: 0; top: calc(100% + 4px); z-index: 31;
    margin: 0; padding: var(--dot-space-1); list-style: none;
    max-height: 240px; overflow: auto; box-shadow: var(--dot-shadow-menu);
  }
  .opt {
    display: block; width: 100%; padding: 10px var(--dot-space-3);
    border: 0; border-radius: var(--dot-radius-sm); background: none;
    color: var(--dot-fg); text-align: start; cursor: pointer;
  }
  .opt:hover { background: var(--dot-surface-2); }
  .opt.on { font-weight: 600; background: color-mix(in srgb, var(--dot-fg) 6%, transparent); }
</style>
