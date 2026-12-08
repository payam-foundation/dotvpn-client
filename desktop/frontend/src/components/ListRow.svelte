<script lang="ts">
  import Icon from "./Icon.svelte";
  import type { Snippet } from "svelte";

  let {
    title,
    meta = "",
    ondelete,
    deleteLabel = "Remove",
    leading,
    trailing,
  }: {
    title: string;
    meta?: string;
    ondelete?: () => void;
    deleteLabel?: string;
    leading?: Snippet;
    trailing?: Snippet;
  } = $props();
</script>

<li class="row">
  {#if leading}<span class="lead">{@render leading()}</span>{/if}
  <span class="body">
    <span class="small title">{title}</span>
    {#if meta}<span class="caption muted">{meta}</span>{/if}
  </span>
  {#if trailing}<span class="trail">{@render trailing()}</span>{/if}
  {#if ondelete}
    <button type="button" class="del" aria-label="{deleteLabel} {title}" onclick={ondelete}>
      <Icon name="delete" size={18} />
    </button>
  {/if}
</li>

<style>
  .row {
    display: flex; align-items: center; gap: var(--dot-space-3); width: 100%;
    min-height: 52px; padding: var(--dot-space-2) var(--dot-space-4);
    border-bottom: 1px solid var(--dot-border);
  }
  .row:last-child { border-bottom: 0; }
  .lead, .trail { flex: none; display: inline-flex; align-items: center; }
  .body { flex: 1; display: flex; flex-direction: column; min-width: 0; gap: 1px; }
  .title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .del {
    flex: none; display: inline-flex; align-items: center; justify-content: center;
    width: 32px; height: 32px; padding: 0; margin: 0;
    border: 0; background: none; color: var(--dot-fg-muted); border-radius: var(--dot-radius-sm);
  }
  .del:hover { color: var(--dot-danger); }
</style>
