<script lang="ts">
  import { Browser } from "@wailsio/runtime";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { digits } from "../lib/format";
  import { t } from "../lib/i18n";
  import { classifyInvitePayload, extractRelay } from "../lib/invite";
  import AdSlot from "../components/AdSlot.svelte";
  import Flag from "../components/Flag.svelte";
  import Icon from "../components/Icon.svelte";
  import ListRow from "../components/ListRow.svelte";
  import Problem from "../components/Problem.svelte";
  import type { Ad, Relay } from "../lib/types";

  const lang = $derived(app.lang);
  let draft = $state("");
  let relayAd = $state<Ad | null>(null);
  let homeHadRelayAd = $state(false);
  let catalogOpen = $state(false);
  let privateOpen = $state(false);
  let copied = $state("");

  const catalog = $derived(
    app.relays.filter((r) => r.tier === "system" || (r.public && !isPrivate(r))),
  );
  const privateRelays = $derived(app.relays.filter((r) => isPrivate(r)));

  function isPrivate(r: Relay): boolean {
    return r.optedIn && !r.public && r.tier !== "system";
  }

  function healthLabel(h: string): string {
    return h === "ok" ? t(lang, "relay.label.good") : t(lang, "relay.label.failed");
  }

  function badge(r: Relay): string {
    if (r.tier === "system") return "";
    if (r.public) return t(lang, "relay.label.donated");
    return t(lang, "relay.label.private");
  }

  async function add(raw = draft) {
    const v = extractRelay(raw).trim();
    if (!v) return;
    if (await app.addRelay(v)) {
      draft = "";
    }
  }

  async function onPaste(e: ClipboardEvent) {
    const text = e.clipboardData?.getData("text") ?? "";
    if (!text.trim()) return;
    const kind = classifyInvitePayload(text);
    if (kind.kind === "relay") {
      e.preventDefault();
      draft = kind.uri;
      await add(kind.uri);
    }
  }

  async function copyInvite(r: Relay) {
    if (!r.invite) return;
    try {
      await navigator.clipboard.writeText(r.invite);
      copied = r.id;
      setTimeout(() => {
        if (copied === r.id) copied = "";
      }, 1500);
    } catch {
      // clipboard optional
    }
  }

  async function openHelp() {
    const url = "https://dotvpn.org/relay";
    try {
      await Browser.OpenURL(url);
    } catch {
      window.open(url, "_blank", "noopener,noreferrer");
    }
  }

  const activeRelayId = $derived(
    app.status.viaRelay
      ? app.status.viaRelayId || app.relays.find((r) => r.name === app.status.viaRelay)?.id || ""
      : "",
  );
  $effect(() => {
    const rid = activeRelayId;
    homeHadRelayAd = false;
    relayAd = null;
    if (!rid) return;
    void (async () => {
      try {
        const home = await api.ads("home", rid);
        homeHadRelayAd = home.some((a) => a.issuer === "relay" && a.relayId === rid);
        if (homeHadRelayAd) return;
        const ads = await api.ads("relay", rid);
        relayAd = ads.find((a) => a.issuer === "relay") ?? null;
      } catch {
        relayAd = null;
      }
    })();
  });
</script>

