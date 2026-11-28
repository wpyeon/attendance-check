<script>
  import { onMount } from 'svelte'
  import { parseDate, errorText } from './api.js'

  let { emp, day, x, y, onclose, onsave, onresolve } = $props()

  const LABELS = ['Check in', 'Lunch out', 'Lunch in', 'Check out']
  // Popup is recreated per cell, so seeding local state from the prop once is intended.
  // svelte-ignore state_referenced_locally
  let memo = $state(day.memo)
  let saving = $state(false)
  let saved = $state(false)
  let error = $state('')
  let resolving = $state(false)
  const canResolve = $derived(day.status === 'short' || day.status === 'err')

  async function toggleResolved() {
    resolving = true
    error = ''
    try {
      await save()
      await onresolve(!day.resolvedAt)
    } catch (e) {
      error = errorText(e)
    } finally {
      resolving = false
    }
  }
  let el
  // svelte-ignore state_referenced_locally
  let pos = $state({ left: x, top: y })

  const dateLabel = $derived(parseDate(day.date).toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' }))
  const worked = $derived(`${Math.floor(day.minutes / 60)}h ${String(day.minutes % 60).padStart(2, '0')}m`)
  // When the punch count is off, show every punch so she can see what actually happened.
  const showRaw = $derived(day.status === 'err' || day.status === 'tbd' || day.dropped > 0)

  onMount(() => {
    // Keep the popup inside the window.
    const r = el.getBoundingClientRect()
    pos = {
      left: Math.max(8, Math.min(x, window.innerWidth - r.width - 8)),
      top: y + r.height > window.innerHeight - 8 ? Math.max(8, y - r.height - 40) : y,
    }
    const onDown = (e) => { if (!el.contains(e.target) && !e.target.closest('.cell')) close() }
    const onKey = (e) => { if (e.key === 'Escape') close() }
    window.addEventListener('mousedown', onDown)
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('mousedown', onDown)
      window.removeEventListener('keydown', onKey)
    }
  })

  async function save() {
    if (memo.trim() === (day.memo ?? '').trim()) return
    saving = true
    error = ''
    try {
      await onsave(memo.trim())
      saved = true
    } catch (e) {
      error = errorText(e)
    } finally {
      saving = false
    }
  }

  async function close() {
    await save()
    onclose()
  }
</script>

