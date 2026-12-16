<script lang="ts">
  import { app, type SettingsPage } from "../lib/app.svelte";
  import { t } from "../lib/i18n";
  import { isDNS, parseEntries } from "../lib/validate";
  import type { Lang, Theme } from "../lib/types";
  import Icon from "../components/Icon.svelte";
  import ListRow from "../components/ListRow.svelte";
  import MenuSelect from "../components/MenuSelect.svelte";
  import Problem from "../components/Problem.svelte";
  import Segmented from "../components/Segmented.svelte";
  import Toggle from "../components/Toggle.svelte";

  const lang = $derived(app.lang);
  const s = $derived(app.settings);
  const page = $derived(app.settingsPage);
  let dns = $state("");
  let dnsErr = $state("");
  let routeDraft = $state("");
  let routeErr = $state("");
  let flash = $state("");
  let proxyPort = $state("1080");
  let proxyErr = $state("");

  const carriers = ["h3", "h2", "cdnws", "webtunnel", "snowflake"] as const;

  const presetMeta: Record<string, string> = {
    cloudflare: "1.1.1.1",
    google: "8.8.8.8",
    quad9: "9.9.9.9",
  };

  const proxyAddr = $derived(`127.0.0.1:${proxyPort || "1080"}`);

  $effect(() => {
    dns = app.settings.dns;
  });

  $effect(() => {
    const listen = app.settings.listen || "127.0.0.1:1080";
    const parts = listen.split(":");
    proxyPort = parts[parts.length - 1] || "1080";
  });

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      flash = "report.copied";
    } catch {
      /* clipboard denied */
    }
  }

  async function setPreset(preset: string) {
    dnsErr = "";
    const patch: Parameters<typeof app.saveSettings>[0] = { dnsPreset: preset };
    if (preset === "custom") patch.dns = dns || s.dns;
    await app.saveSettings(patch);
  }

  async function saveDns() {
    const v = dns.trim();
    if (!isDNS(v)) {
      dnsErr = "settings.dnsInvalid";
      return;
    }
    dnsErr = "";
    dns = v;
    await app.saveSettings({ dns: v, dnsPreset: "custom" });
  }

  function effectiveCarriers(): string[] {
    const c = s.carriers ?? [];
    return c.length === 0 ? [...carriers] : carriers.filter((k) => c.includes(k));
  }

  function toggleCarrier(kind: string) {
    const cur = new Set(effectiveCarriers());
    if (cur.has(kind)) {
      if (cur.size <= 1) return;
      cur.delete(kind);
    } else {
      cur.add(kind);
    }
    void app.saveSettings({ carriers: carriers.filter((k) => cur.has(k)) });
  }

  function carrierOn(kind: string): boolean {
    return effectiveCarriers().includes(kind);
  }

  async function addRoute() {
    const { ok, bad } = parseEntries(routeDraft);
    if (ok.length === 0) {
      routeErr = "routing.invalid";
      return;
    }
    routeErr = bad.length ? "routing.partial" : "";
    routeDraft = bad.join("\n");
    const domains = new Set(s.directDomains);
    const cidrs = new Set(s.directCidrs);
    for (const p of ok) {
      if (p.kind === "domain") domains.add(p.value);
      else cidrs.add(p.value);
    }
    await app.saveSettings({ directDomains: [...domains], directCidrs: [...cidrs] });
  }

  async function removeRoute(kind: "domain" | "cidr", value: string) {
    if (kind === "domain") {
      await app.saveSettings({ directDomains: s.directDomains.filter((x) => x !== value) });
    } else {
      await app.saveSettings({ directCidrs: s.directCidrs.filter((x) => x !== value) });
    }
  }

  async function saveProxyPort() {
    proxyErr = "";
    const n = Number(proxyPort);
    if (!Number.isInteger(n) || n < 1 || n > 65535) {
      proxyErr = "settings.proxyPortInvalid";
      return;
    }
    const listen = `127.0.0.1:${n}`;
    const prev = app.error;
    await app.saveSettings({ listen });
    if (app.error?.code === "port_busy") {
      proxyErr = "settings.proxyPortBusy";
      app.error = prev;
      const cur = (s.listen || "127.0.0.1:1080").split(":").pop() || "1080";
      proxyPort = cur;
    }
  }

  function presetLabel(p: string): string {
    const name = t(lang, `dns.${p}`);
    if (p === "system") {
      const ip = s.systemDns?.trim();
      return ip ? `${name} (${ip})` : name;
    }
    if (p === "custom") return name;
    const ip = presetMeta[p];
    return ip ? `${name} (${ip})` : name;
  }

  const themes = $derived<{ value: Theme; label: string }[]>(
    (["system", "light", "dark"] as const).map((v) => ({ value: v, label: t(lang, `theme.${v}`) })),
  );
  const langs: { value: Lang; label: string }[] = [
    { value: "en", label: "English" },
    { value: "fa", label: "فارسی" },
  ];
  const pages: { id: SettingsPage; key: string }[] = [
    { id: "app", key: "settings.app" },
    { id: "connection", key: "settings.connection" },
    { id: "dns", key: "settings.dnsPage" },
    { id: "bypass", key: "settings.bypass" },
    { id: "routing", key: "settings.routing" },
  ];
  const presets = ["system", "cloudflare", "google", "quad9", "custom"] as const;
  const dnsOptions = $derived(presets.map((p) => ({ value: p, label: presetLabel(p) })));
  const bypassItems = $derived([
    ...s.directDomains.map((d) => ({ kind: "domain" as const, value: d })),
    ...s.directCidrs.map((c) => ({ kind: "cidr" as const, value: c })),
  ]);
