import type { AlarmLevel } from '@/api/types'

export const alarmTone: Record<AlarmLevel, 'danger' | 'warning' | 'info'> = { critical: 'danger', warning: 'warning', info: 'info' }
