<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { productPath } from '@/lib/paths'
import type { Point, Product, ProtocolConfig } from '@/api/types'

const props = defineProps<{ product: Product; config: Exclude<ProtocolConfig, { kind: 'raw' }>; products: Product[] }>()
const { t } = useI18n()
const route = useRoute()
const path = (id: string) => ({ path: productPath(String(route.params.line), id), query: { tab: 'protocol' } })

const tables = computed(() => props.products.filter((p) => p.protocol_config?.kind === 'point_table'))
const hex = (n: number) => `0x${n.toString(16).toUpperCase().padStart(4, '0')}`
const scaling = (p: Point) => `×${p.scale}${p.offset ? ` ${p.offset > 0 ? '+' : ''}${p.offset}` : ''}`
</script>

<template>
  <div class="stack">
    <el-alert type="info" :closable="false" show-icon :title="t('protocol.readOnly', { version: config.version })" />

    <template v-if="config.kind === 'link'">
      <section class="card">
        <div class="card-head"><h2>{{ t('protocol.link') }}</h2></div>
        <dl class="facts">
          <dt>{{ t('protocol.accessLabel') }}</dt>
          <dd>{{ t(`protocol.access.${config.link.access}`) }}</dd>
          <dt>{{ t('protocol.serial') }}</dt>
          <dd class="num">{{ config.link.baud_rate }} {{ config.link.data_format }}</dd>
          <dt>{{ t('protocol.timeout') }}</dt>
          <dd class="num">{{ config.link.timeout_ms }} ms</dd>
          <dt>{{ t('protocol.retries') }}</dt>
          <dd class="num">{{ config.link.retries }}</dd>
          <dt>{{ t('protocol.heartbeat') }}</dt>
          <dd class="num">{{ config.link.heartbeat_seconds }} s</dd>
        </dl>
      </section>
      <section class="card">
        <div class="card-head"><h2>{{ t('protocol.tables') }}</h2></div>
        <p class="muted">{{ t('protocol.tablesNote') }}</p>
        <ul>
          <li v-for="p in tables" :key="p.id">
            <router-link :to="path(p.id)">{{ p.name }}</router-link>
          </li>
        </ul>
      </section>
    </template>

    <template v-else>
      <section v-for="group in config.groups" :key="group.id" class="card">
        <div class="card-head row">
          <h2>{{ group.name }}</h2>
          <span class="small muted">{{ t(`protocol.report.${group.report}`, { n: group.period_seconds }) }}</span>
        </div>
        <el-table :data="group.points">
          <el-table-column :label="t('protocol.point')" min-width="170">
            <template #default="{ row }">{{ row.name }}<div class="tiny muted mono">{{ row.property_id }}</div></template>
          </el-table-column>
          <el-table-column :label="t('protocol.function')" width="100" prop="function_code" />
          <el-table-column :label="t('protocol.address')" width="90"><template #default="{ row }"><span class="mono">{{ hex(row.address) }}</span></template></el-table-column>
          <el-table-column :label="t('protocol.dataType')" width="100" prop="data_type" />
          <el-table-column :label="t('protocol.byteOrder')" width="100" prop="byte_order" />
          <el-table-column :label="t('protocol.scaling')" width="100"><template #default="{ row }"><span class="num">{{ scaling(row as Point) }}</span></template></el-table-column>
          <el-table-column :label="t('model.unit')" width="70" prop="unit" />
          <el-table-column :label="t('model.access')" width="110"><template #default="{ row }">{{ t(`access.${row.access}`) }}</template></el-table-column>
        </el-table>
      </section>
    </template>
  </div>
</template>

<style scoped>
ul {
  margin: 0;
  padding-left: var(--s-xl);
  line-height: 28px;
}
</style>