</script>

<section class="page">
  <header class="head">
    <Icon name="settings" size={22} />
    <h1 class="h3">{t(lang, "settings.title")}</h1>
  </header>
  <div class="subnav" role="tablist" aria-label={t(lang, "settings.title")}>
    {#each pages as p}
      <button role="tab" aria-selected={page === p.id} class="sub" onclick={() => (app.settingsPage = p.id)}>{t(lang, p.key)}</button>
    {/each}
  </div>
  <Problem />
  {#if flash}<p class="small" role="status">{t(lang, flash)}</p>{/if}

  {#if page === "app"}
    <div class="card">
      <Toggle checked={app.prefs.startAtLogin} label={t(lang, "settings.startAtLogin")} onchange={(v) => app.savePrefs({ startAtLogin: v })} />
      <hr />
      <Toggle checked={app.prefs.startMinimized} label={t(lang, "settings.startMinimized")} disabled={app.info.trayHidden} onchange={(v) => app.savePrefs({ startMinimized: v })} />
      <hr />
      <Toggle
        checked={!!s.crashReporting}
        label={t(lang, "settings.crashReporting")}
        hint={t(lang, "settings.crashReportingHint")}
        onchange={(v) => app.saveSettings({ crashReporting: v })}
      />
      <hr />
      <div class="pick">
        <span class="small">{t(lang, "settings.language")}</span>
        <MenuSelect value={lang} options={langs} label={t(lang, "settings.language")} onchange={(v) => app.setLang(v as Lang)} />
      </div>
      <hr />
      <div class="pick">
        <span class="small">{t(lang, "settings.theme")}</span>
        <Segmented value={app.prefs.theme} options={themes} label={t(lang, "settings.theme")} onchange={(v) => app.setTheme(v)} />
      </div>
    </div>
    {#if app.info.trayHidden}<p class="caption warning">{t(lang, "settings.noTray")}</p>{/if}
    <button class="card report-entry" type="button" onclick={() => { app.error = null; app.view = "netcheck"; app.netcheckOpen = true; }}>
      <span class="name">
        <span class="small">{t(lang, "netcheck.title")}</span>
        <span class="caption muted">{t(lang, "netcheck.entryHint")}</span>
      </span>
      <span class="chev-fwd muted" aria-hidden="true">›</span>
    </button>
    <button class="card report-entry" type="button" onclick={() => { app.error = null; app.reportOpen = true; }}>
      <span class="name">
        <span class="small">{t(lang, "report.title")}</span>
        <span class="caption muted">{t(lang, "report.entryHint")}</span>
      </span>
      <span class="chev-fwd muted" aria-hidden="true">›</span>
    </button>
  {:else if page === "connection"}
    <div class="card">
      <Toggle checked={s.useRelays} label={t(lang, "settings.useRelays")} hint={t(lang, "settings.useRelaysHint")} onchange={(v) => app.saveSettings({ useRelays: v })} />
      <hr />
      <Toggle checked={s.shaping} label={t(lang, "settings.shaping")} hint={t(lang, "settings.shapingHint")} onchange={(v) => app.saveSettings({ shaping: v })} />
      <hr />
      <Toggle checked={s.fragment} label={t(lang, "settings.fragment")} hint={t(lang, "settings.fragmentHint")} onchange={(v) => app.saveSettings({ fragment: v })} />
    </div>
    <div class="card block">
      <span class="small">{t(lang, "settings.carriers")}</span>
      <span class="caption muted">{t(lang, "settings.carriersHint")}</span>
      <div class="chips">
        {#each carriers as k}
          <button class="chip" class:on={carrierOn(k)} aria-pressed={carrierOn(k)} onclick={() => toggleCarrier(k)}>{k}</button>
        {/each}
      </div>
    </div>
  {:else if page === "routing"}
    <div class="card">
      <Toggle
        checked={s.fullTunnel}
        label={t(lang, "settings.fullTunnel")}
        hint={t(lang, "settings.fullTunnelHint")}
        onchange={(v) => app.saveSettings({ fullTunnel: v })}
      />
    </div>
    <div class="card">
      <Toggle
        checked={s.killSwitch}
        label={t(lang, "settings.killSwitch")}
        hint={t(lang, "settings.killSwitchHint")}
        onchange={(v) => app.saveSettings({ killSwitch: v })}
      />
    </div>
    {#if !s.fullTunnel}
      <div class="card block">
        <span class="small">{t(lang, "settings.proxyTitle")}</span>
        <span class="caption muted">{t(lang, "settings.proxyHint")}</span>
        <div class="row-input proxy">
          <input class="field mono host" dir="ltr" readonly tabindex="-1" value="127.0.0.1" aria-label={t(lang, "settings.proxyHost")} />
          <input
            class="field mono port"
            dir="ltr"
            inputmode="numeric"
            spellcheck="false"
            autocomplete="off"
            aria-label={t(lang, "settings.proxyPort")}
            bind:value={proxyPort}
            onchange={() => void saveProxyPort()}
            onkeydown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void saveProxyPort();
              }
            }}
          />
          <button class="btn" type="button" onclick={() => copy(proxyAddr)}>{t(lang, "settings.proxyCopy")}</button>
        </div>
        {#if proxyErr}<p class="small danger">{t(lang, proxyErr)}</p>{/if}
      </div>
    {/if}
  {:else if page === "dns"}
    <div class="card">
      <div class="pick">
        <span class="small">{t(lang, "settings.dnsPreset")}</span>
        <MenuSelect
          value={s.dnsPreset || "cloudflare"}
          options={dnsOptions}
          label={t(lang, "settings.dnsPreset")}
          onchange={(v) => void setPreset(v)}
        />
      </div>
      {#if (s.dnsPreset || "cloudflare") === "custom"}
        <div class="dns-row">
          <input
            class="field mono"
            dir="ltr"
            spellcheck="false"
            autocomplete="off"
            aria-label={t(lang, "settings.dns")}
            placeholder={t(lang, "settings.dnsHint")}
            bind:value={dns}
            onkeydown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void saveDns();
              }
            }}
          />
          <button class="btn" type="button" disabled={!dns.trim()} onclick={() => void saveDns()}>{t(lang, "action.done")}</button>
        </div>
        {#if dnsErr}<p class="small danger dns-err">{t(lang, dnsErr)}</p>{/if}
      {/if}
      <hr />
      <Toggle checked={s.doh} label={t(lang, "settings.doh")} hint={t(lang, "settings.dohHint")} onchange={(v) => app.saveSettings({ doh: v })} />
    </div>
  {:else}
    <div class="card block">
      <span class="small">{t(lang, "routing.title")}</span>
      <span class="caption muted">{t(lang, "routing.body")}</span>
      <label class="add">
        <span class="caption muted">{t(lang, "routing.add")}</span>
        <div class="row-input">
          <input
            class="field mono"
            dir="ltr"
            spellcheck="false"
            autocomplete="off"
            aria-label={t(lang, "routing.add")}
            placeholder={t(lang, "routing.placeholder")}
            bind:value={routeDraft}
            onkeydown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void addRoute();
              }
            }}
            onpaste={(e) => {
              const text = e.clipboardData?.getData("text") ?? "";
              if (!/[\n\r,;]/.test(text)) return;
              e.preventDefault();
              routeDraft = text;
              void addRoute();
            }}
          />
          <button class="btn" type="button" onclick={addRoute}>{t(lang, "action.add")}</button>
        </div>
      </label>
      {#if routeErr}<p class="small danger">{t(lang, routeErr)}</p>{/if}
    </div>
    <div class="group">
      {#if bypassItems.length === 0}
        <div class="card empty">
          <p class="small muted">{t(lang, "routing.empty")}</p>
        </div>
      {:else}
        <ul class="card list">
          {#each bypassItems as item (item.kind + item.value)}
            <ListRow
              title={item.value}
              deleteLabel={t(lang, "action.remove")}
              ondelete={() => removeRoute(item.kind, item.value)}
            />
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
</section>

<style>
  .page {
    display: flex; flex-direction: column; gap: var(--dot-space-4);
    padding: var(--dot-space-5) var(--dot-space-4) var(--dot-space-4);
    background:
      radial-gradient(70% 40% at 100% 0%, color-mix(in srgb, var(--dot-fg) 4%, transparent), transparent 65%);
  }
  .head { display: flex; align-items: center; gap: var(--dot-space-2); }
  .subnav {
    display: flex; flex-wrap: nowrap; gap: 6px; width: 100%; overflow-x: auto;
  }
  .sub {
    flex: 0 0 auto; padding: 5px 12px; border: 1px solid var(--dot-border); border-radius: var(--dot-radius-pill);
    background: none; color: var(--dot-fg-muted); font: inherit; font-size: 12px; line-height: 1.2;
    white-space: nowrap; text-align: center;
    transition: color var(--dot-dur-fast) var(--dot-ease), border-color var(--dot-dur-fast) var(--dot-ease), background var(--dot-dur-fast) var(--dot-ease);
  }
  .sub[aria-selected="true"] { color: var(--dot-fg); border-color: var(--dot-fg); background: color-mix(in srgb, var(--dot-fg) 4%, transparent); }
  hr { margin: 0; border: 0; border-top: 1px solid var(--dot-border); }
  .pick { display: flex; flex-direction: column; gap: var(--dot-space-2); padding: var(--dot-space-3) var(--dot-space-4); }
  .dns-row {
    display: flex; gap: var(--dot-space-2); align-items: center;
    padding: 12px var(--dot-space-4) 20px;
  }
  .dns-row .field { flex: 1; min-width: 0; }
  .dns-row .btn { flex: none; min-width: 4.5rem; height: 48px; }
  .dns-err { margin: 0; padding: 0 var(--dot-space-4) var(--dot-space-3); }
  .block { display: flex; flex-direction: column; gap: var(--dot-space-1); padding: var(--dot-space-3) var(--dot-space-4); }
  .add { display: flex; flex-direction: column; gap: var(--dot-space-2); margin-top: var(--dot-space-2); }
  .chips { display: flex; flex-wrap: wrap; gap: var(--dot-space-2); margin-top: var(--dot-space-2); }
  .chip {
    padding: 4px 10px; border: 1px solid var(--dot-border); border-radius: var(--dot-radius-pill);
    background: none; color: var(--dot-fg-muted); font: inherit; font-family: var(--dot-font-mono); font-size: 12px;
  }
  .chip.on { color: var(--dot-fg); border-color: var(--dot-fg); }
  .report-entry {
    display: flex; align-items: center; gap: var(--dot-space-3);
    padding: var(--dot-space-3) var(--dot-space-4); text-align: start; cursor: pointer;
    background: var(--dot-surface); border: 1px solid var(--dot-border); width: 100%;
  }
  .report-entry:hover { background: var(--dot-surface-2); }
  .name { flex: 1; display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .group { display: flex; flex-direction: column; gap: var(--dot-space-2); }
  .empty { padding: var(--dot-space-4); }
  .empty p { margin: 0; }
  .list { list-style: none; margin: 0; padding: 0; overflow: hidden; }
  .row-input { display: flex; gap: var(--dot-space-2); align-items: center; }
  .row-input .field { flex: 1; min-width: 0; height: 48px; }
  .row-input .btn { flex: none; min-width: 4.5rem; height: 48px; }
  .proxy { margin-top: var(--dot-space-2); }
  .proxy .host { flex: 1.2; color: var(--dot-fg-muted); }
  .proxy .port { flex: 0.8; max-width: none; }
</style>
