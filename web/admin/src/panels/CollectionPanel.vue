<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { LearningItem } from '@/api/types'
import AppIcon from '@/components/AppIcon.vue'
import AsyncState from '@/components/AsyncState.vue'
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t } = useI18n()
const fmt = useFormat()

const items = useAsync(() => api.devices.learningItems(props.device.id))
const category = ref('')
const opened = ref<LearningItem>()
const categories = computed(() => [...new Set(items.data.value?.map((i) => i.category))])
const shown = computed(() => items.data.value?.filter((i) => !category.value || i.category === category.value) ?? [])
const tint = (hue: number) => `linear-gradient(160deg, hsl(${hue} 55% 72%), hsl(${hue} 50% 48%))`

async function remove(item: LearningItem) {
  if (!(await confirmDanger(t('collection.confirm', { name: item.title }), t('common.delete')))) return
  if (await act(() => api.devices.removeLearningItem(item.id), t('collection.deleted'))) {
    opened.value = undefined
    await items.reload()
  }
}
</script>

<template>
  <AsyncState :loading="items.loading.value" :error="items.error.value" :empty="!items.data.value?.length" :empty-text="t('collection.none')" class="card" @retry="items.reload">
    <div class="row head">
      <el-radio-group v-model="category" :aria-label="t('collection.category')">
        <el-radio-button value="">{{ t('collection.all') }}</el-radio-button>
        <el-radio-button v-for="c in categories" :key="c" :value="c">{{ c }}</el-radio-button>
      </el-radio-group>
      <span class="spacer" />
      <span class="small muted">{{ t('collection.privacy') }}</span>
    </div>
    <div class="items">
      <button v-for="item in shown" :key="item.id" type="button" class="card item" @click="opened = item">
        <span class="photo" :style="{ background: tint(item.hue) }"><AppIcon name="camera" :size="28" /></span>
        <span class="body">
          <strong class="ellipsis">{{ item.title }}</strong>
          <span class="tiny muted">{{ item.category }} · {{ fmt.relative(item.created_at) }}</span>
        </span>
      </button>
    </div>
    <el-dialog :model-value="!!opened" :title="opened?.title" width="440" @close="opened = undefined">
      <template v-if="opened">
        <span class="photo large" :style="{ background: tint(opened.hue) }"><AppIcon name="camera" :size="44" /></span>
        <p>{{ opened.description }}</p>
        <dl class="facts">
          <dt>{{ t('collection.category') }}</dt>
          <dd>{{ opened.category }}</dd>
          <dt>{{ t('collection.word') }}</dt>
          <dd lang="en">{{ opened.foreign_word }}</dd>
          <dt>{{ t('collection.takenAt') }}</dt>
          <dd>{{ fmt.dateTime(opened.created_at) }}</dd>
        </dl>
      </template>
      <template #footer>
        <el-button type="danger" plain @click="opened && remove(opened)">{{ t('common.delete') }}</el-button>
        <el-button @click="opened = undefined">{{ t('common.close') }}</el-button>
      </template>
    </el-dialog>
  </AsyncState>
</template>

<style scoped>
.head {
  margin-bottom: var(--s-m);
}
.items {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: var(--s-m);
}
.item {
  display: flex;
  flex-direction: column;
  padding: 0;
  border: 0;
  overflow: hidden;
  color: var(--c-ink);
  text-align: left;
  cursor: pointer;
}
.photo {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 130px;
  color: #fff;
}
.photo.large {
  height: 200px;
  border-radius: var(--r-banner);
}
.body {
  display: flex;
  flex-direction: column;
  padding: var(--s-s) var(--s-ml) var(--s-m);
}
</style>
