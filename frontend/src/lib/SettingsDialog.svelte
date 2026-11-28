<script>
  import { onMount } from 'svelte'
  import { api, monthLabel, errorText } from './api.js'
  import Modal from './Modal.svelte'
  import FileBoxes from './FileBoxes.svelte'

  // Settings for the open project (name, files, delete) and for the whole app (buffer time).
  // project is null when no project is open; then only the app settings are shown.
  let { project = null, onclose, onupdated, ondeleted } = $props()

  // --- Project name ---
  // svelte-ignore state_referenced_locally
  let name = $state(project?.name ?? '')
  let nameStatus = $state('') // '' | saving | saved
  let nameError = $state('')
  const nameDirty = $derived(!!project && name.trim() !== '' && name.trim() !== project.name)

  async function saveName() {
    nameStatus = 'saving'
    nameError = ''
    try {
      await api.RenameProject(project.id, name)
      await onupdated()
      nameStatus = 'saved'
    } catch (e) {
      nameError = errorText(e)
      nameStatus = ''
    }
  }

  // --- Files ---
  let boxes
  let picked = $state({ infotech: null, schedule: null })
  let ready = $state(false)
  let filesSaving = $state(false)
  let filesError = $state('')
  let filesSaved = $state(false)
  const filesPicked = $derived(!!(picked.infotech || picked.schedule))

  async function replaceFiles() {
    filesSaving = true
    filesError = ''
    try {
      await api.ReplaceFiles({ projectId: project.id, infotech: picked.infotech, schedule: picked.schedule })
      await onupdated()
      boxes.reset()
      filesSaved = true
    } catch (e) {
      filesError = errorText(e)
    } finally {
      filesSaving = false
    }
  }

  // --- Checking rules (all projects) ---
  let buffer = $state(null)
  let ignoreLastDay = $state(true)
  let saved = $state(null) // settings as last loaded/saved
  let bufferStatus = $state('')
  let bufferError = $state('')
  const bufferValid = $derived(Number.isInteger(buffer) && buffer >= 0 && buffer <= 120)
  const bufferDirty = $derived(!!saved && (buffer !== saved.bufferMinutes || ignoreLastDay !== saved.ignoreLastDay))
  const example = $derived.by(() => {
    const m = 8 * 60 - (bufferValid ? buffer : 0)
    return `${Math.floor(m / 60)}h ${String(m % 60).padStart(2, '0')}m`
  })

  async function saveBuffer() {
    if (!bufferValid) return
    bufferStatus = 'saving'
    bufferError = ''
    try {
      const next = { bufferMinutes: buffer, ignoreLastDay }
      await api.SaveSettings(next)
      saved = next
      bufferStatus = 'saved'
      if (project) await onupdated()
    } catch (e) {
      bufferError = errorText(e)
      bufferStatus = ''
    }
  }

  // --- Delete ---
  let confirmDelete = $state(false)
  let deleting = $state(false)
  let deleteError = $state('')

  async function remove() {
    if (!confirmDelete) {
      confirmDelete = true
      return
    }
    deleting = true
    try {
      await api.DeleteProject(project.id)
      ondeleted()
    } catch (e) {
      deleteError = errorText(e)
      deleting = false
    }
  }

  let appVersion = $state('')

  onMount(async () => {
    api.Version().then((v) => (appVersion = v)).catch(() => {})
    try {
      const s = await api.GetSettings()
      saved = s
      buffer = s.bufferMinutes
      ignoreLastDay = s.ignoreLastDay
    } catch (e) {
      bufferError = errorText(e)
    }
  })

  const busy = $derived(filesSaving || deleting)
</script>

