import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import Toggle from '@/components/common/Toggle.vue'
import AccountStatusCheckSection from '../AccountStatusCheckSection.vue'
import OpenAIAccountOptions from '../OpenAIAccountOptions.vue'
import { useOpenAIAccountOptions } from '../useOpenAIAccountOptions'
import { useAccountStatusCheckForm, type AccountStatusCheckForm } from '../useAccountStatusCheckForm'
import { caps, config, zhI18n } from './fixtures'

const mocks = vi.hoisted(() => ({
  caps: vi.fn(), get: vi.fn(), put: vi.fn(), run: vi.fn(), changed: vi.fn(), showError: vi.fn(), showSuccess: vi.fn()
}))
const auth = vi.hoisted(() => ({ isObserver: false }))
vi.mock('../capabilities', () => ({ loadAccountStatusCheckCapabilities: mocks.caps }))
vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  getAccountStatusCheck: mocks.get,
  updateAccountStatusCheck: mocks.put,
  runAccountStatusCheck: mocks.run
}))
vi.mock('../useAccountStatusChecks', () => ({ notifyAccountStatusCheckChanged: mocks.changed }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: mocks.showError, showSuccess: mocks.showSuccess }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))

enableAutoUnmount(afterEach)

const Host = defineComponent({
  props: {
    platform: { type: String, default: 'openai' }, type: { type: String, default: 'oauth' },
    accountId: { type: Number, default: undefined }, parentId: { type: Number, default: undefined }, show: { type: Boolean, default: true }
  },
  setup(props, { expose }) {
    const source = { open: () => props.show, platform: () => props.platform, parentAccountId: () => props.parentId,
      ...(props.accountId === undefined ? {} : { accountId: () => props.accountId }) }
    const form = useAccountStatusCheckForm(source)
    expose({ form })
    return () => h(AccountStatusCheckSection)
  }
})

async function mountHost(props: Record<string, unknown> = {}) {
  const wrapper = mount(Host, { props, global: { plugins: [zhI18n()], stubs: { Toggle } } })
  await flushPromises()
  return wrapper
}
const formOf = (wrapper: Awaited<ReturnType<typeof mountHost>>) => (wrapper.vm as unknown as { form: AccountStatusCheckForm }).form
const section = '[data-testid="account-status-check-section"]'
const toggle = '[data-testid="account-status-check-toggle"]'
const checkToggle = '[data-testid="account-status-check-check-toggle"]'
const savedAccount = (id = 42) => ({ id, platform: 'openai', type: 'apikey', proxy_id: null }) as any

beforeEach(() => {
  Object.values(mocks).forEach(mock => mock.mockReset())
  auth.isObserver = false
  mocks.caps.mockResolvedValue(caps())
  mocks.get.mockResolvedValue(config())
  mocks.put.mockImplementation(async (id: number, body: object) => config({ account_id: id, ...body }))
  mocks.run.mockResolvedValue({ started: true })
})

