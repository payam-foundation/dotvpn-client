<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { t } from "../lib/i18n";
</script>

{#if app.error}
  <div class="problem card" role="alert">
    <p class="small danger">{app.errorMessage}</p>
    {#if app.error.message && app.error.message !== app.errorMessage && !app.errorMessage.includes(app.error.message)}
      <p class="detail muted">{app.error.message}</p>
    {/if}
    {#if app.status.state === "failed"}
      <button class="link small" type="button" onclick={() => app.openReport()}>{t(app.lang, "report.link")}</button>
    {/if}
  </div>
{/if}

<style>
  .problem {
    display: flex; flex-direction: column; gap: var(--dot-space-2);
    padding: var(--dot-space-3) var(--dot-space-4);
    border-color: color-mix(in srgb, var(--dot-danger) 35%, var(--dot-border));
    background: color-mix(in srgb, var(--dot-danger) 6%, var(--dot-surface));
  }
  .problem p { margin: 0; }
  .detail {
    margin: 0; font-size: 13px; line-height: 18px;
    overflow-wrap: anywhere; word-break: break-word;
  }
  .link {
    align-self: flex-start; background: none; border: 0; padding: 0;
    color: var(--dot-fg); font: inherit; text-decoration: underline; cursor: pointer;
  }
</style>
