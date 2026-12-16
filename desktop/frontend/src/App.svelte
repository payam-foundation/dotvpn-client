<script lang="ts">
  import { onMount } from "svelte";
  import { api } from "./lib/api";
  import { app, type Tab } from "./lib/app.svelte";
  import { dir, t } from "./lib/i18n";
  import Hop from "./components/Hop.svelte";
  import Icon from "./components/Icon.svelte";
  import ReportSheet from "./components/ReportSheet.svelte";
  import Account from "./screens/Account.svelte";
  import Home from "./screens/Home.svelte";
  import Invite from "./screens/Invite.svelte";
  import Netcheck from "./screens/Netcheck.svelte";
  import Relay from "./screens/Relay.svelte";
  import Settings from "./screens/Settings.svelte";
  import Setup from "./screens/Setup.svelte";

  onMount(() => void app.init());

  const lang = $derived(app.lang);
  let bannerDismissed = $state("");
  const blocked = $derived(app.ready && !!app.status.updateRequired);
  const banner = $derived(!blocked && !!app.status.updateAvailable && bannerDismissed !== app.status.latestVersion);
  const openUpdate = () => app.run(() => api.openUpdate(app.status.updateUrl ?? ""));
  // Until the helper is installed and an invite imported there is nothing to
  // navigate: show the one action that gets the user there.
  const firstRun = $derived(app.ready && (app.helper === false || !app.status.configured) && app.view !== "settings" && app.view !== "invite" && app.view !== "netcheck");

  $effect(() => {
    document.documentElement.lang = lang;
    document.documentElement.dir = dir(lang);
    document.documentElement.dataset.theme = app.prefs.theme === "system" ? "" : app.prefs.theme;
    if (!document.documentElement.dataset.theme) delete document.documentElement.dataset.theme;
  });

  const tabs: { id: Tab; icon: string; key: string }[] = [
    { id: "home", icon: "connect", key: "tab.home" },
    { id: "account", icon: "invite", key: "tab.account" },
    { id: "relay", icon: "servers", key: "tab.relay" },
    { id: "settings", icon: "settings", key: "tab.settings" },
  ];
</script>

{#if !app.ready}
  <div class="splash" aria-busy="true" aria-label={t(lang, "app.name")}>
    <Hop state="connecting" size={96} dark={app.dark} label={t(lang, "app.name")} />
    <span class="splash-name">{t(lang, "app.name")}</span>
  </div>
{:else}
  <div class="shell">
    <main>
      {#if blocked}
        <section class="blocker" aria-labelledby="upd-title">
          <h1 id="upd-title" class="h2">{t(lang, "update.requiredTitle")}</h1>
          <p class="small muted">{t(lang, "update.requiredBody")}</p>
          {#if app.status.updateUrl}
            <button class="btn primary block tall" onclick={openUpdate}>{t(lang, "update.download")}</button>
          {/if}
        </section>
      {:else if firstRun}
        <Setup />
      {:else if app.view === "home"}
        <Home />
      {:else if app.view === "account"}
        <Account />
      {:else if app.view === "relay"}
        <Relay />
      {:else if app.view === "invite"}
        <Invite />
      {:else if app.view === "netcheck"}
        <Netcheck />
      {:else}
        <Settings />
      {/if}
    </main>
    {#if banner}
      <p class="toast small" role="status">
        {t(lang, "update.available")}
        {#if app.status.updateUrl}<button class="link" onclick={openUpdate}>{t(lang, "update.download")}</button>{/if}
        <button class="link" onclick={() => (bannerDismissed = app.status.latestVersion ?? "")}>{t(lang, "update.dismiss")}</button>
      </p>
    {/if}
    {#if app.pendingApply}
      <p class="toast small" role="status">{t(lang, "settings.applyNext")}</p>
    {/if}
    {#if !firstRun && !blocked}
      <nav aria-label="Dot VPN">
        {#each tabs as tab}
          <button
            class="tab"
            aria-current={app.view === tab.id || (app.view === "netcheck" && tab.id === "settings") ? "page" : undefined}
            onclick={() => { app.error = null; app.notice = ""; app.netcheckOpen = false; app.view = tab.id; }}
          >
            <Icon name={tab.icon} size={22} />
            <span class="caption">{t(lang, tab.key)}</span>
          </button>
        {/each}
      </nav>
    {/if}
  </div>
{/if}

<ReportSheet />

<style>
  .splash {
    height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: 18px; background: var(--dot-bg);
  }
  .splash-name {
    font: 600 28px / 1.1 var(--dot-font-sans);
    letter-spacing: -0.03em; color: var(--dot-fg);
  }
  .shell { height: 100%; display: flex; flex-direction: column; max-width: 680px; margin: 0 auto; }
  main { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; user-select: none; }
  main > :global(section) { flex: 1; }
  .blocker {
    flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: var(--dot-space-4); padding: var(--dot-space-5) var(--dot-space-4); text-align: center;
  }
  .blocker > :global(.btn) { max-width: 320px; }
  .link { background: none; border: 0; padding: 0 var(--dot-space-2); color: var(--dot-fg); text-decoration: underline; }
  .toast {
    margin: 0 var(--dot-space-4) var(--dot-space-3); padding: var(--dot-space-3) var(--dot-space-4);
    background: var(--dot-surface-2); border: 1px solid var(--dot-border); border-radius: var(--dot-radius-md);
  }
  nav {
    display: flex; border-top: 1px solid var(--dot-border);
    background: color-mix(in srgb, var(--dot-bg) 92%, transparent);
    backdrop-filter: blur(12px);
    padding-bottom: env(safe-area-inset-bottom);
  }
  .tab {
    flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 2px;
    min-height: 56px; padding: var(--dot-space-2) 0; background: none; border: 0; color: var(--dot-fg-muted);
    transition: color var(--dot-dur-fast) var(--dot-ease);
  }
  .tab[aria-current="page"] { color: var(--dot-fg); }
  .tab:hover { color: var(--dot-fg); }
</style>
