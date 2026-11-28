<script>
  import { onMount } from 'svelte'
  import { api, readUpload, errorText } from './api.js'

  // The two upload boxes (Infotech export + Schedule Record) with validation.
  // project: ProjectInfo when replacing files of an existing project, null when creating one.
  // picked: the files chosen so far ({ infotech, schedule }, each an UploadFile or null).
  // ready: true when the chosen files pass every check and can be saved.
  // period: the month of the chosen Schedule Record (YYYY-MM), for naming.
  let {
    project = null,
    picked = $bindable({ infotech: null, schedule: null }),
    ready = $bindable(false),
    period = $bindable(''),
  } = $props()

  const KINDS = {
    infotech: { title: 'Infotech export', hint: 'Individual Wise Attendance Report (.xls)', other: 'schedule' },
    schedule: { title: 'Schedule Record', hint: 'Monthly Contractor Shift Schedule (.xlsx)', other: 'infotech' },
  }

  let readError = $state({ infotech: '', schedule: '' })
  let reading = $state({ infotech: false, schedule: false })
  let result = $state(null) // ValidateResult
  let checking = $state(false)
  let error = $state('')
  let dragOver = $state('')
  let inputs = $state({})
  let seq = 0

  const editing = $derived(!!project)

  $effect(() => {
    ready = !!result?.ready && !checking && !reading.infotech && !reading.schedule
  })
  $effect(() => {
    period = (result?.schedule?.kind === 'schedule' && result.schedule.period) || project?.period || ''
  })

  /** Forget the chosen files, e.g. after they were saved. */
  export function reset() {
    seq++
    picked = { infotech: null, schedule: null }
    readError = { infotech: '', schedule: '' }
    result = null
    checking = false
    error = ''
  }

  async function revalidate() {
    const mine = ++seq
    error = ''
    if (!picked.infotech && !picked.schedule) {
      result = null
      return
    }
    checking = true
    try {
      const r = await api.Validate({ projectId: project?.id ?? 0, infotech: picked.infotech, schedule: picked.schedule })
      if (mine === seq) result = r
    } catch (e) {
      if (mine === seq) error = errorText(e)
    } finally {
      if (mine === seq) checking = false
    }
  }

  async function take(kind, file) {
    if (!file) return
    readError[kind] = ''
    reading[kind] = true
    try {
      picked[kind] = await readUpload(file)
    } catch (e) {
      picked[kind] = null
      readError[kind] = errorText(e)
    } finally {
      reading[kind] = false
    }
    await revalidate()
  }

  function clear(kind) {
    picked[kind] = null
    readError[kind] = ''
    revalidate()
  }

  // The file was dropped in the wrong box: move it (swapping with whatever is in the other box).
  function moveToOther(kind) {
    const other = KINDS[kind].other
    ;[picked[kind], picked[other]] = [picked[other], picked[kind]]
    ;[readError[kind], readError[other]] = [readError[other], readError[kind]]
    revalidate()
  }

  function browse(kind) {
    inputs[kind].value = ''
    inputs[kind].click()
  }

  function onDrop(kind, e) {
    e.preventDefault()
    dragOver = ''
    take(kind, e.dataTransfer?.files?.[0])
  }

  const pairErrors = $derived(result?.pair?.errors ?? [])

  // empty | busy | good | bad
  function boxState(kind) {
    if (reading[kind] || (checking && picked[kind] && !result?.[kind])) return 'busy'
    if (readError[kind]) return 'bad'
    const check = result?.[kind]
    if (picked[kind] && check) return check.errors.length || pairErrors.length ? 'bad' : 'good'
    if (!picked[kind] && editing) return pairErrors.length ? 'bad' : 'good' // the file already in the project
    return 'empty'
  }

  onMount(() => {
    // Dropping a file outside a box must not make the window navigate to it.
    const stop = (e) => e.preventDefault()
    window.addEventListener('dragover', stop)
    window.addEventListener('drop', stop)
    return () => {
      window.removeEventListener('dragover', stop)
      window.removeEventListener('drop', stop)
    }
  })
</script>

