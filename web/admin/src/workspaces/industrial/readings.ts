import type { DeviceSummary, Product, PropertyReport } from '@/api/types'
import { keyProperties } from '@/derive/model'
import { formatValue } from '@/lib/values'

export interface Reading {
  id: string
  name: string
  text: string
  report: PropertyReport | undefined
}

/** An instrument's first key values, ready to print. */
export function readings(product: Product, summary: DeviceSummary | undefined, locale: string, bool: [string, string], count = 3): Reading[] {
  return keyProperties(product)
    .slice(0, count)
    .map((p) => {
      const report = summary?.values[p.id]
      return { id: p.id, name: p.name, report, text: formatValue(report, p, locale, bool) }
    })
}