describe('OpenAI 账号配置', () => {
  function optionsHost() {
    let options!: ReturnType<typeof useOpenAIAccountOptions>
    const wrapper = mount(defineComponent({
      props: { id: Number, enabled: Boolean, closed: Boolean, off: Boolean },
      setup(props) {
        options = useOpenAIAccountOptions({
          open: () => !props.closed, platform: () => 'openai', accountId: () => props.id,
          defaultEnabled: () => props.enabled,
          extra: () => props.off ? { openai_astra_video_bridge: false } : undefined
        })
        return () => h(OpenAIAccountOptions, { modelValue: options.bridge.value, 'onUpdate:modelValue': (value: boolean) => { options.bridge.value = value } })
      }
    }), { global: { plugins: [zhI18n()] } })
    return { wrapper, options }
  }

  it('新增账号无需 ID，视频默认开，检测参数取自服务端', async () => {
    const { wrapper, options } = optionsHost()
    await flushPromises()
    expect(mocks.get).not.toHaveBeenCalled()
    expect(wrapper.find(section).exists()).toBe(true)
    expect(options.bridge.value).toBe(true)
    expect(options.status.draft.value?.enabled).toBe(false)
    await wrapper.setProps({ enabled: true })
    expect(options.status.draft.value?.model).toBe('gpt-6.3-astra')
    expect(options.status.draft.value?.enabled).toBe(true)
    expect(wrapper.find('[data-testid="account-status-check-run"]').exists()).toBe(false)
    await wrapper.get('[data-testid="astra-video-bridge"]').trigger('click')
    await wrapper.get(toggle).trigger('click')
    expect(options.initial({ extra: { tag: 'a' } })).toMatchObject({ extra: { tag: 'a', openai_astra_video_bridge: false }, initial_status_check: { enabled: false } })
    await wrapper.setProps({ closed: true })
    expect(options.bridge.value).toBe(true)
    expect(options.status.draft.value).toBeNull()
  })

  it('未触碰的导入设置保留原值，切换编辑对象后只读取该对象', async () => {
    const { wrapper, options } = optionsHost()
    await flushPromises()
    const item = { extra: { openai_astra_video_bridge: false } }
    expect(options.initial(item)).toEqual(item)
    await wrapper.setProps({ id: 17, off: true })
    await flushPromises()
    expect(options.bridge.value).toBe(false)
    expect(mocks.get).toHaveBeenCalledWith(17)
    options.bridge.value = false
    await wrapper.setProps({ id: 18, off: false })
    expect(options.bridge.value).toBe(true)
  })

  it('批量只对更新成功的重复账号提交已修改的检测项', async () => {
    const { options } = optionsHost()
    await flushPromises()
    const result = { total: 3, created: 1, updated: 1, failed: 0, skipped: 1, items: [
      { index: 1, action: 'created' as const, account_id: 1 }, { index: 2, action: 'updated' as const, account_id: 2 }, { index: 3, action: 'skipped' as const, account_id: 3 }
    ] }
    await options.applyToUpdated(result)
    expect(mocks.put).not.toHaveBeenCalled()
    options.status.draft.value!.enabled = true
    await options.applyToUpdated(result, options.status.changedSettings())
    expect(mocks.put).toHaveBeenCalledTimes(1)
    expect(mocks.put).toHaveBeenCalledWith(2, expect.objectContaining({ enabled: true }))
  })
})

