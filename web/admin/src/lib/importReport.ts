// What an import report says about each row of the table that was sent.
import type { ImportReport } from '@/api/types'
import { unguard } from '@/lib/csv'
import { i18n } from '@/i18n'

export interface ImportRowResult {
  /** Counted from 1, the line after the header being 1. */
  row: number
  cells: string[]
  /** What is wrong, in the console's words; empty when nothing is. */
  problems: string
}

/** The console's words for a code of the report: a field error, or a problem. */
export function importProblem(error: ImportReport['errors'][number]): string {
  const { te, t } = i18n.global
  const key = [`errors.${error.code}`, `errors.field.${error.code}`].find((k) => te(k))
  const text = key ? t(key) : t('errors.unknown')
  return error.field ? `${error.field}: ${text}` : text
}

/**
 * A table as it is to be sent. A downloaded result can be chosen again: the
 * columns the console added are left out, and defused cells are read back.
 */
export function readBack(table: string[][]): string[][] {
  const { t, availableLocales } = i18n.global
  const added = new Set(availableLocales.flatMap((locale) => ['add.line', 'adm.imp.result'].map((key) => t(key, {}, { locale }))))
  const keep = (table[0] ?? []).map((name) => !added.has(name.trim()))
  return table.map((row) => row.filter((_, i) => keep[i] ?? true).map(unguard))
}

export function importRows(report: ImportReport, table: string[][]): ImportRowResult[] {
  const [, ...rows] = table
  return rows.map((cells, i) => ({
    row: i + 1,
    cells,
    problems: report.errors.filter((e) => e.row === i + 1).map(importProblem).join('; '),
  }))
}

/** The downloadable result: the table as sent, with what became of each row. */
export function importResultTable(report: ImportReport, table: string[][], words: { row: string; result: string; ok: string; held: string; done: string }): string[][] {
  const outcome = (r: ImportRowResult) => r.problems || (report.imported ? words.done : report.errors.length ? words.held : words.ok)
  return [
    [words.row, ...(table[0] ?? []), words.result],
    ...importRows(report, table).map((r) => [String(r.row), ...r.cells, outcome(r)]),
  ]
}
