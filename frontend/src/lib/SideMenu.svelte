<script>
  import { onMount } from 'svelte'
  import { api, monthLabel, errorText } from './api.js'

  // Slide-in menu listing every project, grouped by month, with "New project" at the bottom.
  let { currentId = 0, onopen, onnew, onclose } = $props()

  let projects = $state(null)
  let error = $state('')

  // [{ period, items: [ProjectInfo] }], newest month first (ListProjects is already sorted that way).
  const groups = $derived.by(() => {
    const out = []
    for (const p of projects ?? []) {
      const last = out[out.length - 1]
      if (last?.period === p.period) last.items.push(p)
      else out.push({ period: p.period, items: [p] })
    }
    return out
  })

  onMount(() => {
    api.ListProjects().then((ps) => (projects = ps)).catch((e) => (error = errorText(e)))
    const onKey = (e) => { if (e.key === 'Escape') onclose() }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  })
</script>

<div class="backdrop" role="presentation" onclick={onclose}></div>
<nav class="menu" aria-label="Projects">
  <div class="head">
    <h2>Projects</h2>
    <button class="x" onclick={onclose} aria-label="Close menu">×</button>
  </div>

  <div class="list">
    {#if error}
      <div class="note error">{error}</div>
    {:else if projects && !projects.length}
      <div class="note muted">No projects yet.</div>
    {/if}
    {#each groups as g (g.period)}
      <div class="month">{monthLabel(g.period)}</div>
      {#each g.items as p (p.id)}
        <button class="item" class:current={p.id === currentId} onclick={() => onopen(p.id)}>
          <span class="name">{p.name}</span>
          <span class="muted small">Created {new Date(p.createdAt).toLocaleDateString()}</span>
        </button>
      {/each}
    {/each}
  </div>

  <div class="bottom">
    <button class="primary new" onclick={onnew}>+ New project</button>
  </div>
</nav>

<style>
  .backdrop { position: fixed; inset: 0; background: rgb(0 0 0 / 0.25); z-index: 30; animation: fade 0.15s ease-out; }
  .menu {
    position: fixed; top: 0; left: 0; bottom: 0; width: 300px; z-index: 31; background: var(--surface);
    border-right: 1px solid var(--border); box-shadow: 8px 0 24px rgb(0 0 0 / 0.12);
    display: flex; flex-direction: column; animation: slide 0.18s ease-out;
  }
  @keyframes slide { from { transform: translateX(-100%); } to { transform: none; } }
  @keyframes fade { from { opacity: 0; } to { opacity: 1; } }
  .head { display: flex; justify-content: space-between; align-items: center; padding: 16px 16px 8px 20px; }
  h2 { margin: 0; font-size: 18px; }
  .x { border: none; background: none; font-size: 22px; line-height: 1; padding: 0 4px; color: var(--muted); }
  .list { flex: 1; overflow: auto; padding: 4px 10px 12px; }
  .month {
    font-size: 11px; font-weight: 700; letter-spacing: 0.04em; text-transform: uppercase; color: var(--muted);
    padding: 14px 10px 6px;
  }
  .item {
    display: flex; flex-direction: column; align-items: flex-start; gap: 2px; width: 100%; text-align: left;
    border: none; border-radius: 8px; padding: 8px 10px; background: none;
  }
  .item:hover { background: var(--bg); }
  .item.current { background: color-mix(in srgb, var(--accent) 10%, transparent); }
  .item.current .name { color: var(--accent); }
  .name { font-weight: 600; }
  .muted { color: var(--muted); }
  .small { font-size: 12px; }
  .note { padding: 12px 10px; font-size: 13px; }
  .error { color: var(--bad); }
  .bottom { border-top: 1px solid var(--border); padding: 12px 16px 16px; }
  .new { width: 100%; padding: 10px; font-weight: 600; }
</style>
