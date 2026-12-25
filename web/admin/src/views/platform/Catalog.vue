<script setup lang="ts">
// What the platform is made of: protocol adapters, capability plugins and the
// product lines they add up to.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import type { Capability, Product } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import LineBadge from '@/components/LineBadge.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useLineWords } from '@/lib/lines'
import { linePath, productPath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import { panelsOfTrait } from '@/registry/panels'
import { useSession } from '@/stores/session'
import { workspaces } from '@/workspaces/registry'
import ProtocolCard from './ProtocolCard.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()
const words = useLineWords()

const { data, loading, error, reload } = useAsync(async () => {
  const [catalog, products] = await Promise.all([api.catalog.get(), api.products.list()])
  return { catalog, products }
})
const tabs = ['protocols', 'capabilities', 'lines'] as const
const active = computed(() => tabs.find((x) => x === route.query.tab) ?? 'protocols')
const using = (match: (p: Product) => boolean) => data.value?.products.filter(match) ?? []
const lineOf = (p: Product) => session.lines.find((l) => l.categories.includes(p.category))
const link = (p: Product) => (lineOf(p) ? productPath(lineOf(p)!.id, p.id) : '')
const tabsOf = (c: Capability) => panelsOfTrait(c).map((p) => t(`panels.${p.id}`))
/** Consoles that are written but have no product in this tenant. */
const unused = computed(() => workspaces.filter((w) => !session.lines.some((l) => l.id === w.id)))
</script>

<template>
  <PageHeader :title="t('nav.catalog')" :subtitle="t('catalog.subtitle')">
    <router-link to="/platform/onboarding"><el-button type="primary">{{ t('nav.onboarding') }}</el-button></router-link>
  </PageHeader>

  <ol class="levels">
    <li v-for="n in [1, 2, 3]" :key="n" class="card">
      <span class="tiny muted">{{ t('catalog.level', { n }) }}</span>
      <strong>{{ t(`catalog.levels.l${n}.title`) }}</strong>
      <span class="small muted">{{ t(`catalog.levels.l${n}.text`) }}</span>
    </li>
  </ol>

  <el-tabs :model-value="active" @tab-change="(tab: string | number) => router.replace({ query: { tab: String(tab) } })">
    <el-tab-pane v-for="tab in tabs" :key="tab" :name="tab" :label="t(`catalog.tabs.${tab}`)" />
  </el-tabs>

  <AsyncState :loading="loading" :error="error" :rows="8" @retry="reload">
    <template v-if="data">
      <div v-if="active === 'protocols'" class="cards">
        <ProtocolCard v-for="a in data.catalog.protocols" :key="a.id" :adapter="a">
          <div class="used">
            <span class="small muted">{{ t('catalog.usedBy') }}</span>
            <template v-for="p in using((x) => x.protocol === a.id)" :key="p.id">
              <router-link :to="link(p)" class="chip">{{ p.name }}</router-link>
            </template>
            <span v-if="!using((x) => x.protocol === a.id).length" class="small muted">{{ t('catalog.noProducts') }}</span>
          </div>
        </ProtocolCard>
      </div>

      <div v-else-if="active === 'capabilities'" class="cards">
        <section v-for="c in data.catalog.capabilities" :key="c.id" class="card">
          <div class="card-head">
            <h2>{{ t(`capability.${c.id}`) }} <span class="mono muted">{{ c.id }}</span></h2>
            <el-tag v-if="c.details" :type="c.details.state === 'built' ? 'success' : 'warning'" disable-transitions>{{ t(`catalog.state.${c.details.state}`) }}</el-tag>
          </div>
          <p>{{ t(`capabilityInfo.${c.id}.text`) }}</p>
          <dl class="facts">
            <dt>{{ t('catalog.tabsAdded') }}</dt>
            <dd>{{ tabsOf(c.id).join(t('common.listSeparator')) || t('catalog.none') }}</dd>
            <dt>{{ t('catalog.figuresAdded') }}</dt>
            <dd>{{ t(`capabilityInfo.${c.id}.figures`) }}</dd>
            <dt>{{ t('catalog.needs') }}</dt>
            <dd>{{ t(`capabilityInfo.${c.id}.needs`) }}</dd>
          </dl>
          <div class="used">
            <span class="small muted">{{ t('catalog.usedBy') }}</span>
            <router-link v-for="p in using((x) => x.capabilities.includes(c.id))" :key="p.id" :to="link(p)" class="chip">{{ p.name }}</router-link>
            <span v-if="!using((x) => x.capabilities.includes(c.id)).length" class="small muted">{{ t('catalog.noProducts') }}</span>
          </div>
        </section>
      </div>

      <div v-else class="cards">
        <section v-for="l in session.lines" :key="l.id" class="card">
          <div class="card-head">
            <h2 class="name"><LineBadge :icon="l.icon" :tone="l.tone" />{{ words.name(l) }}</h2>
            <el-tag :type="l.generic ? 'info' : 'success'" disable-transitions>{{ t(l.generic ? 'ws.generic.badge' : 'platform.tailored') }}</el-tag>
          </div>
          <dl class="facts">
            <dt>{{ t('catalog.categories') }}</dt>
            <dd><span v-for="c in l.categories" :key="c" class="category">{{ words.category(l, c) }} <span class="mono muted">{{ c }}</span></span></dd>
            <dt>{{ t('catalog.contributes') }}</dt>
            <dd>{{ t(l.generic ? 'catalog.generated' : 'catalog.module') }}</dd>
            <template v-if="!l.generic">
              <dt>{{ t('catalog.code') }}</dt>
              <dd class="mono">src/workspaces/{{ l.module.id }}/</dd>
            </template>
          </dl>
          <div class="used">
            <span class="small muted">{{ t('nav.products') }}</span>
            <router-link v-for="p in using((x) => l.categories.includes(x.category))" :key="p.id" :to="link(p)" class="chip">{{ p.name }}</router-link>
          </div>
          <router-link :to="linePath(l.id)" class="open small">{{ t('platform.open') }}</router-link>
        </section>
        <section v-for="w in unused" :key="w.id" class="card unused">
          <div class="card-head">
            <h2 class="name"><LineBadge :icon="w.icon" :tone="w.tone" />{{ t(`ws.${w.id}.name`) }}</h2>
            <el-tag type="info" disable-transitions>{{ t('catalog.unused') }}</el-tag>
          </div>
          <p class="muted">{{ t(`ws.${w.id}.tagline`) }}</p>
          <router-link :to="{ path: '/platform/onboarding', query: { line: w.id } }" class="small">{{ t('product.new') }}</router-link>
        </section>
      </div>
    </template>
  </AsyncState>
</template>

<style scoped>
.levels {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--s-m);
  margin: 0 0 var(--s-l);
  padding: 0;
  list-style: none;
}
.levels li {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
  padding: var(--s-ml) var(--s-l);
}
.levels strong {
  color: var(--c-ink);
}
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(360px, 1fr));
  gap: var(--s-l);
}
.cards > .card {
  display: flex;
  flex-direction: column;
}
p {
  margin-top: 0;
}
h2 .mono {
  font-weight: 400;
}
.name {
  display: flex;
  align-items: center;
  gap: var(--s-s);
}
.used {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: auto;
  padding-top: var(--s-m);
}
.chip {
  max-width: 100%;
  padding: 1px var(--s-s);
  border: 1px solid var(--c-hairline);
  border-radius: 999px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.category {
  display: inline-block;
  margin-right: var(--s-m);
}
.open {
  margin-top: var(--s-m);
}
.unused {
  border: 1.5px dashed var(--c-faint);
}
</style>
