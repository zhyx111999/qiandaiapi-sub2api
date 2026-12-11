<template>
  <div
    v-if="adjustments.length"
    class="mt-1.5 flex flex-wrap items-center gap-1 text-[10px] leading-4"
    data-base-price-multipliers
    :title="t('modelPlaza.table.basePriceMultiplierHint')"
  >
    <span class="font-medium text-amber-700 dark:text-amber-300">{{ t('modelPlaza.table.separatePricing') }}</span>
    <span
      v-for="adjustment in adjustments"
      :key="adjustment.field"
      class="rounded bg-amber-50 px-1.5 py-0.5 text-amber-800 dark:bg-amber-900/20 dark:text-amber-200"
      :data-price-field="adjustment.field"
    >
      {{ t(`modelPlaza.table.basePriceFields.${adjustment.field}`) }} {{ multiplierText(adjustment) }}×
    </span>
    <span class="basis-full text-gray-500 dark:text-dark-400">{{ t(rate > 1 ? 'modelPlaza.table.basePriceMultiplierBasisByRate' : 'modelPlaza.table.basePriceMultiplierBasis') }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaModel } from '@/api/modelPlaza'
import { plazaPriceMultipliers, type PlazaPriceMultiplier } from '@/utils/plazaPriceMultipliers'

const props = defineProps<{ model: PlazaModel; rate: number }>()
const { t } = useI18n()
const adjustments = computed(() => plazaPriceMultipliers(props.model))

function multiplierText(value: PlazaPriceMultiplier): string {
  const format = (n: number) => Number(n.toPrecision(6)).toString()
  return Math.abs(value.max - value.min) < 0.0001
    ? format(value.min)
    : `${format(value.min)}–${format(value.max)}`
}
</script>
