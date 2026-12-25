import { ElMessage, ElMessageBox } from 'element-plus'
import { i18n } from '@/i18n'
import { errorDetails } from './errors'

/** Runs a write; says what happened either way. */
export async function act(run: () => Promise<unknown>, success?: string): Promise<boolean> {
  try {
    await run()
    if (success) ElMessage.success(success)
    return true
  } catch (e) {
    ElMessage.error({ message: errorDetails(e), customClass: 'multiline' })
    return false
  }
}

/** True when the user confirms something that cannot be taken back. */
export async function confirmDanger(message: string, confirm: string): Promise<boolean> {
  try {
    await ElMessageBox.confirm(message, i18n.global.t('common.confirmTitle'), {
      type: 'warning',
      confirmButtonText: confirm,
      confirmButtonClass: 'el-button--danger',
      cancelButtonText: i18n.global.t('common.cancel'),
    })
    return true
  } catch {
    return false
  }
}