<div class="popup" bind:this={el} style="left:{pos.left}px; top:{pos.top}px" role="dialog">
  <div class="head">
    <div>
      <div class="title">{dateLabel}</div>
      <div class="sub">{emp.name}</div>
    </div>
    <button class="x" onclick={close} aria-label="Close">×</button>
  </div>

  <div class="stats">
    <span class="badge {day.status}">
      {#if day.status === 'ok'}{day.buffered ? 'OK · within buffer' : 'OK'}{:else if day.status === 'tbd'}TBD · last working day{:else if day.status === 'err'}Punch error{:else if day.status === 'off'}{day.code === 'RES' ? 'Rest day' : `Day off · ${day.code || 'blank'}`}{:else if day.status === 'none'}Not checked{:else if day.punches.length === 0}No punches{:else}Short{/if}
    </span>
    {#if day.resolvedAt}<span class="badge resolved">✓ Resolved</span>{/if}
    <span>Worked <b>{worked}</b></span>
    {#if day.status !== 'none' || emp.missing !== 'schedule'}
      <span>Scheduled <b>{day.code && isNaN(Number(day.code)) ? `${day.code} (0h)` : `${day.expected}h`}</b></span>
    {/if}
  </div>

  <div class="slots">
    {#each LABELS as label, i}
      <div class="slot">
        <span class="lbl">{label}</span>
        <span class="t" class:err={day.slots[i] === 'err'}>{day.slots[i] || '—'}</span>
      </div>
    {/each}
  </div>

  {#if showRaw && day.punches.length}
    <div class="raw">
      <div class="lbl">All punches{#if day.dropped} ({day.dropped} duplicate{day.dropped > 1 ? 's' : ''} ignored){/if}</div>
      {#each day.punches as p}
        <div class="rawline"><span class="t">{p.time}</span>{#if p.remark}<span class="remark">{p.remark}</span>{/if}</div>
      {/each}
    </div>
  {:else if day.punches.some((p) => p.remark)}
    <div class="raw">
      <div class="lbl">Remarks</div>
      {#each day.punches.filter((p) => p.remark) as p}
        <div class="rawline"><span class="t">{p.time}</span><span class="remark">{p.remark}</span></div>
      {/each}
    </div>
  {/if}

  <label class="memo">
    <span class="lbl">Memo {#if saving}<em>saving…</em>{:else if saved}<em>saved</em>{/if}</span>
    <textarea rows="3" placeholder="What happened on this day?" bind:value={memo} onblur={save} oninput={() => (saved = false)}></textarea>
  </label>
  {#if canResolve}
    <div class="resolve-row">
      {#if day.resolvedAt}
        <span class="muted-s">Resolved {new Date(day.resolvedAt).toLocaleString()}</span>
        <button class="undo" onclick={toggleResolved} disabled={resolving}>Undo</button>
      {:else}
        <button class="resolve" onclick={toggleResolved} disabled={resolving}>Resolve this day</button>
      {/if}
    </div>
  {/if}
  {#if error}<div class="error">{error}</div>{/if}
</div>

<style>
  .popup {
    position: fixed; z-index: 30; width: 300px; background: var(--surface);
    border: 1px solid var(--border); border-radius: 10px; box-shadow: 0 10px 30px rgb(0 0 0 / 0.18); padding: 12px;
  }
  .head { display: flex; justify-content: space-between; align-items: flex-start; }
  .title { font-weight: 700; }
  .sub { font-size: 12px; color: var(--muted); }
  .x { border: none; background: none; font-size: 20px; line-height: 1; padding: 0 4px; color: var(--muted); }
  .stats { display: flex; flex-wrap: wrap; row-gap: 6px; gap: 10px; align-items: center; font-size: 12px; margin: 10px 0; color: var(--muted); }
  .stats b { color: var(--text); }
  .badge { padding: 2px 8px; border-radius: 999px; font-weight: 600; white-space: nowrap; }
  .badge.ok { background: var(--ok-bg); color: var(--ok); }
  .badge.resolved { background: var(--resolved-bg); color: var(--resolved); }
  .resolve-row { display: flex; justify-content: flex-end; align-items: center; gap: 8px; margin-top: 8px; }
  .resolve { width: 100%; background: var(--resolved); border-color: var(--resolved); color: #fff; font-weight: 600; }
  .undo { color: var(--resolved); border-color: var(--resolved-bg); }
  .muted-s { font-size: 11px; color: var(--resolved); margin-right: auto; }
  .badge.tbd { background: var(--tbd-bg); color: var(--tbd); }
  .badge.short, .badge.err { background: var(--bad-bg); color: var(--bad); }
  .badge.off, .badge.none { background: var(--off-bg); color: var(--muted); }
  .slots { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; }
  .slot { background: var(--bg); border-radius: 6px; padding: 6px 8px; display: flex; flex-direction: column; }
  .lbl { font-size: 11px; color: var(--muted); }
  .lbl em { font-style: normal; color: var(--accent); margin-left: 4px; }
  .t { font-variant-numeric: tabular-nums; font-weight: 600; }
  .t.err { color: var(--bad); }
  .raw { margin-top: 10px; font-size: 12px; }
  .rawline { display: flex; gap: 8px; padding: 2px 0; }
  .remark { color: var(--muted); white-space: pre-wrap; }
  .memo { display: flex; flex-direction: column; gap: 4px; margin-top: 10px; }
  textarea { resize: vertical; width: 100%; }
  .error { color: var(--bad); font-size: 12px; margin-top: 4px; }
</style>
