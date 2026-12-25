<script setup lang="ts">
// What an account without the grant sees in place of conversations.
import { useI18n } from 'vue-i18n'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

const { t } = useI18n()
const session = useSession()
</script>

<template>
  <section class="card stack">
    <h2>{{ t('adm.talk.grantTitle') }}</h2>
    <p>{{ t('adm.talk.grantWhat') }}</p>
    <p class="muted">{{ t('adm.talk.grantWho') }}</p>
    <div v-if="session.can('account.read')">
      <router-link to="/platform/admins"><el-button>{{ t('adm.talk.grantGo') }}</el-button></router-link>
    </div>
  </section>
</template>
