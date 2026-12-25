<script setup lang="ts">
// The intended shape of reports. A table only.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const rows = computed(() =>
  [['daily', 'daily', 'rooms'], ['monthly', 'monthly', 'tenant'], ['pump', 'weekly', 'stations']].map(([name, schedule, scope]) => ({
    name: t(`scada.mock.reports.${name}`),
    template: `${name}.xlsx`,
    schedule: t(`scada.mock.schedules.${schedule}`),
    scope: t(`scada.mock.scopes.${scope}`),
  })),
)
</script>

<template>
  <section class="card stack">
    <div class="row"><h2>{{ t('scada.mock.reportTitle') }}</h2><el-tag type="warning">{{ t('scada.mock.badge') }}</el-tag></div>
    <p class="muted">{{ t('scada.mock.reportNote') }}</p>
    <el-table :data="rows">
      <el-table-column :label="t('scada.list.name')" prop="name" min-width="160" />
      <el-table-column :label="t('scada.mock.template')" prop="template" min-width="140" />
      <el-table-column :label="t('scada.mock.schedule')" prop="schedule" min-width="160" />
      <el-table-column :label="t('scada.mock.scope')" prop="scope" min-width="140" />
      <el-table-column :label="t('scada.mock.last')" min-width="120"><template #default>{{ t('scada.mock.never') }}</template></el-table-column>
    </el-table>
  </section>
</template>

<style scoped>
p {
  margin: 0;
}
</style>
