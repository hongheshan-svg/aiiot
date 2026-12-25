import { useI18n } from 'vue-i18n'
import type { Command } from '../model/command'

export function useValueText() {
  const { t } = useI18n()
  return (value: number | string | boolean | null | undefined, unit = ''): string => {
    if (value === null || value === undefined) return '---'
    if (typeof value === 'boolean') return t(`scada.bool.${value}`)
    return unit ? `${value} ${unit}` : String(value)
  }
}

export const commandTime = (command: Command, locale: string): string =>
  new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(command.log[0]!.at)
