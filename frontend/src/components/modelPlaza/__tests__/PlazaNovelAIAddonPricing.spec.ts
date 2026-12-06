import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import PlazaNovelAIAddonPricing from '../PlazaNovelAIAddonPricing.vue'
import { novelAIPixelModel } from './plazaFixtures'
import zh from '@/i18n/locales/zh/dashboard'
import en from '@/i18n/locales/en/dashboard'

describe('NovelAI channel card', () => {
  it.each(['zh', 'en'] as const)('shows the raw card values, capabilities and missing rows (%s)', async locale => {
    const model = novelAIPixelModel([1, 2, 3, 4, 5])
    model.image!.novelai = { prices: { '1mp': 9.99, '2mp': 0, 'vibe-transfer': 1.12, 'encode-vibe': 0.37 }, vibe: true, precise: false, encode: true }
    const wrapper = mount(PlazaNovelAIAddonPricing, { props: { models: [model] }, global: {
      stubs: { PlazaModelName: true }, plugins: [createI18n({ legacy: false, locale, messages: { zh, en } })]
    } })
    const strings = { zh, en }[locale].modelPlaza.novelaiCard
    expect(wrapper.findAll('.nai-price-table thead th')).toHaveLength(7)
    expect(wrapper.text()).toContain('$9.99')
    expect(wrapper.text()).toContain('$0.00')
    expect(wrapper.text()).toContain(strings.missing)
    expect(wrapper.text()).toContain(strings.unsupported)
    expect(wrapper.text()).toContain('$1.12')
    expect(wrapper.text()).toContain('$0.37')
    expect(wrapper.text()).toContain(strings.note)
    expect(wrapper.findAll('[data-testid="novelai-native-tools"] tbody tr')).toHaveLength(4)
    // A group with no channel tool labels must still render all four native tools.
    const withoutTools = { ...model, image: { ...model.image!, novelai: { ...model.image!.novelai!, prices: { '1mp': 9.99 } } } }
    await wrapper.setProps({ models: [withoutTools] })
    expect(wrapper.findAll('[data-testid="novelai-native-tools"] tbody tr')).toHaveLength(4)
    expect(wrapper.find('.nai-price-table').text()).toContain('$9.99')
    wrapper.unmount()
  })
})
