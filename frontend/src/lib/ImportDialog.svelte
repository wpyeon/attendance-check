<script>
  import { api, monthLabel, errorText } from './api.js'
  import Modal from './Modal.svelte'
  import FileBoxes from './FileBoxes.svelte'

  // Creates a new project from an Infotech export and a Schedule Record.
  let { onclose, ondone } = $props()

  let picked = $state({ infotech: null, schedule: null })
  let ready = $state(false)
  let period = $state('')
  let name = $state('')
  let saving = $state(false)
  let error = $state('')

  async function create() {
    saving = true
    error = ''
    try {
      ondone(await api.CreateProject(name, picked.infotech, picked.schedule))
    } catch (e) {
      error = errorText(e)
    } finally {
      saving = false
    }
  }
</script>

<Modal title="New project" subtitle="Add this month's two files. Each box turns green when the file checks out." {onclose} busy={saving}>
  <FileBoxes bind:picked bind:ready bind:period />

  {#snippet footer()}
    <label class="name">
      <span class="muted small">Project name</span>
      <input bind:value={name} placeholder={period ? monthLabel(period) : 'e.g. October 2026'} />
    </label>
    <div class="spacer"></div>
    {#if error}<div class="error">{error}</div>{/if}
    <button onclick={onclose} disabled={saving}>Cancel</button>
    <button class="primary" onclick={create} disabled={!ready || saving} data-testid="save">
      {saving ? 'Saving…' : 'Create project'}
    </button>
  {/snippet}
</Modal>

<style>
  .name { display: flex; flex-direction: column; gap: 4px; width: 260px; }
  .muted { color: var(--muted); }
  .small { font-size: 12px; }
  .spacer { flex: 1; }
  .error { color: var(--bad); font-size: 13px; max-width: 320px; }
  button:disabled { opacity: 0.5; cursor: default; }
</style>