<Modal title="Settings" {onclose} {busy}>
  {#if project}
    <section>
      <h3>Project</h3>
      <div class="row">
        <label class="grow">
          <span class="muted small">Name</span>
          <input bind:value={name} oninput={() => (nameStatus = '')} onkeydown={(e) => e.key === 'Enter' && nameDirty && saveName()} />
        </label>
        <div class="muted small month">{monthLabel(project.period)}</div>
        {#if nameStatus === 'saved' && !nameDirty}<span class="saved">Saved</span>{/if}
        <button class="primary" onclick={saveName} disabled={!nameDirty || nameStatus === 'saving'}>Save</button>
      </div>
      {#if nameError}<div class="error">{nameError}</div>{/if}
    </section>

    <section>
      <h3>Files</h3>
      <p class="muted">Replace either file. Memos and resolved names stay as they are.</p>
      <FileBoxes bind:this={boxes} {project} bind:picked bind:ready />
      {#if filesPicked || filesError || filesSaved}
        <div class="row end">
          {#if filesError}<div class="error grow">{filesError}</div>{/if}
          {#if filesSaved && !filesPicked}<span class="saved">Files replaced</span>{/if}
          {#if filesPicked}
            <button onclick={() => boxes.reset()} disabled={filesSaving}>Cancel</button>
            <button class="primary" onclick={replaceFiles} disabled={!ready || filesSaving}>
              {filesSaving ? 'Replacing…' : 'Replace files'}
            </button>
          {/if}
        </div>
      {/if}
    </section>
  {/if}

  <section>
    <h3>Checking rules</h3>
    <h4>Buffer time</h4>
    <div class="row top">
      <div class="grow">
        <p class="muted">
          A day still counts as <span class="ok">green</span> when someone worked up to this many minutes less than scheduled.
          Applies to every project.
        </p>
        <p class="muted small">
          With {bufferValid ? buffer : '…'} minutes, an 8-hour day is green from <b>{example}</b> worked.
          Set it to 0 to require the full scheduled hours.
        </p>
      </div>
      <label class="minutes">
        <input type="number" min="0" max="120" step="1" bind:value={buffer} class:invalid={buffer !== null && !bufferValid}
          oninput={() => (bufferStatus = '')} onkeydown={(e) => e.key === 'Enter' && saveBuffer()} aria-label="Buffer time in minutes" />
        <span class="muted">minutes</span>
      </label>
    </div>
    {#if buffer !== null && !bufferValid}<div class="error">Enter a whole number from 0 to 120.</div>{/if}

    <h4>Last working day</h4>
    <label class="check">
      <input type="checkbox" bind:checked={ignoreLastDay} onchange={() => (bufferStatus = '')} />
      <span>
        Show the last working day of the export as <span class="tbd">TBD</span> instead of red
        <span class="muted small block">
          The export is usually pulled on the last working day, while people are still working. Days that already add up still show green. Weekends and days nobody is scheduled are skipped.
        </span>
      </span>
    </label>
    {#if bufferError}<div class="error">{bufferError}</div>{/if}
    <div class="row end">
      {#if bufferStatus === 'saved' && !bufferDirty}<span class="saved">Saved</span>{/if}
      <button class="primary" onclick={saveBuffer} disabled={!bufferValid || !bufferDirty || bufferStatus === 'saving'}>Save</button>
    </div>
  </section>

  {#if project}
    <section class="danger-zone">
      <h3>Delete project</h3>
      <div class="row">
        <p class="muted grow">Removes “{project.name}”, its files, memos and resolved names. This can't be undone.</p>
        <button class="danger" class:armed={confirmDelete} onclick={remove} disabled={deleting}>
          {confirmDelete ? 'Click again to delete' : 'Delete project'}
        </button>
      </div>
      {#if deleteError}<div class="error">{deleteError}</div>{/if}
    </section>
  {/if}

  {#snippet footer()}
    <span class="muted small version">Attendance Check {appVersion}</span>
    <div class="spacer"></div>
    <button onclick={onclose} disabled={busy}>Done</button>
  {/snippet}
</Modal>

<style>
  section { padding: 16px 0; border-bottom: 1px solid var(--border); }
  section:first-child { padding-top: 4px; }
  section:last-child { border-bottom: none; }
  h3 { margin: 0 0 8px; font-size: 15px; }
  h4 { margin: 12px 0 6px; font-size: 13px; }
  .check { flex-direction: row; align-items: flex-start; gap: 10px; font-size: 13px; cursor: pointer; }
  .check input { margin-top: 3px; }
  .block { display: block; margin-top: 2px; line-height: 1.5; }
  .tbd { color: var(--tbd); font-weight: 700; }
  p { margin: 0 0 8px; line-height: 1.5; font-size: 13px; }
  label { display: flex; flex-direction: column; gap: 4px; }
  .row { display: flex; gap: 12px; align-items: flex-end; }
  .row.top { align-items: flex-start; }
  .row.end { justify-content: flex-end; align-items: center; margin-top: 12px; }
  .grow { flex: 1; min-width: 0; }
  .month { padding-bottom: 8px; }
  .muted { color: var(--muted); }
  .small { font-size: 12px; }
  .ok { color: var(--ok); font-weight: 600; }
  .minutes { flex-direction: row; align-items: center; gap: 8px; flex: none; }
  .minutes input { width: 80px; text-align: right; font-size: 16px; }
  .minutes input.invalid { border-color: var(--bad); }
  .saved { color: var(--ok); font-size: 13px; }
  .error { color: var(--bad); font-size: 13px; margin-top: 6px; }
  .danger-zone .row { align-items: center; }
  .danger-zone p { margin: 0; }
  .danger { color: var(--bad); border-color: color-mix(in srgb, var(--bad) 35%, transparent); flex: none; }
  .danger.armed { background: var(--bad); color: #fff; }
  .spacer { flex: 1; }
  .version { align-self: center; }
  button:disabled { opacity: 0.5; cursor: default; }
</style>
