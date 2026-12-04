<script lang="ts">
  import { api } from "../lib/api";
  import { app, type SettingsPage } from "../lib/app.svelte";
  import { t } from "../lib/i18n";
  import { parseEntries } from "../lib/validate";
  import type { Lang, ReportView, Theme } from "../lib/types";
  import Icon from "../components/Icon.svelte";
  import Problem from "../components/Problem.svelte";
  import Segmented from "../components/Segmented.svelte";
  import Toggle from "../components/Toggle.svelte";

  const lang = $derived(app.lang);
  const s = $derived(app.settings);
  const page = $derived(app.settingsPage);
  let dns = $state("");
  let routeDraft = $state("");
  let routeErr = $state("");
  let flash = $state("");

  const carriers = ["h3", "h2", "cdnws", "webtunnel", "snowflake"] as const;

  const presetMeta: Record<string, string> = {
    cloudflare: "1.1.1.1",
    google: "8.8.8.8",
    quad9: "9.9.9.9",
  };

  $effect(() => {
    dns = app.settings.dns;
  });

  let win = $state(60);
  let note = $state("");
  let preview = $state("");
  let showPreview = $state(false);
  let built = $state<ReportView | null>(null);

  async function viewContents() {
    if (showPreview) {
      showPreview = false;
      return;
    }
    const out: { v?: ReportView } = {};
    if (!(await app.run(async () => void (out.v = await api.buildReport(win, note, true))))) return;
    preview = out.v?.preview ?? "";
    showPreview = true;
  }

  async function createReport() {
    const out: { v?: ReportView } = {};
    if (!(await app.run(async () => void (out.v = await api.buildReport(win, note, false))))) return;
    built = out.v ?? null;
    if (built) await app.run(() => api.revealReport(built!.id));
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      flash = "report.copied";
    } catch {
      /* clipboard denied; nothing else to do */
    }
  }

  function closeReport() {
    if (built) void api.discardReport(built.id);
    built = null;
    preview = "";
    note = "";
    showPreview = false;
    app.reportOpen = false;
  }

  async function setPreset(preset: string) {
    const patch: Parameters<typeof app.saveSettings>[0] = { dnsPreset: preset };
    if (preset === "custom") patch.dns = dns || s.dns;
    await app.saveSettings(patch);
  }

  function toggleCarrier(kind: string) {
    const cur = new Set(s.carriers ?? []);
    if (cur.size === 0) {
      for (const k of carriers) if (k !== kind) cur.add(k);
    } else if (cur.has(kind)) {
      cur.delete(kind);
    } else {
      cur.add(kind);
    }
    const next = [...cur];
    void app.saveSettings({ carriers: next.length === carriers.length ? [] : next });
  }

  function carrierOn(kind: string): boolean {
    const c = s.carriers ?? [];
    return c.length === 0 || c.includes(kind);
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
  ];
  const presets = ["system", "cloudflare", "google", "quad9", "custom"] as const;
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

  {#if app.reportOpen}
    <div class="card report" role="dialog" aria-label={t(lang, "report.title")}>
      <h2 class="small">{t(lang, "report.title")}</h2>
      {#if built}
        <p class="small">{t(lang, "report.steps", { id: built.id, address: built.address })}</p>
        <div class="row-input">
          <button class="btn quiet" onclick={() => copy(built!.address)}>{t(lang, "report.copyAddress")}</button>
          <button class="btn quiet" onclick={() => copy(built!.armor ?? "")}>{t(lang, "report.copyArmor")}</button>
        </div>
      {:else}
        <div class="pick">
          <span class="small">{t(lang, "report.window")}</span>
          <Segmented
            value={String(win)}
            options={[{ value: "30", label: t(lang, "report.w30") }, { value: "60", label: t(lang, "report.w60") }]}
            label={t(lang, "report.window")}
            onchange={(v) => ((win = Number(v)), (showPreview = false))}
          />
        </div>
        <label class="add">
          <span class="caption muted">{t(lang, "report.note")}</span>
          <textarea class="field" rows="3" maxlength="1024" bind:value={note} onchange={() => (showPreview = false)}></textarea>
        </label>
        <button class="btn quiet" onclick={viewContents}>{t(lang, showPreview ? "report.hide" : "report.view")}</button>
        {#if showPreview}<pre class="mono preview" dir="ltr">{preview}</pre>{/if}
        <p class="caption muted">{t(lang, "report.consent")}</p>
        <button class="btn block" onclick={createReport}>{t(lang, "report.create")}</button>
      {/if}
      <button class="btn quiet" onclick={closeReport}>{t(lang, "report.close")}</button>
    </div>
  {/if}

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
        <Segmented value={lang} options={langs} label={t(lang, "settings.language")} onchange={(v) => app.setLang(v)} />
      </div>
      <hr />
      <div class="pick">
        <span class="small">{t(lang, "settings.theme")}</span>
        <Segmented value={app.prefs.theme} options={themes} label={t(lang, "settings.theme")} onchange={(v) => app.setTheme(v)} />
      </div>
    </div>
    {#if app.info.trayHidden}<p class="caption warning">{t(lang, "settings.noTray")}</p>{/if}
    <div class="card actions">
      <button class="btn quiet block" onclick={() => (app.reportOpen = true)}>{t(lang, "report.title")}</button>
      <p class="caption muted">{t(lang, "report.hint")}</p>
    </div>
  {:else if page === "connection"}
    <div class="card">
      <Toggle checked={s.fullTunnel} label={t(lang, "settings.fullTunnel")} hint={t(lang, "settings.fullTunnelHint")} disabled={s.killSwitch} onchange={(v) => app.saveSettings({ fullTunnel: v })} />
      <hr />
      <Toggle checked={s.killSwitch} label={t(lang, "settings.killSwitch")} hint={t(lang, "settings.killSwitchHint")} onchange={(v) => app.saveSettings({ killSwitch: v })} />
      <hr />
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
  {:else if page === "dns"}
    <div class="card">
      <label class="dns">
        <span class="small">{t(lang, "settings.dnsPreset")}</span>
        <select
          class="field select"
          aria-label={t(lang, "settings.dnsPreset")}
          value={s.dnsPreset || "cloudflare"}
          onchange={(e) => void setPreset((e.currentTarget as HTMLSelectElement).value)}
        >
          {#each presets as p}
            <option value={p}>{presetLabel(p)}</option>
          {/each}
        </select>
      </label>
      {#if (s.dnsPreset || "cloudflare") === "custom"}
        <hr />
        <label class="dns">
          <span class="small">{t(lang, "settings.dns")}</span>
          <input
            class="field mono" dir="ltr" spellcheck="false" autocomplete="off" bind:value={dns}
            onchange={() => dns !== s.dns && app.saveSettings({ dns, dnsPreset: "custom" })}
          />
          <span class="caption muted">{t(lang, "settings.dnsHint")}</span>
        </label>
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
          <button class="btn" onclick={addRoute}>{t(lang, "action.add")}</button>
        </div>
      </label>
      {#if routeErr}<p class="small danger">{t(lang, routeErr)}</p>{/if}
    </div>
    <div class="group">
      {#if s.directDomains.length === 0 && s.directCidrs.length === 0}
        <p class="small muted">{t(lang, "routing.empty")}</p>
      {:else}
        <ul class="card list">
          {#each s.directDomains as d}
            <li class="route">
              <span class="mono small">{d}</span>
              <button class="btn quiet" aria-label="{t(lang, 'action.remove')} {d}" onclick={() => removeRoute("domain", d)}>{t(lang, "action.remove")}</button>
            </li>
          {/each}
          {#each s.directCidrs as c}
            <li class="route">
              <span class="mono small">{c}</span>
              <button class="btn quiet" aria-label="{t(lang, 'action.remove')} {c}" onclick={() => removeRoute("cidr", c)}>{t(lang, "action.remove")}</button>
            </li>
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
  .subnav { display: flex; gap: var(--dot-space-2); flex-wrap: wrap; }
  .sub {
    padding: 6px var(--dot-space-3); border: 1px solid var(--dot-border); border-radius: var(--dot-radius-pill);
    background: none; color: var(--dot-fg-muted); font: inherit;
    transition: color var(--dot-dur-fast) var(--dot-ease), border-color var(--dot-dur-fast) var(--dot-ease), background var(--dot-dur-fast) var(--dot-ease);
  }
  .sub[aria-selected="true"] { color: var(--dot-fg); border-color: var(--dot-fg); background: color-mix(in srgb, var(--dot-fg) 4%, transparent); }
  hr { margin: 0; border: 0; border-top: 1px solid var(--dot-border); }
  .dns, .pick { display: flex; flex-direction: column; gap: var(--dot-space-2); padding: var(--dot-space-3) var(--dot-space-4); }
  .block { display: flex; flex-direction: column; gap: var(--dot-space-1); padding: var(--dot-space-3) var(--dot-space-4); }
  .add { display: flex; flex-direction: column; gap: var(--dot-space-2); margin-top: var(--dot-space-2); }
  .chips { display: flex; flex-wrap: wrap; gap: var(--dot-space-2); margin-top: var(--dot-space-2); }
  .chip {
    padding: 4px 10px; border: 1px solid var(--dot-border); border-radius: var(--dot-radius-pill);
    background: none; color: var(--dot-fg-muted); font: inherit; font-family: var(--dot-font-mono); font-size: 12px;
  }
  .chip.on { color: var(--dot-fg); border-color: var(--dot-fg); }
  .report { display: flex; flex-direction: column; gap: var(--dot-space-3); padding: var(--dot-space-4); }
  .preview { max-height: 200px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; font-size: 12px; margin: 0; }
  .actions { padding: var(--dot-space-4); }
  .group { display: flex; flex-direction: column; gap: var(--dot-space-2); }
  .select {
    appearance: none;
    background-image: linear-gradient(45deg, transparent 50%, var(--dot-fg-muted) 50%), linear-gradient(135deg, var(--dot-fg-muted) 50%, transparent 50%);
    background-position: calc(100% - 18px) calc(50% - 2px), calc(100% - 12px) calc(50% - 2px);
    background-size: 6px 6px, 6px 6px;
    background-repeat: no-repeat;
    padding-inline-end: 36px;
  }
  :global([dir="rtl"]) .select {
    background-position: 12px calc(50% - 2px), 18px calc(50% - 2px);
    padding-inline-end: var(--dot-space-3);
    padding-inline-start: 36px;
  }
  .row-input { display: flex; gap: var(--dot-space-2); }
  .row-input .field { flex: 1; }
  .list { list-style: none; margin: 0; padding: 0; }
  .route {
    display: flex; align-items: center; justify-content: space-between; gap: var(--dot-space-3);
    min-height: 48px; padding: var(--dot-space-2) var(--dot-space-4); border-top: 1px solid var(--dot-border);
  }
  .route:first-child { border-top: 0; }
</style>
