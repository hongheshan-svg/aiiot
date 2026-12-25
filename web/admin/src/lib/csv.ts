// CSV as RFC 4180 has it: quoted cells, doubled quotes, line breaks in quotes.

export function parseCsv(text: string): string[][] {
  const rows: string[][] = []
  let row: string[] = []
  let cell = ''
  let quoted = false
  const source = text.replace(/^\uFEFF/, '')
  for (let i = 0; i < source.length; i++) {
    const c = source[i]!
    if (quoted) {
      if (c !== '"') cell += c
      else if (source[i + 1] === '"') cell += source[++i]
      else quoted = false
    } else if (c === '"' && !cell) quoted = true
    else if (c === ',') {
      row.push(cell)
      cell = ''
    } else if (c === '\n' || c === '\r') {
      if (c === '\r' && source[i + 1] === '\n') i++
      rows.push([...row, cell])
      row = []
      cell = ''
    } else cell += c
  }
  if (cell || row.length) rows.push([...row, cell])
  // The server skips blank lines, so row numbers do not count them.
  return rows.filter((r) => r.length > 1 || r[0]!.trim())
}

/** A cell a spreadsheet would run as a formula is shown as text. */
const FORMULA = /^[=+\-@\t\r]/
const safe = (value: string) => (FORMULA.test(value) ? `'${value}` : value)
/** The reverse, for a file that comes back. */
export const unguard = (value: string) => (value.startsWith("'") && FORMULA.test(value.slice(1)) ? value.slice(1) : value)

/** The cells as they are: for the server, never for a file a person opens. */
export const writeCsv = (rows: string[][]): string =>
  rows.map((r) => r.map((v) => (/[",\r\n]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v)).join(',')).join('\r\n').concat('\r\n')

export const toCsv = (rows: (string | number)[][]): string => writeCsv(rows.map((r) => r.map((v) => safe(String(v)))))

/** Hands a file to the browser; nothing keeps the address of it afterwards. */
export function downloadCsv(name: string, rows: (string | number)[][]): void {
  // The byte-order mark makes spreadsheets read it as UTF-8.
  const url = URL.createObjectURL(new Blob(['\uFEFF', toCsv(rows)], { type: 'text/csv;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  URL.revokeObjectURL(url)
}
