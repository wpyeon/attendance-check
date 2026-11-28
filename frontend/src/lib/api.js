import * as XLSX from 'xlsx'
import * as App from '../../wailsjs/go/main/App.js'

export const api = App

// The Infotech export pads every row to 256 columns; the schedule uses ~40.
const MAX_COLS = 64

/** Read a spreadsheet the user picked into { filename, sheets: [{ name, cells }] } for the Go side. */
export async function readUpload(file) {
  let wb
  try {
    wb = XLSX.read(await file.arrayBuffer(), { type: 'array' })
  } catch {
    throw new Error(`Couldn't open ${file.name} as a spreadsheet.`)
  }
  const sheets = wb.SheetNames.map((name) => {
    const rows = XLSX.utils.sheet_to_json(wb.Sheets[name], { header: 1, raw: false, defval: '' })
    const cells = rows.map((r) => r.slice(0, MAX_COLS).map((c) => String(c ?? '')))
    while (cells.length && cells[cells.length - 1].every((c) => c === '')) cells.pop()
    return { name, cells }
  })
  return { filename: file.name, sheets }
}

export function monthLabel(period) {
  const [y, m] = period.split('-').map(Number)
  return new Date(y, m - 1, 1).toLocaleDateString('en-US', { month: 'long', year: 'numeric' })
}

export function parseDate(iso) {
  const [y, m, d] = iso.split('-').map(Number)
  return new Date(y, m - 1, d)
}

export function errorText(e) {
  return typeof e === 'string' ? e : e?.message ?? String(e)
}
