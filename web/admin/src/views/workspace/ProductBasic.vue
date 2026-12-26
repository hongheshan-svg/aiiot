<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import { useAsync } from '@/lib/useAsync'
import type { ProductPatch } from '@/api/services'
import type { Product, ProtocolAdapter } from '@/api/types'
import { transportChoice, type ToyTransport } from '@/derive/transport'
import { useSession } from '@/stores/session'
import { act, confirmDanger } from '@/lib/actions'
import '@/i18n/admin'

const props = defineProps<{ product: Product; adapter?: ProtocolAdapter }>()
const emit = defineEmits<{ update: [patch: ProductPatch] }>()
const { t } = useI18n()
const session = useSession()
const manage = computed(() => session.can('product.manage'))

// Behind a gateway the link is the gateway's, and so is the product that decides.
const behind = useAsync(async () => (await api.devices.list({ product_id: props.product.id, behind_gateway: true, limit: 1 })).items.length > 0)

async function plaintext(value: string | number | boolean) {
  const on = value === true
  if (on && !(await confirmDanger(t('product.plaintextConfirm'), t('product.allow')))) return
  emit('update', { allow_plaintext_control: on })
}

async function proof(value: string | number | boolean) {
  const on = value === true
  // Turning it on voids activation codes already handed out.
  if (on && !(await confirmDanger(t('product.confirmProof'), t('common.confirm')))) return
  emit('update', { require_proof: on })
}

const transport = computed(() => transportChoice(props.product, props.adapter))
function connectBy(value: string | number | boolean | undefined) {
  if (transport.value) emit('update', transport.value.patch(value as ToyTransport))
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
        <dd class="mono">{{ product.protocol || '—' }}</dd>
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
          <el-switch :model-value="product.require_proof" :disabled="!manage" :aria-label="t('product.requireProof')" @change="proof" />
          <p class="small muted">{{ t('product.requireProofHelp') }}</p>
        </dd>
        <template v-if="product.check_in_url">
          <dt>{{ t('product.checkIn') }}</dt>
          <dd>
            <code class="mono wrap-any">{{ product.check_in_url }}</code>
            <el-button link type="primary" @click="copy">{{ t('common.copy') }}</el-button>
          </dd>
        </template>
        <template v-if="product.connection?.length">
          <dt>{{ t('product.connection') }}</dt>
          <dd>
            <div v-for="c in product.connection" :key="c.name"><span class="muted">{{ c.name }}</span> <code class="mono wrap-any">{{ c.value }}</code></div>
          </dd>
        </template>
        <template v-if="transport">
          <dt>{{ t('product.transport.label') }}</dt>
          <dd>
            <el-radio-group class="transports" :model-value="transport.current" :disabled="!manage" :aria-label="t('product.transport.label')" @change="connectBy">
              <el-radio value="websocket">{{ t('product.transport.websocket') }}</el-radio>
              <el-radio value="mqtt">{{ t('product.transport.mqtt') }}</el-radio>
            </el-radio-group>
            <p class="small muted">{{ t(`product.transport.${transport.current}Help`) }} {{ t('product.transport.nextStart') }}</p>
            <el-alert v-if="transport.unserved" type="warning" show-icon :closable="false" :title="t('product.transport.unserved')" />
          </dd>
        </template>
        <dt>{{ t('product.plaintext') }}</dt>
        <dd>
          <el-switch :model-value="product.allow_plaintext_control" :disabled="!manage" :aria-label="t('product.plaintext')" @change="plaintext" />
          <p class="small muted">{{ t('product.plaintextHelp') }}</p>
          <el-alert v-if="behind.data.value" type="info" show-icon :closable="false" :title="t('adm.defaults.gatewayNote')" />
          <el-alert v-if="product.allow_plaintext_control" type="error" show-icon :closable="false" :title="t('product.plaintextWarning')" />
        </dd>
      </dl>
    </section>
  </div>
</template>

<style scoped>
p {
  margin: var(--s-xxs) 0 0;
}
.transports {
  flex-direction: column;
  align-items: flex-start;
}
/* A long choice wraps instead of running out of the card. */
.transports :deep(.el-radio) {
  height: auto;
  margin-right: 0;
  white-space: normal;
}
dd.row {
  align-content: center;
}
</style>
