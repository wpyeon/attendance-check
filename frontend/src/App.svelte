<script>
  import { onMount } from 'svelte'
  import { api, monthLabel, errorText } from './lib/api.js'
  import Chart from './lib/Chart.svelte'
  import ImportDialog from './lib/ImportDialog.svelte'
  import SettingsDialog from './lib/SettingsDialog.svelte'
  import SideMenu from './lib/SideMenu.svelte'

  let loading = $state(true)
  let view = $state(null) // ProjectView of the open project
  let menuOpen = $state(false)
  let dialog = $state(null) // 'create' | 'settings'
  let toast = $state('')

  function flash(msg) {
    toast = msg
    setTimeout(() => (toast = ''), 4000)
  }

  async function open(id) {
    view = await api.GetProject(id)
    menuOpen = false
  }

  async function refresh() {
    if (view) view = await api.GetProject(view.project.id)
  }

  async function openLatest() {
    const latest = await api.LatestProject()
    view = null
    if (latest) await open(latest.id)
  }

  onMount(async () => {
    try {
      await openLatest()
    } catch (e) {
      flash(errorText(e))
    } finally {
      loading = false
    }
  })

  function newProject() {
    menuOpen = false
    dialog = 'create'
  }

  async function onCreated(info) {
    dialog = null
    try {
      await open(info.id)
      flash(`Created “${info.name}”`)
    } catch (e) {
      flash(errorText(e))
    }
  }

  async function onDeleted() {
    const name = view?.project.name
    dialog = null
    try {
      await openLatest()
      flash(`Deleted “${name}”`)
    } catch (e) {
      flash(errorText(e))
    }
  }

  const counts = $derived.by(() => {
    const c = { ok: 0, issue: 0, resolved: 0 }
    for (const e of view?.employees ?? []) if (e.status in c) c[e.status]++
    return c
  })
</script>

<div class="app">
  <header>
    <button class="icon" onclick={() => (menuOpen = true)} aria-label="Open project menu" title="Projects">
      <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M3 5h14M3 10h14M3 15h14" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
    </button>
    <div class="title">
      {#if view}
        <h1>{view.project.name}</h1>
        <div class="muted small">
          {monthLabel(view.project.period)} · {view.project.infotech?.filename} + {view.project.schedule?.filename}
        </div>
      {:else}
        <h1>Attendance Check</h1>
      {/if}
    </div>
    <div class="right">
      {#if view}
        <span class="pill issue">{counts.issue} to check</span>
        <span class="pill resolved">{counts.resolved} resolved</span>
        <span class="pill ok">{counts.ok} all good</span>
      {/if}
      <button onclick={() => (dialog = 'settings')} title="Project files, buffer time">⚙ Settings</button>
    </div>
  </header>

  {#if loading}
    <div class="center muted">Loading…</div>
  {:else if !view}
    <div class="empty">
      <h2>No projects yet</h2>
      <p class="muted">
        A project checks one month: you'll need the <b>Infotech export</b> and the <b>Schedule Record</b>.
      </p>
      <button class="primary big" onclick={newProject}>+ Create your first project</button>
    </div>
  {:else}
    <main>
      <Chart {view} onchange={refresh} />
    </main>
  {/if}

  {#if menuOpen}
    <SideMenu currentId={view?.project.id ?? 0} onopen={open} onnew={newProject} onclose={() => (menuOpen = false)} />
  {/if}

  {#if dialog === 'create'}
    <ImportDialog onclose={() => (dialog = null)} ondone={onCreated} />
  {:else if dialog === 'settings'}
    <SettingsDialog project={view?.project ?? null} onclose={() => (dialog = null)} onupdated={refresh} ondeleted={onDeleted} />
  {/if}

  {#if toast}<div class="toast">{toast}</div>{/if}
</div>

<style>
  .app { height: 100%; display: flex; flex-direction: column; }
  .center { flex: 1; display: grid; place-items: center; }

  header { display: flex; align-items: center; gap: 12px; padding: 12px 20px 12px 12px; background: var(--surface); border-bottom: 1px solid var(--border); }
  .icon { width: 38px; height: 38px; padding: 0; display: grid; place-items: center; border-color: transparent; background: none; flex: none; }
  .icon:hover { background: var(--bg); border-color: var(--border); }
  .icon svg { width: 20px; height: 20px; }
  .title { min-width: 0; flex: 1; }
  .title .small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  header h1 { margin: 0; font-size: 20px; }
  .right { display: flex; gap: 8px; align-items: center; flex: none; }
  .pill { padding: 3px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; }
  .pill.issue { background: var(--bad-bg); color: var(--bad); }
  .pill.resolved { background: var(--resolved-bg); color: var(--resolved); }
  .pill.ok { background: var(--ok-bg); color: var(--ok); }

  .empty { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; text-align: center; padding-bottom: 60px; }
  .empty h2 { margin: 0 0 10px; font-size: 24px; }
  .empty p { margin: 0 0 18px; line-height: 1.6; font-size: 15px; max-width: 420px; }
  .big { padding: 10px 20px; font-size: 15px; }

  main { flex: 1; min-height: 0; padding: 12px 20px 20px; }
  .muted { color: var(--muted); }
  .small { font-size: 12px; }
  .toast { position: fixed; left: 50%; bottom: 24px; transform: translateX(-50%); background: var(--text); color: #fff; padding: 10px 16px; border-radius: 8px; z-index: 50; max-width: 70vw; }
</style>
