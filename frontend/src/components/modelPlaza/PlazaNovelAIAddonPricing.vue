<template>
  <section class="border-t border-gray-100 dark:border-dark-700" data-testid="novelai-addon-pricing">
    <div class="plaza-table max-w-full overflow-x-auto">
      <table class="nai-price-table w-full table-fixed border-collapse text-left text-sm tabular-nums">
        <colgroup><col class="w-[448px] xl:w-[480px] 2xl:w-[560px]" /><col v-for="n in 6" :key="n" /></colgroup>
        <thead class="text-xs text-gray-500 dark:text-dark-400">
          <tr>
            <th scope="col">{{ t('modelPlaza.table.model') }}</th>
            <th v-for="slot in slots" :key="slot" scope="col">{{ slot.toUpperCase() }} × {{ t('modelPlaza.novelaiCard.steps') }}</th>
            <th scope="col">{{ t('modelPlaza.novelaiCard.edits') }}</th>
            <th scope="col">{{ t('modelPlaza.novelaiCard.vibe') }}</th>
            <th scope="col">{{ t('modelPlaza.novelaiCard.precise') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="model in sorted" :key="model.name" class="border-t border-gray-100 dark:border-dark-800">
            <th scope="row"><PlazaModelName :name="model.name" /></th>
            <td v-for="slot in slots" :key="slot">{{ price(model, slot) }}</td>
            <td>{{ t('modelPlaza.novelaiCard.strength') }}</td>
            <td>{{ reference(model, 'vibe', 'vibe-transfer') }}</td>
            <td>{{ reference(model, 'precise', 'precise-reference') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p class="px-5 py-3 text-xs text-gray-500 dark:text-dark-400">{{ t('modelPlaza.novelaiCard.note') }}</p>
    <PlazaNovelAINativeTools :pricing="nativeTools" :price-display="priceDisplay" />
    <div v-if="toolRows.length" class="space-y-1 px-5 pb-4 text-xs">
      <h4 class="font-semibold">{{ t('modelPlaza.novelaiAddons.channelTools') }}</h4>
      <p v-for="tool in toolRows" :key="tool.model + tool.key">
        {{ tool.model }} · {{ t(tool.label) }} · {{ tool.price }} {{ t('modelPlaza.novelaiCard.perCall') }}
      </p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { NovelAINativeToolPricing, PlazaModel } from '@/api/modelPlaza'
import { formatPlazaPrice, type PlazaPriceDisplay } from '@/utils/plazaCurrency'
import PlazaModelName from './PlazaModelName.vue'

import PlazaNovelAINativeTools from './PlazaNovelAINativeTools.vue'

const props = defineProps<{ models: PlazaModel[]; priceDisplay?: PlazaPriceDisplay; nativeTools?: NovelAINativeToolPricing }>()
const { t } = useI18n()
const slots = ['1mp', '2mp', '3mp']
const sorted = computed(() => [...props.models].sort((a, b) => b.name.localeCompare(a.name)))
const tools = { 'encode-vibe': 'encodeVibe', upscale: 'upscale', director: 'director', 'suggest-tags': 'suggestTags' }
function price(model: PlazaModel, key: string) {
  const value = model.image?.novelai?.prices[key]
  return value == null ? t('modelPlaza.novelaiCard.missing') : formatPlazaPrice(value, 1, 'usd', props.priceDisplay)
}
function reference(model: PlazaModel, capability: 'vibe' | 'precise', key: string) {
  const card = model.image?.novelai
  if (!card) return t('modelPlaza.novelaiCard.missing')
  if (!card[capability]) return t('modelPlaza.novelaiCard.unsupported')
  const value = price(model, key)
  return card.prices[key] == null ? value : `${value} ${t('modelPlaza.novelaiCard.perImage')}`
}
const toolRows = computed(() => sorted.value.flatMap(model =>
  Object.entries(tools).filter(([key]) => model.image?.novelai?.prices[key] != null && (key !== 'encode-vibe' || model.image.novelai.encode))
    .map(([key, label]) => ({ model: model.name, key, label: 'modelPlaza.novelaiAddons.' + label, price: price(model, key) }))
))
</script>

<style scoped>
.nai-price-table { min-width: 1150px; }
.nai-price-table th, .nai-price-table td { padding: 0.75rem; }
.nai-price-table th:first-child { padding-left: 1.25rem; }
@media (min-width: 1536px) { .nai-price-table { min-width: 1290px; } }
</style>
