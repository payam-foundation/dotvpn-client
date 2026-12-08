<script lang="ts">
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { digits, formatBytes } from "../lib/format";
  import { t } from "../lib/i18n";
  import Icon from "../components/Icon.svelte";
  import Problem from "../components/Problem.svelte";

  const PREMIUM_URL = "https://dotvpn.org/premium";

  const lang = $derived(app.lang);
  const a = $derived(app.account);
  const hasAccount = $derived(!!(a.name && a.name.trim()));

  const showMetered = $derived(hasAccount && (a.quotaLimit ?? 0) > 0);
  const usageFraction = $derived.by(() => {
    if (!showMetered || !a.quotaLimit) return 0;
    const used = Math.max(0, a.quotaUsed ?? a.quotaLimit - (a.quotaRemaining ?? 0));
    return Math.min(1, used / a.quotaLimit);
  });
  const usageText = $derived.by(() => {
    if (!showMetered) return t(lang, "account.unlimited");
    const left = Math.max(0, a.quotaRemaining ?? a.quotaLimit - (a.quotaUsed ?? 0));
    return t(lang, "account.remaining", { amount: formatBytes(left, lang) });
  });

  const resetDays = $derived.by(() => {
    if (!a.quotaReset) return "";
    const ms = Date.parse(a.quotaReset) - app.now;
    if (!Number.isFinite(ms)) return "";
    const days = Math.max(0, Math.ceil(ms / 86_400_000));
    return t(lang, "account.resetIn", { n: digits(days, lang) });
  });

  const planEnd = $derived.by(() => {
    if (!a.expires) return "";
    const left = a.expires * 1000 - app.now;
    if (left < 0) return t(lang, "account.ended");
    const days = Math.ceil(left / 86_400_000);
    return t(lang, "account.endsIn", { n: digits(days, lang) });
  });

  const planLine = $derived.by(() => {
    if (!hasAccount) return "—";
    const name = a.package?.trim() || "—";
    return planEnd ? t(lang, "account.planOf", { plan: name, end: planEnd }) : name;
  });

  const showUpgrade = $derived.by(() => {
    if (!hasAccount) return false;
    const p = (a.package ?? "").trim().toLowerCase();
    return !p || p === "free" || p === "basic";
  });

  async function logout() {
    if (!(await app.logout())) return;
  }

  function openPremium() {
    void app.run(() => api.openUpdate(PREMIUM_URL));
  }
</script>

<section class="page">
  <header class="head">
    <Icon name="account" size={22} />
    <h1 class="h3">{t(lang, "account.title")}</h1>
  </header>
  <Problem />

  {#if a.disabled}
    <div class="alert danger" role="alert">
      <p class="small danger">{t(lang, "account.disabled")}</p>
    </div>
  {:else if !hasAccount && app.status.configured}
    <div class="alert" role="status">
      <p class="small danger">{t(lang, "account.unavailable")}</p>
    </div>
  {/if}

  <div class="card list">
    <div class="row">
      <span class="caption muted">{t(lang, "account.name")}</span>
      <span class="small value">{a.name?.trim() || "—"}</span>
    </div>
    <div class="row">
      <span class="caption muted">{t(lang, "account.plan")}</span>
      <span class="small value">{planLine}</span>
    </div>
    <div class="row usage">
      <span class="caption muted">{t(lang, showMetered ? "account.usage" : "account.quota")}</span>
      <span class="usage-end">
        {#if showMetered}
          <span class="ring" style="--p: {usageFraction}" aria-hidden="true"></span>
        {/if}
        <span class="small value">{hasAccount ? usageText : "—"}</span>
      </span>
      {#if resetDays}<span class="caption muted reset">{resetDays}</span>{/if}
    </div>
    <div class="row">
      <span class="caption muted">{t(lang, "account.devices")}</span>
      <span class="small value">
        {#if !hasAccount}
          —
        {:else}
          {t(lang, "account.devicesOf", {
            used: digits(Math.max(0, a.devicesUsed ?? 0), lang),
            max: (a.maxDevices ?? 0) > 0 ? digits(a.maxDevices, lang) : "∞",
          })}
        {/if}
      </span>
    </div>
  </div>

  {#if showUpgrade}
    <button class="btn primary block" onclick={openPremium}>{t(lang, "account.upgrade")}</button>
  {/if}
  <div class="actions">
    <button class="btn quiet grow" onclick={logout} disabled={!app.status.configured}>{t(lang, "account.logout")}</button>
    <button
      class="btn primary grow"
      onclick={() => {
        app.error = null;
        app.view = "invite";
      }}
    >
      {t(lang, app.status.configured ? "account.replace" : "action.import")}
    </button>
  </div>

  <p class="mono muted ver">{t(lang, "about.version")} <bdi>{app.info.version}</bdi></p>
</section>

<style>
  .page {
    display: flex; flex-direction: column; gap: var(--dot-space-4);
    padding: var(--dot-space-5) var(--dot-space-4) var(--dot-space-4);
    background:
      radial-gradient(70% 40% at 0% 0%, color-mix(in srgb, var(--dot-fg) 4%, transparent), transparent 65%);
  }
  .head { display: flex; align-items: center; gap: var(--dot-space-2); }
  .alert {
    padding: var(--dot-space-3) var(--dot-space-4);
    border: 1px solid color-mix(in srgb, var(--dot-danger) 35%, var(--dot-border));
    border-radius: var(--dot-radius-md);
    background: color-mix(in srgb, var(--dot-danger) 8%, var(--dot-surface));
  }
  .alert p { margin: 0; }
  .list { display: flex; flex-direction: column; padding: 0; overflow: hidden; }
  .row {
    display: flex; align-items: center; justify-content: space-between; gap: var(--dot-space-3);
    padding: var(--dot-space-3) var(--dot-space-4); border-bottom: 1px solid var(--dot-border);
  }
  .row:last-child { border-bottom: 0; }
  .row.usage { flex-wrap: wrap; }
  .value { text-align: end; }
  .usage-end { display: inline-flex; align-items: center; gap: var(--dot-space-2); }
  .reset { width: 100%; text-align: end; }
  .ring {
    --p: 0;
    width: 28px; height: 28px; border-radius: 50%; flex: none;
    background:
      conic-gradient(var(--dot-fg) calc(var(--p) * 1turn), var(--dot-border) 0);
    mask: radial-gradient(farthest-side, transparent calc(100% - 3px), #000 calc(100% - 2.5px));
    -webkit-mask: radial-gradient(farthest-side, transparent calc(100% - 3px), #000 calc(100% - 2.5px));
  }
  .actions { display: flex; gap: var(--dot-space-2); }
  .grow { flex: 1; }
  .ver { font-size: 12px; text-align: center; margin: 0; }
</style>
