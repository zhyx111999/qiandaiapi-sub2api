import { computed, ref, watch } from 'vue'
import type { CodexSessionImportResult } from '@/types'
import type { AccountStatusCheckSettings } from './types'
import { updateAccountStatusCheck } from './api'
import { useAccountStatusCheckForm, type AccountStatusCheckFormSource } from './useAccountStatusCheckForm'

type Extra = Record<string, unknown>

export function useOpenAIAccountOptions(source: AccountStatusCheckFormSource & { extra?: () => Extra | null | undefined }) {
  const status = useAccountStatusCheckForm(source)
  const selected = ref<boolean>()
  const bridge = computed({
    get: () => selected.value ?? (source.extra?.()?.openai_astra_video_bridge !== false),
    set: (enabled: boolean) => { selected.value = enabled }
  })
  watch([source.open, source.platform, () => source.accountId?.()], () => { selected.value = undefined })

  // 缺省由后端按凭据类型初始化；不覆盖重复导入的已保存选项。
  function initial<T extends { extra?: Extra }>(payload: T) {
    if (!source.open() || source.platform() !== 'openai') return payload
    const settings = status.changedSettings()
    return {
      ...payload,
      ...(selected.value === undefined ? {} : { extra: { ...payload.extra, openai_astra_video_bridge: selected.value } }),
      ...(settings ? { initial_status_check: settings } : {})
    }
  }

  async function applyToUpdated(result: CodexSessionImportResult, settings?: AccountStatusCheckSettings) {
    if (!settings) return
    for (const item of result.items ?? []) {
      if (item.action === 'updated' && item.account_id) await updateAccountStatusCheck(item.account_id, settings)
    }
  }

  return { bridge, status, initial, applyToUpdated }
}
