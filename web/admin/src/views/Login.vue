<script setup lang="ts">
import type { FormInstance, FormRules } from 'element-plus'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { backend } from '@/api'
import AppIcon from '@/components/AppIcon.vue'
import BrandMark from '@/components/BrandMark.vue'
import HeaderTools from '@/components/HeaderTools.vue'
import { errorText } from '@/lib/errors'
import { useSession } from '@/stores/session'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()

const form = ref<FormInstance>()
const model = reactive({ username: '', password: '' })
const busy = ref(false)
const failure = ref<unknown>(null)
const rules = computed<FormRules>(() => ({
  username: [{ required: true, message: t('login.usernameRequired'), trigger: 'blur' }],
  password: [{ required: true, message: t('login.passwordRequired'), trigger: 'blur' }],
}))

const demos = [
  { username: 'platform', role: 'platform_admin' },
  { username: 'admin', role: 'tenant_admin' },
]

async function submit() {
  if (!(await form.value?.validate().catch(() => false))) return
  busy.value = true
  failure.value = null
  try {
    await session.login(model.username, model.password)
    const next = route.query.next
    await router.push(typeof next === 'string' ? next : session.home)
  } catch (e) {
    failure.value = e
  } finally {
    busy.value = false
  }
}

function useDemo(username: string) {
  model.username = username
  // Fake sign-in accepts any password; this is not a credential.
  model.password = 'demo'
  void submit()
}
</script>

<template>
  <div class="login">
    <div class="tools"><HeaderTools language-only /></div>
    <div class="card box">
      <BrandMark :name="backend === 'fake' ? t('app.demoBrand') : 'aiiot'" :size="64" />
      <h1>{{ t('login.title') }}</h1>
      <p class="muted">{{ t('login.subtitle') }}</p>
      <el-alert v-if="session.expired && !failure" type="warning" :title="t('errors.auth.token_expired')" :closable="false" show-icon />
      <el-alert v-if="failure" type="error" :title="errorText(failure)" :closable="false" show-icon />
      <el-form ref="form" :model="model" :rules="rules" label-position="top" @submit.prevent="submit">
        <el-form-item :label="t('login.username')" prop="username">
          <el-input v-model="model.username" autocomplete="username" size="large" />
        </el-form-item>
        <el-form-item :label="t('login.password')" prop="password">
          <el-input v-model="model.password" type="password" show-password autocomplete="current-password" size="large" />
        </el-form-item>
        <el-button type="primary" size="large" native-type="submit" :loading="busy" class="submit">{{ t('login.submit') }}</el-button>
      </el-form>

      <div v-if="backend === 'fake'" class="demos">
        <p class="small muted">{{ t('login.demoTitle') }}</p>
        <button v-for="d in demos" :key="d.username" type="button" class="demo" @click="useDemo(d.username)">
          <AppIcon :name="d.role === 'platform_admin' ? 'globe' : 'user'" />
          <span>
            <strong>{{ d.username }}</strong>
            <span class="small muted">{{ t(`login.demoRole.${d.role}`) }}</span>
          </span>
          <AppIcon name="next" :size="14" />
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.login {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 100vh;
  padding: var(--s-xxl);
  background:
    radial-gradient(520px 380px at 25% 8%, var(--halo-left), transparent 70%),
    radial-gradient(640px 420px at 75% 12%, var(--halo-right), transparent 70%);
}
.tools {
  position: absolute;
  top: var(--s-l);
  right: var(--s-xl);
}
.box {
  display: flex;
  flex-direction: column;
  width: 420px;
  max-width: 100%;
  padding: 32px;
}
h1 {
  margin-top: var(--s-l);
  font-size: 26px;
  line-height: 34px;
}
.box > p {
  margin: var(--s-xxs) 0 var(--s-xl);
}
.el-alert {
  margin-bottom: var(--s-l);
}
.submit {
  width: 100%;
  margin-top: var(--s-xs);
}
.demos {
  margin-top: var(--s-xl);
  border-top: 1px solid var(--c-hairline);
}
.demos p {
  margin: var(--s-l) 0 var(--s-xs);
}
.demo {
  display: flex;
  align-items: center;
  gap: var(--s-m);
  width: 100%;
  margin-top: var(--s-xs);
  padding: var(--s-s) var(--s-ml);
  border: 1px solid var(--c-hairline);
  border-radius: var(--r-banner);
  background: transparent;
  color: var(--c-ink);
  text-align: left;
  cursor: pointer;
}
.demo:hover {
  border-color: var(--c-primary);
  background: var(--c-primary-tint);
}
.demo > span:nth-child(2) {
  display: flex;
  flex: 1;
  flex-direction: column;
}
</style>
