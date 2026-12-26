<script setup lang="ts">
// The home card and the device page as the app would draw them with these
// settings, on sample values. Colours are the app's own (tokens.dart).
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Display, Product, ThingProperty } from '@/api/types'
import AppIcon from '@/components/AppIcon.vue'
import { lookOf, type FallbackWords } from '@/derive/appDisplay'
import { sampleReports } from '@/derive/preview'
import { iconFile } from '@/lib/appIcons'
import { formatValue } from '@/lib/values'
import { readable } from '@/theme/brand'
import { brandColors, isDark } from '@/theme/useTheme'
import '@/i18n/admin'

const props = defineProps<{ display: Display; product: Product; wordsFor: (language: string) => FallbackWords; icon?: string; accent?: string }>()
const { t, locale } = useI18n()

/** The language of the app being previewed, which may not be the console's. */
const language = ref(locale.value.startsWith('zh') ? 'zh-CN' : 'en')
const dark = ref(isDark.value)

const look = computed(() => lookOf(props.display, props.product.thing_model, props.product.presentation, props.wordsFor(language.value), language.value))
const icon = computed(() => iconFile(props.display.icon || props.icon || 'device'))
const accent = computed(() => {
  const wanted = [props.display.accent_color, props.accent].find((c) => /^#[0-9a-f]{6}$/i.test(c ?? ''))
  return wanted ?? brandColors.value.primary
})
/** Dark enough for the white icon on it. */
const fill = computed(() => readable(accent.value, '#ffffff'))
const link = computed(() => readable(accent.value, dark.value ? '#1a1d24' : '#ffffff', dark.value ? '#ffffff' : '#000000'))
const reports = computed(() => sampleReports(props.product, new Date().toISOString()))
const on = computed(() => [t('common.on', {}, { locale: language.value }), t('common.off', {}, { locale: language.value })] as [string, string])
function value(p: ThingProperty): string {
  const report = reports.value.find((r) => r.property_id === p.id)
  const option = p.options?.find((o) => o.value === report?.value)
  return option?.name ?? formatValue(report, p, language.value, on.value)
}
const say = (key: string) => t(`adm.disp.app.${key}`, {}, { locale: language.value })
const name = computed(() => `${look.value.thing} 1`)
</script>

<template>
  <div class="preview">
    <div class="row controls">
      <strong>{{ t('adm.disp.preview') }}</strong>
      <span class="spacer" />
      <el-radio-group v-model="language" size="small" :aria-label="t('adm.disp.previewLanguage')">
        <el-radio-button value="zh-CN">{{ t('adm.disp.chinese') }}</el-radio-button>
        <el-radio-button value="en">EN</el-radio-button>
      </el-radio-group>
      <el-radio-group v-model="dark" size="small" :aria-label="t('header.theme')">
        <el-radio-button :value="false">{{ t('theme.light') }}</el-radio-button>
        <el-radio-button :value="true">{{ t('theme.dark') }}</el-radio-button>
      </el-radio-group>
    </div>
    <p class="tiny muted">{{ t('adm.disp.previewNote') }}</p>

    <div class="screens" :class="{ night: dark }" :lang="language">
      <figure>
        <figcaption>{{ t('adm.disp.homeCard') }}</figcaption>
        <div class="phone" data-test="home-card">
          <div class="add"><span :style="{ color: link }">＋ {{ look.bind }}</span></div>
          <div class="appcard">
            <div class="who">
              <span class="circle" :style="{ background: fill }"><AppIcon :name="icon" :size="20" /></span>
              <span class="title"><b>{{ name }}</b><small>{{ say('online') }}</small></span>
            </div>
            <div v-if="look.card.length" class="values">
              <div v-for="p in look.card" :key="p.id">
                <small>{{ p.name }}</small>
                <b>{{ value(p) }}</b>
                <small>{{ say('now') }}</small>
              </div>
            </div>
          </div>
        </div>
      </figure>

      <figure>
        <figcaption>{{ t('adm.disp.devicePage') }}</figcaption>
        <div class="phone" data-test="device-page">
          <div class="head">
            <span class="circle big" :style="{ background: fill }"><AppIcon :name="icon" :size="30" /></span>
            <b>{{ name }}</b>
            <small>{{ say('online') }}</small>
          </div>
          <section v-for="(s, i) in look.sections" :key="i">
            <header>
              <b>{{ s.title }}</b>
              <span v-if="s.trend" :style="{ color: link }">{{ say('trends') }}</span>
            </header>
            <div class="appcard rows">
              <div v-for="p in s.properties" :key="p.id" class="line">
                <span>{{ p.name }}</span>
                <span v-if="p.access === 'rw' && p.type === 'bool'" class="switch" :style="{ background: accent }" />
                <span v-else class="val">{{ value(p) }}<template v-if="p.access === 'rw'"> ›</template></span>
              </div>
              <div v-for="service in s.services" :key="service.id" class="line">
                <span>{{ service.name }}</span>
                <span class="val">›</span>
              </div>
            </div>
          </section>
          <p v-if="!look.sections.length" class="none">{{ say('noSections') }}</p>
          <div class="appcard rows"><div class="line danger"><span>{{ look.unbind }}</span></div></div>
        </div>
      </figure>
    </div>
  </div>
</template>

<style scoped>
.preview {
  min-width: 0;
}
.controls {
  gap: var(--s-xs);
}
.screens {
  --a-page: #f3f4f7;
  --a-surface: #ffffff;
  --a-ink: #1c1f26;
  --a-secondary: #7b8494;
  --a-line: rgba(28, 31, 38, 0.12);
  --a-danger: #d32f2f;
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: var(--s-l);
}
.screens.night {
  --a-page: #101217;
  --a-surface: #1a1d24;
  --a-ink: #f2f3f5;
  --a-secondary: #9aa2b1;
  --a-line: rgba(255, 255, 255, 0.12);
  --a-danger: #f0655c;
}
figure {
  flex: 1 1 240px;
  max-width: 320px;
  margin: 0;
}
figcaption {
  margin-bottom: var(--s-xs);
  font-size: 13px;
  color: var(--c-secondary);
}
.phone {
  padding: var(--s-ml);
  border: 1px solid var(--c-hairline);
  border-radius: 28px;
  background: var(--a-page);
  color: var(--a-ink);
  overflow-wrap: anywhere;
}
.phone small {
  font-size: 12px;
  color: var(--a-secondary);
}
.add {
  margin-bottom: var(--s-s);
  text-align: right;
  font-weight: 600;
}
.appcard {
  padding: var(--s-ml);
  border-radius: 22px;
  background: var(--a-surface);
}
.who {
  display: flex;
  align-items: center;
  gap: var(--s-m);
}
.title {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.circle {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: 50%;
  color: #fff;
}
.circle.big {
  width: 64px;
  height: 64px;
}
.values {
  display: flex;
  gap: var(--s-s);
  margin-top: var(--s-m);
}
.values > div {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.head {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
}
section header {
  display: flex;
  justify-content: space-between;
  gap: var(--s-s);
  margin: var(--s-l) var(--s-xs) var(--s-xs);
  font-size: 16px;
}
section header span {
  font-size: 13px;
}
.rows {
  padding-block: 0;
}
.line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-m);
  min-height: 46px;
}
.line + .line {
  border-top: 1px solid var(--a-line);
}
.val {
  color: var(--a-secondary);
}
.switch {
  position: relative;
  flex: none;
  width: 40px;
  height: 24px;
  border-radius: 12px;
}
.switch::after {
  content: '';
  position: absolute;
  top: 2px;
  right: 2px;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: #fff;
}
.danger {
  justify-content: center;
  color: var(--a-danger);
}
.phone > .appcard:last-child {
  margin-top: var(--s-l);
}
.none {
  text-align: center;
  color: var(--a-secondary);
}
</style>
