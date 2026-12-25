import type { PropertyReport, ThingProperty } from '@/api/types'
import { formatNumber } from './format'

export function formatValue(
  report: PropertyReport | undefined,
  spec: ThingProperty,
  locale: string,
  boolText: [string, string],
): string {
  const value = report?.value
  if (value === null || value === undefined) return '—'
  if (typeof value === 'boolean') return boolText[value ? 0 : 1]
  if (typeof value === 'number') {
    const unit = spec.unit === '%' ? '%' : spec.unit ? ` ${spec.unit}` : ''
    return `${formatNumber(value, locale)}${unit}`
  }
  return value
}