describe('状态检测独立编辑区', () => {
  it.each(['oauth', 'apikey', 'setup-token'])('OpenAI %s 均可读取状态配置', async type => {
    const wrapper = await mountHost({ type, accountId: 42 })
    expect(wrapper.find(section).exists()).toBe(true)
    expect(mocks.get).toHaveBeenCalledWith(42)
    expect((wrapper.get('[data-testid="account-status-check-model"]').element as HTMLInputElement).value).toBe('gpt-6-astra')
  })

  it('非 OpenAI 隐藏且不读取状态接口', async () => {
    const wrapper = await mountHost({ platform: 'anthropic', accountId: 42 })
    expect(wrapper.find(section).exists()).toBe(false)
    expect(mocks.get).not.toHaveBeenCalled()
  })

  it('读取失败时不展示配置并保留明确错误', async () => {
    mocks.get.mockRejectedValue({ message: 'database down' })
    const wrapper = await mountHost({ accountId: 42 })
    expect(wrapper.get('[data-testid="account-status-check-load-error"]').text()).toContain('database down')
    expect(wrapper.find(toggle).exists()).toBe(false)
  })

  it('读不到能力时隐藏该模块', async () => {
    mocks.caps.mockResolvedValue(null)
    const wrapper = await mountHost({ accountId: 42 })
    expect(wrapper.find(section).exists()).toBe(false)
    expect(mocks.get).not.toHaveBeenCalled()
  })

  it('仅提交状态模块字段，开关与自动检测彼此独立', async () => {
    const wrapper = await mountHost({ accountId: 42 })
    await wrapper.get(checkToggle).trigger('click')
    await wrapper.get('[data-testid="account-status-check-interval"]').setValue('10')
    await formOf(wrapper).saveEdited(savedAccount())
    expect(mocks.put).toHaveBeenCalledWith(42, {
      enabled: true, check_enabled: false, interval_minutes: 10, model: 'gpt-6-astra', reasoning_effort: 'low', timeout_seconds: 600,
      disable_on_degraded: false, reopen_on_recovered: false
    })
    expect(mocks.changed).toHaveBeenCalledTimes(1)
  })

  it('新授权账号的两个调度开关都开启，模型来自服务端', async () => {
    mocks.get.mockResolvedValue(config({ model: 'gpt-6.3-astra', disable_on_degraded: true, reopen_on_recovered: true }))
    const wrapper = await mountHost({ accountId: 42 })
    expect(wrapper.get('[data-testid="account-status-check-disable-on-degraded"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="account-status-check-reopen-on-recovered"]').attributes('aria-checked')).toBe('true')
    expect((wrapper.get('[data-testid="account-status-check-model"]').element as HTMLInputElement).value).toBe('gpt-6.3-astra')
    expect(mocks.put).not.toHaveBeenCalled()
  })

  it('保留已关闭的降智和恢复策略，各自单独提交', async () => {
    const closeToggle = '[data-testid="account-status-check-disable-on-degraded"]'
    const reopenToggle = '[data-testid="account-status-check-reopen-on-recovered"]'
    const wrapper = await mountHost({ accountId: 42 })
    expect(wrapper.text()).toContain('降智时关闭调度')
    expect(wrapper.text()).toContain('恢复后打开调度')
    expect(wrapper.get(reopenToggle).attributes('aria-checked')).toBe('false')
    await wrapper.get(closeToggle).trigger('click')
    await formOf(wrapper).saveEdited(savedAccount())
    expect(mocks.put).toHaveBeenLastCalledWith(42, expect.objectContaining({ check_enabled: true, disable_on_degraded: true, reopen_on_recovered: false }))
  })

  it('两个开关没有前提条件：没开降智关调度、自动检测关闭时也能开恢复后打开调度', async () => {
    const reopenToggle = '[data-testid="account-status-check-reopen-on-recovered"]'
    mocks.get.mockResolvedValue(config({ check_enabled: false }))
    const wrapper = await mountHost({ accountId: 42 })
    expect(wrapper.find('[data-testid="account-status-check-disable-on-degraded"]').exists()).toBe(true)
    await wrapper.get(reopenToggle).trigger('click')
    await formOf(wrapper).saveEdited(savedAccount())
    expect(mocks.put).toHaveBeenLastCalledWith(42, expect.objectContaining({ check_enabled: false, disable_on_degraded: false, reopen_on_recovered: true }))
  })

  it('模块主开关可独立关闭并手动立即检测', async () => {
    const wrapper = await mountHost({ accountId: 42 })
    await wrapper.get(toggle).trigger('click')
    await formOf(wrapper).saveEdited(savedAccount())
    expect(mocks.put).toHaveBeenCalledWith(42, expect.objectContaining({ enabled: false }))

    mocks.get.mockResolvedValue(config())
    const reopened = await mountHost({ accountId: 42 })
    await reopened.get('[data-testid="account-status-check-run"]').trigger('click')
    await flushPromises()
    expect(mocks.run).toHaveBeenCalledWith(42)
    expect(mocks.changed).toHaveBeenCalledTimes(2)
  })

  it('没填模型时不提供无效的立即检测', async () => {
    mocks.get.mockResolvedValue(config({ model: '', plan_id: null }))
    const wrapper = await mountHost({ accountId: 42 })
    expect(wrapper.find('[data-testid="account-status-check-run"]').exists()).toBe(false)
    await formOf(wrapper).runNow()
    expect(mocks.run).not.toHaveBeenCalled()
  })

  it('影子账号显示只读继承说明，不提交或手动运行', async () => {
    mocks.get.mockResolvedValue(config({ inherited_from_account_id: 7 }))
    const wrapper = await mountHost({ accountId: 42, parentId: 7 })
    expect(wrapper.get('[data-testid="account-status-check-inherited"]').text()).toContain('只读继承母账号')
    await wrapper.get(toggle).trigger('click')
    await formOf(wrapper).saveEdited(savedAccount())
    await formOf(wrapper).runNow()
    expect(mocks.put).not.toHaveBeenCalled()
    expect(mocks.run).not.toHaveBeenCalled()
  })

  it('不覆盖其他账号的编辑上下文', async () => {
    const wrapper = await mountHost({ accountId: 42 })
    await expect(formOf(wrapper).saveEdited(savedAccount(43))).resolves.toMatchObject({ id: 43 })
    expect(mocks.put).not.toHaveBeenCalled()
  })
})
