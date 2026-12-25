// Dates and numbers follow the console's language; times are shown in the
// browser's time zone.
import { useI18n } from 'vue-i18n'

export function formatDateTime(iso: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso))
}

export function formatRelative(iso: string, locale: string, now = Date.now()): string {
  const seconds = Math.round((new Date(iso).getTime() - now) / 1000)
  const units: [Intl.RelativeTimeFormatUnit, number][] = [['day', 86400], ['hour', 3600], ['minute', 60]]
  const format = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) return format.format(Math.round(seconds / size), unit)
  }
  return format.format(0, 'second')
}

export function formatNumber(value: number, locale: string): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(value)
}

export function formatBytes(bytes: number, locale: string): string {
  return `${formatNumber(Math.round((bytes / 1048576) * 10) / 10, locale)} MB`
}

export function useFormat() {
  const { locale } = useI18n()
  return {
    dateTime: (iso: string | null) => (iso ? formatDateTime(iso, locale.value) : '—'),
    relative: (iso: string | null) => (iso ? formatRelative(iso, locale.value) : '—'),
    number: (value: number) => formatNumber(value, locale.value),
    bytes: (value: number) => formatBytes(value, locale.value),
    time: (iso: string) => new Intl.DateTimeFormat(locale.value, { timeStyle: 'medium' }).format(new Date(iso)),
  }
}