<section class="page">
  <header class="head">
    <Icon name="servers" size={22} />
    <h1 class="h3">{t(lang, "relay.title")}</h1>
  </header>
  <Problem />

  <button class="server card" type="button" onclick={() => (catalogOpen = true)}>
    <span class="count mono">{digits(catalog.length, lang)}</span>
    <span class="name small">{t(lang, "relay.ours")}</span>
    <span class="chev-fwd muted" aria-hidden="true">›</span>
  </button>

  <button class="server card" type="button" onclick={() => (privateOpen = true)}>
    <span class="count mono">{digits(privateRelays.length, lang)}</span>
    <span class="name small">{t(lang, "relay.privateTitle")}</span>
    <span class="chev-fwd muted" aria-hidden="true">›</span>
  </button>

  <label class="add" onpaste={onPaste}>
    <span class="small muted">{t(lang, "relay.paste")}</span>
    <div class="row-input">
      <input class="field mono" dir="ltr" spellcheck="false" autocomplete="off" placeholder="dvr://" bind:value={draft} />
      <button class="btn" type="button" onclick={() => add()}>{t(lang, "action.add")}</button>
    </div>
  </label>

  <button class="help card" type="button" onclick={() => void openHelp()}>
    <Icon name="servers" size={22} />
    <span class="name">
      <span class="small">{t(lang, "relay.webTitle")}</span>
      <span class="caption muted">{t(lang, "relay.webHint")}</span>
    </span>
    <span class="chev-fwd muted" aria-hidden="true">›</span>
  </button>

  {#if relayAd && !homeHadRelayAd}
    <div class="ad-dock">
      <AdSlot ad={relayAd} />
    </div>
  {/if}
</section>

{#if catalogOpen}
  <div class="sheet" role="dialog" aria-label={t(lang, "relay.ours")}>
    <button class="backdrop" aria-label={t(lang, "action.back")} onclick={() => (catalogOpen = false)}></button>
    <div class="panel card">
      <header class="sheet-head">
        <h2 class="title">{t(lang, "relay.ours")}</h2>
      </header>
      {#if catalog.length === 0}
        <div class="empty">
          <Icon name="servers" size={36} />
          <p class="small muted">{t(lang, "relay.empty")}</p>
        </div>
      {:else}
        <ul class="list">
          {#each catalog as r (r.id)}
            <ListRow title={r.name} meta={[r.country || "", badge(r)].filter(Boolean).join(" · ")}>
              {#snippet leading()}<Flag cc={r.country} />{/snippet}
              {#snippet trailing()}
                <span class="pill caption" class:ok={r.health === "ok"} class:bad={r.health !== "ok"}>
                  {healthLabel(r.health)}
                </span>
              {/snippet}
            </ListRow>
          {/each}
        </ul>
      {/if}
    </div>
  </div>
{/if}

{#if privateOpen}
  <div class="sheet" role="dialog" aria-label={t(lang, "relay.privateTitle")}>
    <button class="backdrop" aria-label={t(lang, "action.back")} onclick={() => (privateOpen = false)}></button>
    <div class="panel card">
      <header class="sheet-head">
        <h2 class="title">{t(lang, "relay.privateTitle")}</h2>
      </header>
      {#if privateRelays.length === 0}
        <div class="empty">
          <Icon name="servers" size={36} />
          <p class="small muted">{t(lang, "relay.privateEmpty")}</p>
        </div>
      {:else}
        <ul class="list">
          {#each privateRelays as r (r.id)}
            <ListRow
              title={r.name}
              meta={[badge(r), healthLabel(r.health)].filter(Boolean).join(" · ")}
              ondelete={() => void app.removeRelay(r.id)}
            >
              {#snippet leading()}<Flag cc={r.country} />{/snippet}
              {#snippet trailing()}
                {#if r.invite}
                  <button
                    class="btn icon"
                    type="button"
                    aria-label={t(lang, "action.copy")}
                    onclick={() => void copyInvite(r)}
                  >
                    <Icon name="copy" size={18} />
                  </button>
                {/if}
              {/snippet}
            </ListRow>
          {/each}
        </ul>
      {/if}
    </div>
  </div>
{/if}

<style>
  .page {
    display: flex; flex-direction: column; gap: var(--dot-space-4);
    min-height: 100%;
    padding: var(--dot-space-5) var(--dot-space-4) var(--dot-space-4);
    background:
      radial-gradient(70% 40% at 100% 0%, color-mix(in srgb, var(--dot-fg) 4%, transparent), transparent 65%);
  }
  .ad-dock { margin-top: auto; padding-top: var(--dot-space-3); }
  .head { display: flex; align-items: center; gap: var(--dot-space-2); }
  .server {
    display: flex; align-items: center; gap: var(--dot-space-3); width: 100%;
    min-height: 60px; padding: var(--dot-space-3) var(--dot-space-4);
    background: var(--dot-surface); border: 1px solid var(--dot-border); text-align: start; cursor: pointer;
  }
  .server:hover { background: var(--dot-surface-2); }
  .help {
    display: flex; align-items: center; gap: var(--dot-space-3); width: 100%;
    padding: var(--dot-space-3) var(--dot-space-4); text-align: start; cursor: pointer;
    background: var(--dot-surface); border: 1px solid var(--dot-border); color: inherit;
  }
  .help:hover { background: var(--dot-surface-2); }
  .count {
    flex: none; display: inline-flex; align-items: center; justify-content: center;
    min-width: 36px; height: 28px; padding: 0 var(--dot-space-2); box-sizing: border-box;
    border: 1px solid var(--dot-border); border-radius: var(--dot-radius-pill);
    font-size: 13px; font-variant-numeric: tabular-nums;
  }
  .name { flex: 1; display: flex; flex-direction: column; min-width: 0; gap: 1px; }
  .add { display: flex; flex-direction: column; gap: var(--dot-space-2); }
  .row-input { display: flex; gap: var(--dot-space-2); align-items: center; }
  .row-input .field { flex: 1; min-width: 0; height: 48px; }
  .row-input .btn { flex: none; min-width: 4.5rem; height: 48px; }
  .sheet { position: fixed; inset: 0; z-index: 80; display: flex; align-items: flex-end; justify-content: center; }
  .backdrop { position: absolute; inset: 0; background: rgba(0,0,0,0.4); border: 0; backdrop-filter: blur(2px); }
  .panel {
    position: relative; width: min(680px, 100%); max-height: 72vh; overflow: auto;
    border-radius: var(--dot-radius-lg) var(--dot-radius-lg) 0 0; padding: 0;
    box-shadow: var(--dot-shadow-menu);
    animation: rise 220ms var(--dot-ease);
  }
  @keyframes rise {
    from { transform: translateY(12px); opacity: 0.6; }
    to { transform: none; opacity: 1; }
  }
  .sheet-head {
    display: flex; align-items: center; gap: var(--dot-space-3);
    padding: var(--dot-space-3) var(--dot-space-4);
    border-bottom: 1px solid var(--dot-border);
    position: sticky; top: 0; background: var(--dot-surface); z-index: 1;
  }
  .title { margin: 0; font: 600 15px / 20px var(--dot-font-sans); letter-spacing: -0.01em; }
  .list { list-style: none; margin: 0; padding: 0; }
  .pill {
    flex: none; padding: 2px 8px; border-radius: var(--dot-radius-pill);
    border: 1px solid var(--dot-border); color: var(--dot-fg-muted);
  }
  .pill.ok { color: var(--dot-signal-fg); border-color: color-mix(in srgb, var(--dot-signal) 45%, var(--dot-border)); }
  .pill.bad { color: var(--dot-danger); border-color: color-mix(in srgb, var(--dot-danger) 35%, var(--dot-border)); }
  .icon { padding: 0 var(--dot-space-2); min-height: 36px; min-width: 36px; }
  .empty {
    display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: var(--dot-space-2); padding: var(--dot-space-8) var(--dot-space-4);
    color: var(--dot-fg-muted); text-align: center;
  }
  .empty p { margin: 0; }
  @media (prefers-reduced-motion: reduce) {
    .panel { animation: none; }
  }
</style>
