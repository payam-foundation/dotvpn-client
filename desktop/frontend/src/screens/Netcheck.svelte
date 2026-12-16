<script lang="ts">
  import { onDestroy } from "svelte";
  import Hop from "../components/Hop.svelte";
  import { api, toAppError } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { errorText, t } from "../lib/i18n";
  import type { ReportView } from "../lib/types";

  const lang = $derived(app.lang);
  const st = $derived(app.status);
  const dark = $derived(app.dark);

  type Phase = "idle" | "running" | "done" | "error";
  const steps = ["prepare", "meta", "dns", "control", "carriers", "destinations", "throughput", "finish"] as const;

  let phase = $state<Phase>("idle");
  let stepIdx = $state(0);
  let progress = $state(0);
  let built = $state<ReportView | null>(null);
  let uploaded = $state(false);
  let errMsg = $state("");
  let tick: ReturnType<typeof setInterval> | null = null;
  let startedAt = 0;

  onDestroy(() => stopTick());

  function stopTick() {
    if (tick) clearInterval(tick);
    tick = null;
  }

  // Desktop helper has no step stream. Pace like the real Android OnStep path:
  // early checks finish quickly; carriers / destinations / throughput take longer.
  // Thresholds are cumulative ms; the final "finish" step waits for the RPC.
  const stepAtMs = [0, 800, 1800, 3200, 5000, 22_000, 38_000];

  function startTick() {
    stopTick();
    stepIdx = 0;
    progress = 0.05;
    startedAt = Date.now();
    tick = setInterval(() => {
      const elapsed = Date.now() - startedAt;
      let idx = 0;
      for (let i = 0; i < stepAtMs.length; i++) {
        const at = stepAtMs[i] ?? 0;
        if (elapsed >= at) idx = i;
      }
      // Never invent the finish step — that lands when RunNetcheck returns.
      stepIdx = Math.min(idx, steps.length - 2);
      const curAt = stepAtMs[stepIdx] ?? 0;
      const nextAt = stepAtMs[Math.min(stepIdx + 1, stepAtMs.length - 1)] ?? curAt + 4000;
      const span = nextAt - curAt || 4000;
      const into = Math.min(1, (elapsed - curAt) / span);
      const base = (stepIdx + into * 0.85) / steps.length;
      progress = Math.max(progress, Math.min(0.9, base));
    }, 250);
  }

  async function run() {
    if (!st.configured) {
      errMsg = t(lang, "netcheck.needInvite");
      phase = "error";
      return;
    }
    errMsg = "";
    built = null;
    uploaded = false;
    phase = "running";
    startTick();
    try {
      built = await api.runNetcheck("");
      uploaded = !!built.uploaded;
      stopTick();
      stepIdx = steps.length - 1;
      progress = 1;
      phase = "done";
      await app.refresh();
    } catch (e) {
      stopTick();
      const err = toAppError(e);
      errMsg = errorText(lang, err.code);
      if (err.message && err.message !== errMsg) errMsg = err.message;
      phase = "error";
    }
  }

  async function email() {
    if (!built) return;
    try {
      await api.revealReport(built.id);
    } catch (e) {
      const err = toAppError(e);
      errMsg = errorText(lang, err.code);
      phase = "error";
    }
  }

  function retry() {
    errMsg = "";
    phase = "idle";
    progress = 0;
    stepIdx = 0;
    built = null;
  }
</script>

