<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { DeviceGroup } from '@/api/types'
import { act, confirmDanger } from '@/lib/actions'
import { toTree } from '@/lib/tree'

const props = defineProps<{ groups: DeviceGroup[] }>()
const emit = defineEmits<{ close: []; changed: [] }>()
const { t } = useI18n()

const tree = computed(() => toTree(props.groups))
const name = ref('')
const parent = ref('')
/** The group being renamed, and its new name. */
const renaming = ref('')
const renamed = ref('')

async function create() {
  if (!name.value.trim()) return
  if (await act(() => api.devices.createGroup(name.value.trim(), parent.value || null), t('common.saved'))) {
    name.value = ''
    emit('changed')
  }
}

async function rename(id: string) {
  if (!renamed.value.trim()) return
  if (await act(() => api.devices.renameGroup(id, renamed.value.trim()), t('common.saved'))) {
    renaming.value = ''
    emit('changed')
  }
}

async function remove(group: DeviceGroup) {
  if (!(await confirmDanger(t('groups.confirmDelete', { name: group.name }), t('common.delete')))) return
  if (await act(() => api.devices.removeGroup(group.id), t('common.saved'))) emit('changed')
}

function startRename(group: DeviceGroup) {
  renaming.value = group.id
  renamed.value = group.name
}
</script>

<template>
  <el-dialog :model-value="true" :title="t('groups.manage')" width="min(560px, 92vw)" @close="emit('close')">
    <p v-if="!groups.length" class="muted">{{ t('groups.none') }}</p>
    <el-tree v-else :data="tree" node-key="id" default-expand-all :expand-on-click-node="false" :props="{ label: 'name' }">
      <template #default="{ data }">
        <div class="node">
          <template v-if="renaming === data.id">
            <el-input v-model="renamed" size="small" :aria-label="t('groups.name')" @keyup.enter="rename(data.id)" />
            <el-button link type="primary" @click="rename(data.id)">{{ t('common.save') }}</el-button>
          </template>
          <template v-else>
            <span class="ellipsis">{{ data.name }}</span>
            <span class="tiny muted">{{ t('common.units', { n: data.device_count }, data.device_count) }}</span>
            <span class="spacer" />
            <el-button link type="primary" @click="startRename(data as DeviceGroup)">{{ t('groups.rename') }}</el-button>
            <el-button link type="danger" @click="remove(data as DeviceGroup)">{{ t('common.delete') }}</el-button>
          </template>
        </div>
      </template>
    </el-tree>
    <form class="row add" @submit.prevent="create">
      <el-input v-model="name" maxlength="100" class="name" :placeholder="t('groups.name')" :aria-label="t('groups.name')" />
      <el-tree-select v-model="parent" :data="tree" node-key="id" :props="{ label: 'name' }" check-strictly default-expand-all clearable class="parent" :placeholder="t('groups.root')" :aria-label="t('groups.parent')" />
      <el-button type="primary" native-type="submit" :disabled="!name.trim()">{{ t('groups.create') }}</el-button>
    </form>
  </el-dialog>
</template>

<style scoped>
.node {
  display: flex;
  flex: 1;
  align-items: center;
  gap: var(--s-s);
  min-width: 0;
}
.add {
  gap: var(--s-s);
  margin-top: var(--s-l);
}
.name,
.parent {
  width: 180px;
}
</style>
