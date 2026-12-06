<template>
  <section class="border-t border-gray-100 dark:border-dark-700" data-testid="novelai-addon-pricing">
    <div class="plaza-table max-w-full overflow-x-auto">
      <table class="nai-price-table w-full table-fixed border-collapse text-left text-sm tabular-nums">
        <colgroup><col class="w-[448px] xl:w-[480px] 2xl:w-[560px]" /><col v-for="n in 6" :key="n" /></colgroup>
        <thead>
          <tr class="text-left text-xs font-semibold text-gray-500 dark:text-dark-400">
            <th scope="col">{{ t('modelPlaza.table.model') }}</th>
            <th v-for="slot in slots" :key="slot" scope="col">{{ slot.toUpperCase() }} × {{ t('modelPlaza.novelaiCard.steps') }}</th>
            <th scope="col">{{ t('modelPlaza.novelaiCard.edits') }}</th>
            <th v-for="ref in references" :key="ref.key" scope="col">{{ t(ref.label) }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="model in sorted" :key="model.name" class="border-t border-gray-100 dark:border-dark-800">
            <td><PlazaModelName :name="model.name" /></td>
            <td v-for="slot in slots" :key="slot" class="text-xs leading-5">
              <span v-if="model.image?.novelai?.prices[slot] != null" class="plaza-price">{{ price(model, slot) }}</span>
              <span v-else class="text-gray-400 dark:text-dark-500">{{ t('modelPlaza.novelaiCard.missing') }}</span>
            </td>
            <td class="text-xs leading-5 text-gray-500 dark:text-dark-400">{{ t('modelPlaza.novelaiCard.strength') }}</td>
            <td v-for="ref in references" :key="ref.key" class="text-xs leading-5">
              <template v-if="model.image?.novelai?.[ref.capability]">
                <span class="plaza-price">{{ formatPlazaPrice(ref.usd, 1, 'usd', priceDisplay) }}</span>
                <span class="plaza-unit">{{ t('modelPlaza.novelaiCard.perImage') }}</span>
              </template>
              <span v-else class="text-gray-400 dark:text-dark-500">{{ t(model.image?.novelai ? 'modelPlaza.novelaiCard.unsupported' : 'modelPlaza.novelaiCard.missing') }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p class="px-5 py-3 text-xs text-gray-500 dark:text-dark-400">{{ t('modelPlaza.novelaiCard.note') }}</p>
    <PlazaNovelAINativeTools :pricing="nativeTools" :price-display="priceDisplay" />
    <div v-if="toolRows.length" class="space-y-1 px-5 pb-4 text-xs">
      <h4 class="font-semibold">{{ t('modelPlaza.novelaiAddons.channelTools') }}</h4>
      <p v-for="tool in toolRows" :key="tool.model + tool.key">
        {{ tool.model }} · {{ t(tool.label) }} · <span class="plaza-price">{{ tool.price }}</span><span class="plaza-unit">{{ t('modelPlaza.novelaiCard.perCall') }}</span>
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
const references = [
  { key: 'vibe-transfer', capability: 'vibe', label: 'modelPlaza.novelaiCard.vibe', usd: 0.02 },
  { key: 'precise-reference', capability: 'precise', label: 'modelPlaza.novelaiCard.precise', usd: 0.05 }
] as const
const sorted = computed(() => [...props.models].sort((a, b) => b.name.localeCompare(a.name)))
const tools = { 'encode-vibe': 'encodeVibe', upscale: 'upscale', director: 'director', 'suggest-tags': 'suggestTags' }
function price(model: PlazaModel, key: string) {
  const value = model.image?.novelai?.prices[key]
  return value == null ? t('modelPlaza.novelaiCard.missing') : formatPlazaPrice(value, 1, 'usd', props.priceDisplay)
}
const toolRows = computed(() => sorted.value.flatMap(model =>
  Object.entries(tools).filter(([key]) => model.image?.novelai?.prices[key] != null && (key !== 'encode-vibe' || model.image.novelai.encode))
    .map(([key, label]) => ({ model: model.name, key, label: 'modelPlaza.novelaiAddons.' + label, price: price(model, key) }))
))
</script>

<style scoped>
.nai-price-table { min-width: 1150px; }
.nai-price-table th { @apply px-3 py-2.5; }
.nai-price-table td { @apply px-3 py-3 align-middle; }
.nai-price-table th:first-child, .nai-price-table td:first-child { @apply pl-5 pr-4; }
@media (min-width: 1536px) { .nai-price-table { min-width: 1290px; } }
</style>
