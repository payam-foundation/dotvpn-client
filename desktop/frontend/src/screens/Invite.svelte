<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { t } from "../lib/i18n";
  import InviteForm from "../components/InviteForm.svelte";

  const replacing = $derived(app.status.configured);
</script>

<section class="page">
  <h1 class="h3">{t(app.lang, replacing ? "invite.replaceTitle" : "invite.title")}</h1>
  {#if replacing}
    <p class="small muted">{t(app.lang, "invite.replaceBody")}</p>
  {/if}
  <InviteForm ondone={() => (app.view = "home")} />
</section>

<style>
  .page { display: flex; flex-direction: column; gap: var(--dot-space-4); padding: var(--dot-space-5) var(--dot-space-4) var(--dot-space-4); }
  .muted { margin: 0; }
</style>