<div class="boxes">
  {#each Object.entries(KINDS) as [kind, meta] (kind)}
    {@const st = boxState(kind)}
    {@const check = result?.[kind]}
    {@const current = editing ? project[kind] : null}
    <section
      role="region"
      aria-label={meta.title}
      class="box {st}"
      class:over={dragOver === kind}
      data-testid="box-{kind}"
      ondragover={(e) => { e.preventDefault(); dragOver = kind }}
      ondragleave={() => (dragOver = '')}
      ondrop={(e) => onDrop(kind, e)}
    >
      <input type="file" accept=".xls,.xlsx,.csv" hidden bind:this={inputs[kind]} data-testid="input-{kind}"
        onchange={(e) => take(kind, e.currentTarget.files?.[0])} />
      <div class="box-head">
        <span class="step">{kind === 'infotech' ? 1 : 2}</span>
        <div>
          <h3>{meta.title}</h3>
          <div class="muted small">{meta.hint}</div>
        </div>
        <span class="state-icon" aria-hidden="true">{st === 'good' ? '✓' : st === 'bad' ? '!' : ''}</span>
      </div>

      {#if st === 'busy'}
        <div class="body center muted">Checking…</div>
      {:else if picked[kind] || readError[kind]}
        <div class="body">
          <div class="file">{picked[kind]?.filename ?? 'Unreadable file'}</div>
          {#if check?.summary}<div class="summary">{check.summary}</div>{/if}
          {#if readError[kind]}<ul class="errors"><li>{readError[kind]}</li></ul>{/if}
          {#if check?.errors.length}
            <ul class="errors">{#each check.errors as e}<li>{e}</li>{/each}</ul>
          {/if}
          {#if check?.warnings.length}
            <ul class="warnings">{#each check.warnings as w}<li>{w}</li>{/each}</ul>
          {/if}
          <div class="actions">
            {#if check && check.kind === meta.other}
              <button class="primary" onclick={() => moveToOther(kind)}>Move to {KINDS[meta.other].title}</button>
            {/if}
            <button onclick={() => browse(kind)}>Choose another file</button>
            {#if editing}<button class="link" onclick={() => clear(kind)}>Keep current file</button>{/if}
          </div>
        </div>
      {:else if current}
        <div class="body">
          <div class="file">{current.filename}</div>
          <div class="summary">Current file · imported {new Date(current.importedAt).toLocaleString()}</div>
          <div class="actions"><button onclick={() => browse(kind)}>Replace…</button></div>
        </div>
      {:else}
        <button class="drop" onclick={() => browse(kind)}>
          <span class="big-icon">⇪</span>
          <span><b>Drop the file here</b> or click to choose</span>
        </button>
      {/if}
    </section>
  {/each}
</div>

{#if result?.pair}
  {@const p = result.pair}
  <div class="pair" class:bad={p.errors.length}>
    {#if p.errors.length}
      {#each p.errors as e}<div class="err-line">{e}</div>{/each}
    {:else}
      <div><b>{p.matched}</b> people matched between the two files.</div>
    {/if}
    {#if p.onlyInfotech.length || p.onlySchedule.length}
      <details>
        <summary>
          {[p.onlyInfotech.length && `${p.onlyInfotech.length} only in Infotech`, p.onlySchedule.length && `${p.onlySchedule.length} only in the schedule`].filter(Boolean).join(' · ')}
          <span class="muted">(they'll be flagged in the chart)</span>
        </summary>
        {#if p.onlyInfotech.length}<div class="names"><b>Only in Infotech:</b> {p.onlyInfotech.join(', ')}</div>{/if}
        {#if p.onlySchedule.length}<div class="names"><b>Only in the schedule:</b> {p.onlySchedule.join(', ')}</div>{/if}
      </details>
    {/if}
  </div>
{/if}
{#if error}<div class="err-line">{error}</div>{/if}

<style>
  .muted { color: var(--muted); }
  .small { font-size: 12px; }

  .boxes { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
  .box {
    --edge: var(--border); --fill: var(--bg);
    border: 2px dashed var(--edge); background: var(--fill); border-radius: 12px; padding: 16px;
    min-height: 220px; display: flex; flex-direction: column; gap: 12px; transition: border-color 0.15s, background 0.15s;
  }
  .box.good { --edge: var(--ok); --fill: color-mix(in srgb, var(--ok) 9%, var(--surface)); border-style: solid; }
  .box.bad { --edge: var(--bad); --fill: color-mix(in srgb, var(--bad) 9%, var(--surface)); border-style: solid; }
  .box.over { --edge: var(--accent); --fill: color-mix(in srgb, var(--accent) 8%, var(--surface)); }
  .box-head { display: flex; gap: 10px; align-items: center; }
  .box-head h3 { margin: 0; font-size: 15px; }
  .step {
    width: 26px; height: 26px; border-radius: 50%; display: grid; place-items: center; flex: none;
    background: var(--surface); border: 1px solid var(--border); font-weight: 700; font-size: 13px;
  }
  .state-icon {
    margin-left: auto; width: 26px; height: 26px; border-radius: 50%; display: grid; place-items: center;
    font-weight: 800; color: #fff;
  }
  .good .state-icon { background: var(--ok); }
  .bad .state-icon { background: var(--bad); }

  .body { flex: 1; display: flex; flex-direction: column; gap: 6px; }
  .body.center { align-items: center; justify-content: center; }
  .file { font-weight: 600; word-break: break-all; }
  .summary { font-size: 13px; color: var(--muted); }
  .good .summary { color: var(--ok); }
  ul { margin: 2px 0; padding-left: 18px; font-size: 13px; }
  .errors { color: var(--bad); font-weight: 500; }
  .warnings { color: #8a5a00; }
  .actions { margin-top: auto; display: flex; gap: 8px; flex-wrap: wrap; padding-top: 8px; }
  .link { border: none; background: none; color: var(--accent); text-decoration: underline; padding: 6px 4px; }

  .drop {
    flex: 1; border: none; background: transparent; display: flex; flex-direction: column; align-items: center;
    justify-content: center; gap: 8px; color: var(--muted); font-size: 14px;
  }
  .drop:hover { color: var(--text); }
  .big-icon { font-size: 34px; line-height: 1; }

  .pair { margin-top: 16px; border-radius: 10px; padding: 10px 14px; background: color-mix(in srgb, var(--ok) 9%, var(--surface)); border: 1px solid color-mix(in srgb, var(--ok) 35%, transparent); font-size: 13px; }
  .pair.bad { background: color-mix(in srgb, var(--bad) 9%, var(--surface)); border-color: color-mix(in srgb, var(--bad) 40%, transparent); }
  .err-line { color: var(--bad); font-weight: 600; font-size: 13px; }
  details { margin-top: 6px; }
  summary { cursor: pointer; color: #8a5a00; }
  .names { margin-top: 6px; line-height: 1.5; }
  button:disabled { opacity: 0.5; cursor: default; }
</style>
