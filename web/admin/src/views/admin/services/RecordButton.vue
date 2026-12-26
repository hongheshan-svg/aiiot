<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { record } from '@/lib/wav'

/** The recording as a base64 WAV file; empty for none. */
const audio = defineModel<string>({ required: true })
const { t } = useI18n()
const running = ref<Awaited<ReturnType<typeof record>> | null>(null)
const busy = ref(false)

async function toggle() {
  busy.value = true
  try {
    if (running.value) {
      const current = running.value
      running.value = null
      audio.value = await current.stop()
    } else {
      audio.value = ''
      running.value = await record()
    }
  } catch {
    running.value = null
    ElMessage.error(t('adm.svc.noMicrophone'))
  } finally {
    busy.value = false
  }
}
// Leaving releases the microphone.
onUnmounted(() => void running.value?.stop().catch(() => undefined))
</script>

<template>
  <div class="row wrap">
    <el-button :type="running ? 'danger' : 'default'" :loading="busy" @click="toggle">
      {{ t(running ? 'adm.svc.stopRecording' : audio ? 'adm.svc.recordAgain' : 'adm.svc.record') }}
    </el-button>
    <template v-if="audio">
      <audio controls :src="`data:audio/wav;base64,${audio}`" />
      <el-button text @click="audio = ''">{{ t('adm.svc.dropRecording') }}</el-button>
    </template>
  </div>
</template>
