<script lang="ts">
  import { api, toAppError } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { errorText, t } from "../lib/i18n";
  import type { ReportView } from "../lib/types";
  import Segmented from "./Segmented.svelte";

  const lang = $derived(app.lang);
  let win = $state(60);
  let note = $state("");
  let built = $state<ReportView | null>(null);
  let sendFailed = $state(false);
  let flash = $state("");
  let errMsg = $state("");
  let errDetail = $state("");
  let busy = $state(false);

  async function createReport() {
    sendFailed = false;
    errMsg = "";
    errDetail = "";
    busy = true;
    try {
      built = await api.buildReport(win, note, false);
      void api.flushReports().catch(() => undefined);
      try {
        await api.revealReport(built.id);
      } catch {
        sendFailed = true;
      }
    } catch (e) {
      const err = toAppError(e);
      errMsg = errorText(lang, err.code);
      errDetail = err.message && err.message !== errMsg ? err.message : "";
    } finally {
      busy = false;
    }
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      flash = "report.copied";
    } catch {
      /* clipboard denied */
    }
  }

  function close() {
    // When mail/reveal failed, leave the sealed file for the user to attach.
    if (built && !sendFailed) void api.discardReport(built.id);
    built = null;
    note = "";
    sendFailed = false;
    flash = "";
    errMsg = "";
    errDetail = "";
    busy = false;
    app.reportOpen = false;
  }
</script>

{#if app.reportOpen}
  <div class="sheet" role="dialog" aria-modal="true" aria-label={t(lang, "report.title")}>
    <button class="backdrop" type="button" aria-label={t(lang, "report.close")} onclick={close}></button>
    <div class="panel card">
      <header class="sheet-head">
        <h2 class="title">{t(lang, "report.title")}</h2>
        <button class="btn quiet close" type="button" onclick={close}>{t(lang, "report.close")}</button>
      </header>
      <div class="body">
        <p class="caption muted">{t(lang, "report.hint")}</p>
        {#if flash}<p class="small" role="status">{t(lang, flash)}</p>{/if}
        {#if errMsg}
          <div class="err" role="alert">
            <p class="small danger">{errMsg}</p>
            {#if errDetail}<p class="detail muted">{errDetail}</p>{/if}
          </div>
        {/if}
        {#if built}
          <p class="small">
            {t(lang, sendFailed ? "report.noMail" : "report.steps", { id: built.id, address: built.address })}
          </p>
          <div class="row-input">
            <button class="btn" type="button" onclick={() => copy(built!.address)}>{t(lang, "report.copyAddress")}</button>
            <button class="btn" type="button" onclick={() => copy(built!.armor ?? "")}>{t(lang, "report.copyArmor")}</button>
          </div>
        {:else}
          <div class="pick">
            <span class="small">{t(lang, "report.window")}</span>
            <Segmented
              value={String(win)}
              options={[{ value: "30", label: t(lang, "report.w30") }, { value: "60", label: t(lang, "report.w60") }]}
              label={t(lang, "report.window")}
              onchange={(v) => (win = Number(v))}
            />
          </div>
          <label class="add">
            <span class="caption muted">{t(lang, "report.note")}</span>
            <textarea class="field" rows="3" maxlength="1024" bind:value={note}></textarea>
          </label>
          <button class="btn primary block" type="button" disabled={busy} onclick={createReport}>{t(lang, "report.send")}</button>
        {/if}
      </div>
    </div>
  </div>
{/if}

<style>
  .sheet {
    position: fixed; inset: 0; z-index: 80;
    display: flex; align-items: flex-end; justify-content: center;
  }
  .backdrop {
    position: absolute; inset: 0; background: rgba(0,0,0,0.45); border: 0;
    backdrop-filter: blur(2px);
  }
  .panel {
    position: relative; width: min(680px, 100%); max-height: 78vh; overflow: auto;
    border-radius: var(--dot-radius-lg) var(--dot-radius-lg) 0 0; padding: 0;
    box-shadow: var(--dot-shadow-menu);
    animation: rise 220ms var(--dot-ease);
  }
  @keyframes rise {
    from { transform: translateY(16px); opacity: 0.6; }
    to { transform: none; opacity: 1; }
  }
  .sheet-head {
    display: flex; align-items: center; justify-content: space-between; gap: var(--dot-space-3);
    padding: var(--dot-space-3) var(--dot-space-4);
    border-bottom: 1px solid var(--dot-border);
    position: sticky; top: 0; background: var(--dot-surface); z-index: 1;
  }
  .title { margin: 0; font: 600 15px / 20px var(--dot-font-sans); letter-spacing: -0.01em; }
  .close { height: 36px; min-height: 36px; padding: 0 var(--dot-space-3); }
  .body { display: flex; flex-direction: column; gap: var(--dot-space-3); padding: var(--dot-space-4); }
  .pick, .add { display: flex; flex-direction: column; gap: var(--dot-space-2); }
  .row-input { display: flex; gap: var(--dot-space-2); align-items: stretch; }
  .row-input .btn { flex: 1; min-height: 48px; }
  .err {
    display: flex; flex-direction: column; gap: var(--dot-space-1);
    padding: var(--dot-space-3); border-radius: var(--dot-radius-md);
    border: 1px solid color-mix(in srgb, var(--dot-danger) 35%, var(--dot-border));
    background: color-mix(in srgb, var(--dot-danger) 6%, var(--dot-surface));
  }
  .err p { margin: 0; }
  .detail { font-size: 13px; line-height: 18px; overflow-wrap: anywhere; word-break: break-word; }
  @media (prefers-reduced-motion: reduce) {
    .panel { animation: none; }
  }
</style>
