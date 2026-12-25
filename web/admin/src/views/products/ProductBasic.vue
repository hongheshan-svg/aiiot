<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Product } from '@/api/types'
import { act, confirmDanger } from '@/lib/actions'

const props = defineProps<{ product: Product }>()
const emit = defineEmits<{ requireProof: [value: boolean] }>()
const { t } = useI18n()

async function proof(value: string | number | boolean) {
  const on = value === true
  // Turning it on voids activation codes already handed out.
  if (on && !(await confirmDanger(t('product.confirmProof'), t('common.confirm')))) return
  emit('requireProof', on)
}

const copy = () => act(() => navigator.clipboard.writeText(props.product.check_in_url), t('common.copied'))
</script>

<template>
  <div class="grid grid-2">
    <section class="card">
      <div class="card-head"><h2>{{ t('product.definition') }}</h2></div>
      <dl class="facts">
        <dt>{{ t('product.key') }}</dt>
        <dd class="mono">{{ product.key }}</dd>
        <dt>{{ t('product.protocol') }}</dt>
        <dd class="mono">{{ product.protocol }}</dd>
        <dt>{{ t('product.capabilities') }}</dt>
        <dd class="row">
          <el-tag v-for="c in product.capabilities" :key="c" type="info" disable-transitions>{{ t(`capability.${c}`) }}</el-tag>
        </dd>
        <template v-if="product.board_types.length">
          <dt>{{ t('product.boards') }}</dt>
          <dd class="mono">{{ product.board_types.join(', ') }}</dd>
        </template>
        <dt>{{ t('product.statusLabel') }}</dt>
        <dd>{{ t(`product.status.${product.status}`) }}</dd>
      </dl>
    </section>

    <section class="card">
      <div class="card-head"><h2>{{ t('product.access') }}</h2></div>
      <dl class="facts">
        <dt>{{ t('product.provisioning') }}</dt>
        <dd>
          <strong>{{ t(`provisioning.${product.provisioning}`) }}</strong>
          <p class="small muted">{{ t(`provisioning.help.${product.provisioning}`) }}</p>
        </dd>
        <dt>{{ t('product.requireProof') }}</dt>
        <dd>
          <el-switch :model-value="product.require_proof" :aria-label="t('product.requireProof')" @change="proof" />
          <p class="small muted">{{ t('product.requireProofHelp') }}</p>
        </dd>
        <dt>{{ t('product.checkIn') }}</dt>
        <dd>
          <code class="mono wrap-any">{{ product.check_in_url }}</code>
          <el-button link type="primary" @click="copy">{{ t('common.copy') }}</el-button>
        </dd>
      </dl>
    </section>
  </div>
</template>

<style scoped>
p {
  margin: var(--s-xxs) 0 0;
}
dd.row {
  align-content: center;
}
</style>
