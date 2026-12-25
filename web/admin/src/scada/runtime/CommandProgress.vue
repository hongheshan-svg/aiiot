<script setup lang="ts">
// The steps a command went through, and what its outcome means.
import { useI18n } from 'vue-i18n'
import type { Command } from '../model/command'

defineProps<{ command: Command }>()
const { t, locale } = useI18n()
const time = (at: number) => new Intl.DateTimeFormat(locale.value, { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(at)
const tone: Partial<Record<Command['phase'], string>> = { succeeded: 'good', unknown: 'doubt', mismatch: 'bad', rejected: 'bad', refused: 'bad', queued: 'doubt' }
</script>

<template>
  <div>
    <ol class="steps" aria-live="polite">
      <li v-for="(step, i) in command.log" :key="i" :class="i === command.log.length - 1 ? (tone[step.phase] ?? 'now') : ''">
        <span>{{ t(`scada.phase.${step.phase}`) }}</span>
        <span class="muted num small">{{ time(step.at) }}</span>
      </li>
    </ol>
    <p v-if="command.reason" class="note">{{ t(`scada.refusal.${command.reason}`) }}</p>
    <p v-if="['unknown', 'mismatch', 'queued'].includes(command.phase)" class="note">{{ t(`scada.phaseNote.${command.phase}`) }}</p>
  </div>
</template>

<style scoped>
.steps {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  justify-content: space-between;
  gap: var(--s-m);
  padding: 3px 0 3px 14px;
  border-left: 3px solid var(--c-hairline);
}
li.now {
  border-color: var(--c-primary);
}
li.good {
  border-color: var(--c-success);
  color: var(--c-success);
  font-weight: 600;
}
li.doubt {
  border-color: var(--c-warning);
  color: var(--c-warning);
  font-weight: 600;
}
li.bad {
  border-color: var(--c-danger);
  color: var(--c-alert-text);
  font-weight: 600;
}
.note {
  margin: var(--s-xs) 0 0;
}
</style>
