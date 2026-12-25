<script setup lang="ts">
// The template's parameters, and how each site would fill them.
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { newId } from '../model/document'
import { resolveRoles } from '../model/binding'
import type { RoleDef, ScadaProduct, Screen, ScreenDocument, Site } from '../model/types'

const props = defineProps<{ document: ScreenDocument; screen: Screen; products: ScadaProduct[]; sites: Site[] }>()
const emit = defineEmits<{ change: [next: ScreenDocument]; assign: [site: string, role: string, device: string | null] }>()
const { t } = useI18n()

const set = (patch: Partial<ScreenDocument>) => emit('change', { ...props.document, ...patch })
const patchRole = (id: string, change: Partial<RoleDef>) => set({ roles: props.document.roles.map((r) => (r.id === id ? { ...r, ...change } : r)) })

const used = computed(() => {
  const bindings = [
    ...props.document.nodes.flatMap((n) => [...Object.values(n.inputs), ...Object.values(n.actions)]),
    ...props.document.links.flatMap((l) => (l.flow ? [l.flow] : [])),
  ]
  return new Set(bindings.map((b) => b.role))
})

const fresh = reactive({ label: '', product: '' })
function addRole(): void {
  if (!fresh.label.trim() || !fresh.product) return
  set({ roles: [...props.document.roles, { id: newId('role'), label: fresh.label.trim(), product: fresh.product }] })
  fresh.label = ''
}

const siteId = ref('')
const full = computed(() => props.sites.map((s) => ({ s, ...resolveRoles(props.document.roles, s, props.screen.assignments[s.id]) })))
watch(full, (list) => {
  if (!list.some((x) => x.s.id === siteId.value)) siteId.value = [...list].sort((a, b) => a.missing.length - b.missing.length)[0]?.s.id ?? ''
}, { immediate: true })
const site = computed(() => full.value.find((x) => x.s.id === siteId.value))
const auto = computed(() => (site.value ? resolveRoles(props.document.roles, site.value.s).devices : {}))
const deviceName = (id: string | undefined) => site.value?.s.devices.find((d) => d.id === id)?.name ?? t('scada.editor.unfilled')
</script>

<template>
  <div class="stack">
    <h3>{{ t('scada.editor.canvas') }}</h3>
    <div class="pairs">
      <label class="small">{{ t('scada.editor.width') }}
        <el-input-number :model-value="document.width" :min="320" :max="3840" size="small" :controls="false" :disabled="document.kind === 'wall'" @change="(v) => v && set({ width: v })" />
      </label>
      <label class="small">{{ t('scada.editor.height') }}
        <el-input-number :model-value="document.height" :min="240" :max="2160" size="small" :controls="false" :disabled="document.kind === 'wall'" @change="(v) => v && set({ height: v })" />
      </label>
    </div>

    <h3>{{ t('scada.editor.roles') }}</h3>
    <p class="muted tiny">{{ t('scada.editor.rolesNote') }}</p>
    <div v-for="role in document.roles" :key="role.id" class="role">
      <el-input :model-value="role.label" size="small" maxlength="40" :aria-label="t('scada.editor.roleName')" @change="(v: string) => v.trim() && patchRole(role.id, { label: v.trim() })" />
      <el-select :model-value="role.product" size="small" :disabled="used.has(role.id)" :title="used.has(role.id) ? t('scada.editor.roleUsed') : undefined" :aria-label="t('scada.editor.roleProduct')" @change="(v: string) => patchRole(role.id, { product: v })">
        <el-option v-for="p in products" :key="p.key" :value="p.key" :label="p.name" />
      </el-select>
      <el-button size="small" link type="danger" :disabled="used.has(role.id)" :title="used.has(role.id) ? t('scada.editor.roleUsed') : undefined" @click="set({ roles: document.roles.filter((r) => r.id !== role.id) })">{{ t('common.delete') }}</el-button>
    </div>
    <div class="role">
      <el-input v-model="fresh.label" size="small" maxlength="40" :placeholder="t('scada.editor.roleName')" />
      <el-select v-model="fresh.product" size="small" :placeholder="t('scada.editor.roleProduct')">
        <el-option v-for="p in products" :key="p.key" :value="p.key" :label="p.name" />
      </el-select>
      <el-button size="small" :disabled="!fresh.label.trim() || !fresh.product" @click="addRole">{{ t('scada.editor.addRole') }}</el-button>
    </div>

    <h3>{{ t('scada.editor.sites') }}</h3>
    <el-select v-model="siteId" size="small" filterable :aria-label="t('scada.editor.site')">
      <el-option v-for="x in full" :key="x.s.id" :value="x.s.id" :label="x.missing.length ? t('scada.run.sites', { name: x.s.name, n: x.missing.length }) : x.s.name" />
    </el-select>
    <label v-for="role in site ? document.roles : []" :key="role.id" class="small assign">
      {{ role.label }}
      <el-select :model-value="screen.assignments[siteId]?.[role.id] ?? ''" size="small" @change="(v: string) => emit('assign', siteId, role.id, v || null)">
        <el-option value="" :label="t('scada.editor.auto', { name: deviceName(auto[role.id]) })" />
        <el-option v-for="d in site!.s.devices.filter((x) => x.product === role.product)" :key="d.id" :value="d.id" :label="d.name" />
      </el-select>
    </label>
  </div>
</template>

<style scoped>
p,
h3 {
  margin: 0;
}
.pairs {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--s-xs);
}
label {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.pairs .el-input-number {
  width: 100%;
}
.role {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--s-xxs);
  padding-bottom: var(--s-xs);
  border-bottom: 1px solid var(--c-hairline);
}
</style>
