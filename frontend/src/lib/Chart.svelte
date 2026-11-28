<script>
  import { api, parseDate, errorText } from './api.js'
  import DayPopup from './DayPopup.svelte'

  let { view, onchange } = $props()

  let popup = $state(null) // { emp, day, x, y }
  let onlyIssues = $state(false)

  const days = $derived(
    view.dates.map((iso) => {
      const d = parseDate(iso)
      return {
        iso,
        num: d.getDate(),
        dow: d.toLocaleDateString('en-US', { weekday: 'short' }).slice(0, 2),
        weekend: d.getDay() === 0 || d.getDay() === 6,
      }
    }),
  )

  const rows = $derived(onlyIssues ? view.employees.filter((e) => e.status === 'issue' || e.status === 'resolved') : view.employees)

  // A day off in the schedule (not a rest day): O, SICK, PH, ...
  const isLeave = (day) => day.status === 'off' && day.code !== '' && day.code !== 'RES' && day.expected === 0

  function cellLabel(day) {
    if (day.status === 'err') return 'err'
    if (day.status === 'tbd') return 'TBD'
    if (day.status === 'off') return isLeave(day) ? day.code : ''
    if (day.status === 'none') return day.punches.length ? String(day.hours) : ''
    return String(day.hours)
  }

  function cellTitle(emp, day) {
    if (day.status === 'off') return day.code === 'RES' ? 'Rest day' : `Day off (${day.code || 'blank in schedule'})`
    if (day.status === 'none') return emp.missing === 'schedule' ? 'Not in the schedule, so hours are not checked' : 'Outside the Infotech period'
    if (day.status === 'tbd') return `Last working day of the export, may not be complete yet (${day.punches.length} punches so far)`
    if (day.resolvedAt) return `Resolved · ${day.status === 'err' ? 'punch error' : `${day.hours}h of ${day.expected}h`}`
    if (day.status === 'err') return `Punches don't add up (${day.punches.length} punches)`
    if (day.punches.length === 0) return `No punches · scheduled ${day.expected}h`
    return `${day.hours}h worked · scheduled ${day.expected}h${day.buffered ? ' · within buffer' : ''}`
  }

  function openPopup(ev, emp, day) {
    const r = ev.currentTarget.getBoundingClientRect()
    popup = { emp, day, x: r.left, y: r.bottom + 4 }
  }

  async function setResolved(emp, value) {
    try {
      await api.SetResolved(view.project.id, emp.key, value)
      await onchange()
    } catch (e) {
      alert(errorText(e))
    }
  }

  async function setDayResolved(emp, day, value) {
    await api.SetDayResolved(view.project.id, emp.key, day.date, value)
    await onchange()
  }

  async function saveMemo(emp, day, text) {
    await api.SaveMemo(view.project.id, emp.key, day.date, text)
    await onchange()
  }
</script>

<div class="toolbar">
  <label class="small"><input type="checkbox" bind:checked={onlyIssues} /> Only show people with problems</label>
  <div class="legend small">
    <span><i class="sw ok"></i>Hours met</span>
    <span><i class="sw bad"></i>Short / punch error</span>
    <span><i class="sw off"></i>Rest day</span>
    <span><i class="sw resolved"></i>Resolved day</span>
    <span><i class="sw tbd"></i>TBD (last working day)</span>
    <span><i class="sw leave"></i>Day off (O, SICK, PH)</span>
    <span><i class="sw none"></i>Not checked</span>
    <span><i class="dot"></i>Has memo</span>
  </div>
</div>