<section class="page" aria-label={t(lang, "netcheck.title")}>
  <h1 class="h3">{t(lang, "netcheck.title")}</h1>
  <p class="small muted">{t(lang, "netcheck.hint")}</p>
  <p class="small muted">{t(lang, "netcheck.privacy")}</p>

  {#if phase === "idle"}
    <button class="btn primary block" type="button" disabled={!st.configured} onclick={run}>
      {t(lang, "netcheck.run")}
    </button>
    {#if !st.configured}
      <p class="small danger">{t(lang, "netcheck.needInvite")}</p>
    {/if}
  {:else if phase === "running"}
    <div class="probe" aria-busy="true" aria-live="polite">
      <div class="scan" aria-hidden="true">
        {#each Array(7) as _, i}
          <span class="tick" style={`--i:${i}`}></span>
        {/each}
      </div>
      <div class="track" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(progress * 100)}>
        <div class="fill" style={`width:${Math.max(4, Math.round(progress * 100))}%`}></div>
      </div>
      <p class="small step">{t(lang, `netcheck.step.${steps[stepIdx]}`)}</p>
    </div>
    <ol class="steps">
      {#each steps as s, i}
        <li class:done={i < stepIdx} class:current={i === stepIdx}>
          <span class="dot"></span>
          <span class="caption">{t(lang, `netcheck.step.${s}`)}</span>
        </li>
      {/each}
    </ol>
  {:else if phase === "done"}
    <div class="result card" role="status">
      <Hop state="connected" size={64} {dark} label={t(lang, "netcheck.doneShort")} />
      <p class="h3 done-title">{t(lang, "netcheck.doneShort")}</p>
      <p class="small muted">{t(lang, "netcheck.thanks")}</p>
      {#if !uploaded}
        <p class="caption muted">{t(lang, "netcheck.uploadFailed")}</p>
        <button class="btn primary block" type="button" onclick={email}>{t(lang, "netcheck.email")}</button>
      {/if}
      <button class="btn quiet block" type="button" onclick={retry}>{t(lang, "netcheck.runAgain")}</button>
    </div>
  {:else}
    <div class="problem card" role="alert">
      <p class="small danger">{errMsg}</p>
    </div>
    <button class="btn primary block" type="button" onclick={retry}>{t(lang, "netcheck.run")}</button>
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: var(--dot-space-4);
    padding: var(--dot-space-5) var(--dot-space-4) var(--dot-space-4);
  }
  .page > .h3,
  .page > .small { margin: 0; }
  .probe {
    display: flex;
    flex-direction: column;
    gap: var(--dot-space-3);
  }
  .scan {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 5px;
    height: 36px;
  }
  .tick {
    flex: 1;
    height: 100%;
    border-radius: 2px;
    background: var(--dot-off);
    transform-origin: bottom center;
    animation: probe 1.35s linear infinite;
    animation-delay: calc(var(--i) * 110ms);
  }
  @keyframes probe {
    0%, 100% { background: var(--dot-off); transform: scaleY(0.22); opacity: 0.55; }
    18% { background: var(--dot-fg); transform: scaleY(0.85); opacity: 1; }
    36% { background: var(--dot-fg); transform: scaleY(1); opacity: 1; }
    58% { background: var(--dot-fg-muted); transform: scaleY(0.45); opacity: 0.8; }
  }
  .track {
    height: 4px;
    border-radius: var(--dot-radius-pill);
    background: var(--dot-border);
    overflow: hidden;
  }
  .fill {
    height: 100%;
    background: var(--dot-fg);
    border-radius: inherit;
    transition: width var(--dot-dur-base) var(--dot-ease);
  }
  .step { margin: 0; font-weight: 500; color: var(--dot-fg); }
  .steps {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: var(--dot-space-2);
  }
  .steps li {
    display: flex;
    align-items: center;
    gap: var(--dot-space-2);
    color: var(--dot-fg-muted);
  }
  .steps li.done,
  .steps li.current { color: var(--dot-fg); }
  .steps li.current { font-weight: 500; }
  .steps .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--dot-off);
    flex: none;
  }
  .steps li.done .dot,
  .steps li.current .dot { background: var(--dot-fg); }
  .steps li.current .dot { transform: scale(1.25); }
  .result {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    gap: var(--dot-space-3);
    padding: var(--dot-space-5) var(--dot-space-4);
  }
  .result > :global(.btn) { margin-top: var(--dot-space-1); }
  .done-title { margin: 0; }
  .result p { margin: 0; }
  .problem {
    display: flex;
    flex-direction: column;
    gap: var(--dot-space-2);
    padding: var(--dot-space-3) var(--dot-space-4);
    border-color: color-mix(in srgb, var(--dot-danger) 35%, var(--dot-border));
    background: color-mix(in srgb, var(--dot-danger) 6%, var(--dot-surface));
  }
  .problem p { margin: 0; }
  @media (prefers-reduced-motion: reduce) {
    .tick { animation: none; background: var(--dot-fg-muted); }
    .fill { transition: none; }
  }
</style>
