import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { getNovelAIPricing } from '@/api/admin/groups'
import type { PricingFormEntry, IntervalFormEntry } from '@/components/admin/channel/types'
import { createDefaultTimePricingForm, formIntervalsToAPI } from '@/components/admin/channel/types'
import NovelAIGroupPricing from '../NovelAIGroupPricing.vue'

vi.mock('@/api/admin/groups', () => ({ getNovelAIPricing: vi.fn() }))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

describe('NovelAI group prices', () => {
  it('shows server prices, opts in explicitly and retains saved pixel rules when disabled', async () => {
    vi.mocked(getNovelAIPricing).mockResolvedValue({
      max_small_pixels: 1048576,
      rows: [{ model: 'nai-diffusion-4-5-full', small_usd: 0, vibe_usd: 0.07, precise_usd: 0.06 }],
    })
    const entries = reactive<PricingFormEntry[]>([])
    const wrapper = mount(NovelAIGroupPricing, { props: { allowGeneration: true, enabled: false, entries } })
    await flushPromises()
    expect(wrapper.text()).toContain('$0.07')
    expect(wrapper.text()).toContain('$0.06')
    expect(wrapper.find('[data-testid="novelai-add-price"]').exists()).toBe(false)
    await wrapper.get('[data-testid="novelai-custom-pricing"]').setValue(true)
    expect(wrapper.emitted('update:enabled')).toEqual([[true]])
    await wrapper.setProps({ enabled: true })
    await wrapper.get('[data-testid="novelai-add-price"]').trigger('click')
    const first = wrapper.emitted('add')![0][0] as IntervalFormEntry
    expect(first).toMatchObject({ min_tokens: 1, max_tokens: 1048576, per_request_price: null })
    entries.push({
      billing_mode: 'image', models: ['nai-diffusion-4-5-*'], intervals: [first],
      per_request_price: null, input_price: null, output_price: null, cache_write_price: null,
      cache_read_price: null, image_input_price: null, image_output_price: null,
      time_pricing: createDefaultTimePricingForm(),
    })
    await flushPromises()
    const fields = wrapper.findAll('input[type="number"]')
    expect(fields).toHaveLength(3)
    await fields[2].setValue('0.01')
    expect(formIntervalsToAPI(entries[0].intervals)[0].per_request_price).toBe(0.01)
    await fields[2].setValue('0')
    expect(formIntervalsToAPI(entries[0].intervals)[0].per_request_price).toBe(0)
    await wrapper.setProps({ enabled: false })
    expect(wrapper.find('input[type="number"]').exists()).toBe(false)
    expect(entries[0].intervals).toHaveLength(1)
    wrapper.unmount()
  })
})