<div class="scroller">
  <table>
    <thead>
      <tr>
        <th class="name-col sticky-l">Employee</th>
        <th class="action-col sticky-l2"></th>
        {#each days as d (d.iso)}
          <th class="day-h" class:weekend={d.weekend}><div>{d.num}</div><div class="dow">{d.dow}</div></th>
        {/each}
      </tr>
    </thead>
    <tbody>
      {#each rows as emp (emp.key)}
        <tr>
          <td class="name-col sticky-l">
            <div class="name {emp.status}" title={[emp.infotechName && `Infotech: ${emp.infotechName}`, emp.status === 'resolved' && `Resolved ${new Date(emp.resolvedAt).toLocaleString()}`].filter(Boolean).join('\n')}>
              <div class="n">{emp.name}</div>
              <div class="meta">
                {[emp.code, emp.branch, !emp.missing && `${emp.scheduledHours}h scheduled`].filter(Boolean).join(' · ')}{#if emp.redDays}{` · ${emp.redDays} red`}{/if}
              </div>
              {#if emp.missing}
                <div class="missing">{emp.missing === 'schedule' ? 'Not in the Schedule Record' : 'Not in the Infotech export'}</div>
              {/if}
            </div>
          </td>
          <td class="action-col sticky-l2">
            {#if emp.status === 'issue'}
              <button class="resolve" onclick={() => setResolved(emp, true)}>Resolve</button>
            {:else if emp.status === 'resolved'}
              <button class="undo" onclick={() => setResolved(emp, false)} title="Mark as unresolved">✓ Undo</button>
            {/if}
          </td>
          {#if emp.status === 'nodata'}
            <td class="empty-row" colspan={days.length}></td>
          {/if}
          {#each emp.days as day, i (day.date)}
            <td class="cell-td" class:weekend={days[i].weekend}>
              <button
                class="cell {day.status}"
                class:leave={isLeave(day)}
                class:day-resolved={!!day.resolvedAt}
                class:long={cellLabel(day).length > 2}
                class:active={popup?.emp.key === emp.key && popup?.day.date === day.date}
                title={cellTitle(emp, day)}
                onclick={(ev) => openPopup(ev, emp, day)}
              >
                {cellLabel(day)}
                {#if day.memo}<i class="dot"></i>{/if}
              </button>
            </td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>

{#if popup}
  {@const emp = view.employees.find((e) => e.key === popup.emp.key)}
  {@const day = emp?.days.find((d) => d.date === popup.day.date)}
  {#if emp && day}
    <DayPopup {emp} {day} x={popup.x} y={popup.y} onclose={() => (popup = null)} onsave={(text) => saveMemo(emp, day, text)} onresolve={(value) => setDayResolved(emp, day, value)} />
  {/if}
{/if}

<style>
  .toolbar { display: flex; justify-content: space-between; align-items: center; gap: 16px; margin-bottom: 8px; }
  .toolbar label { white-space: nowrap; }
  .toolbar label { display: flex; gap: 6px; align-items: center; color: var(--muted); }
  .legend { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 4px 14px; color: var(--muted); }
  .legend span { white-space: nowrap; }
  .legend span { display: flex; align-items: center; gap: 5px; }
  .sw { width: 12px; height: 12px; border-radius: 3px; display: inline-block; }
  .sw.ok { background: var(--ok-bg); border: 1px solid var(--ok); }
  .sw.bad { background: var(--bad-bg); border: 1px solid var(--bad); }
  .sw.off { background: var(--off-bg); border: 1px solid var(--border); }
  .sw.resolved { background: var(--resolved-bg); border: 1px solid var(--resolved); }
  .sw.tbd { background: var(--tbd-bg); border: 1px solid var(--tbd); }
  .sw.leave { background: var(--leave-bg); border: 1px solid var(--leave); }
  .sw.none { background: var(--surface); border: 1px dashed #b5bac3; }
  .small { font-size: 12px; }

  .scroller { height: calc(100% - 30px); overflow: auto; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; }
  table { border-collapse: separate; border-spacing: 0; }
  th, td { padding: 0; border-bottom: 1px solid var(--border); }
  thead th { position: sticky; top: 0; z-index: 2; background: var(--surface); font-weight: 600; font-size: 12px; height: 40px; }
  .sticky-l { position: sticky; left: 0; z-index: 1; background: var(--surface); }
  .sticky-l2 { position: sticky; left: 260px; z-index: 1; background: var(--surface); border-right: 1px solid var(--border); }
  thead .sticky-l, thead .sticky-l2 { z-index: 3; }
  .name-col { width: 260px; min-width: 260px; text-align: left; padding-left: 10px; }
  thead .name-col { padding-left: 14px; }
  .action-col { width: 84px; min-width: 84px; text-align: center; }
  .day-h { width: 40px; min-width: 40px; text-align: center; }
  .day-h .dow { font-weight: 400; color: var(--muted); font-size: 10px; }
  .weekend { background: #fafbfc; }
  thead .weekend { color: var(--muted); }

  .name { margin: 4px 6px 4px 0; padding: 5px 8px; border-radius: 6px; border-left: 4px solid; }
  .name .n { font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 228px; }
  .name .meta { font-size: 11px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 228px; }
  .name .missing { font-size: 11px; font-weight: 600; color: var(--bad); }
  .name.ok { background: var(--ok-bg); border-color: var(--ok); }
  .name.issue { background: var(--bad-bg); border-color: var(--bad); }
  .name.resolved { background: var(--resolved-bg); border-color: var(--resolved); }
  .name.nodata { background: var(--off-bg); border-color: #c9cdd4; }
  .name.nodata .n { color: var(--muted); }
  .name.nodata .missing { color: var(--muted); font-weight: 500; }

  .resolve { font-size: 12px; padding: 4px 10px; background: var(--bad); border-color: var(--bad); color: #fff; }
  .undo { font-size: 12px; padding: 4px 8px; color: var(--resolved); border-color: var(--resolved-bg); }

  .cell-td { text-align: center; }
  .cell {
    position: relative; width: 34px; height: 30px; margin: 3px; padding: 0;
    font-size: 12px; font-weight: 600; border-radius: 5px; border: 1px solid transparent;
  }
  .cell.ok { background: var(--ok-bg); color: var(--ok); }
  .cell.short, .cell.err { background: var(--bad-bg); color: var(--bad); border-color: color-mix(in srgb, var(--bad) 35%, transparent); }
  .cell.err { font-size: 10px; }
  .cell.off { background: var(--off-bg); }
  .cell.leave { background: var(--leave-bg); color: var(--leave); }
  .cell.day-resolved { background: var(--resolved-bg); color: var(--resolved); border-color: color-mix(in srgb, var(--resolved) 35%, transparent); }
  .cell.tbd { background: var(--tbd-bg); color: var(--tbd); border-color: color-mix(in srgb, var(--tbd) 35%, transparent); }
  /* Longer labels (SICK, TBD) are squeezed; short codes like O and PH keep the normal size. */
  .cell.long { font-size: 9px; letter-spacing: -0.2px; }
  .cell.none { background: var(--surface); border: 1px dashed #c9cdd4; color: var(--muted); }
  .cell.active { outline: 2px solid var(--accent); outline-offset: 1px; }
  .dot { position: absolute; top: 2px; right: 2px; width: 6px; height: 6px; border-radius: 50%; background: var(--accent); display: inline-block; }
  .legend .dot { position: static; }
</style>
