<script setup lang="ts">
// An address for a device whose product line the link did not know.
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import { devicePath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'

const route = useRoute()
const router = useRouter()
const session = useSession()
const id = String(route.params.id)

const { loading, error, reload } = useAsync(async () => {
  const device = await api.devices.get(id)
  const product = await api.products.get(device.product_id)
  const line = session.lines.find((l) => l.categories.includes(product.category))
  await router.replace(line ? { path: devicePath(line.id, id), query: route.query } : session.home)
})
</script>

<template>
  <AsyncState :loading="loading" :error="error" @retry="reload" />
</template>
