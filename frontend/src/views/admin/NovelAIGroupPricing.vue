<template>
  <section class="space-y-4 border-t pt-4" data-testid="novelai-group-pricing">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h4 class="text-sm font-semibold text-gray-800 dark:text-gray-100">{{ t('admin.groups.novelaiPricing.title') }}</h4>
      <label class="flex items-center gap-2 text-sm">
        <input v-model="allowGeneration" type="checkbox" class="rounded border-gray-300 text-primary-600" />
        {{ t('admin.groups.imagePricing.allowImageGeneration') }}
      </label>
    </div>
    <div v-if="guide" class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-600">
      <table class="w-full whitespace-nowrap text-right text-xs tabular-nums">
        <thead class="bg-gray-50 text-gray-500 dark:bg-dark-800 dark:text-gray-400">
          <tr>
            <th class="px-3 py-2 text-left font-medium">{{ t('admin.groups.novelaiPricing.formula') }}</th>
            <th class="px-3 py-2 font-medium">{{ t('admin.groups.novelaiPricing.small', { pixels: guide.max_small_pixels.toLocaleString() }) }}</th>
            <th class="px-3 py-2 font-medium">{{ t('admin.groups.novelaiPricing.large') }}</th>
            <th class="px-3 py-2 font-medium">Vibe</th>
            <th class="px-3 py-2 font-medium">{{ t('admin.groups.novelaiPricing.precise') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
          <tr v-for="row in guide.rows" :key="row.model">
            <th class="px-3 py-2 text-left font-medium" :title="row.model">{{ modelNames[row.model] ?? row.model }}</th>
            <td class="px-3 py-2">{{ usd(row.small_usd) }}</td>
            <td class="px-3 py-2 text-gray-500">{{ t('admin.groups.novelaiPricing.dynamic') }}</td>
            <td class="px-3 py-2">{{ usd(row.vibe_usd) }}</td>
            <td class="px-3 py-2">{{ usd(row.precise_usd) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else-if="loadError" role="alert" class="text-sm text-red-600">{{ t('admin.groups.novelaiPricing.loadError') }}</p>
    <p class="text-xs leading-relaxed text-gray-500 dark:text-gray-400">{{ t('admin.groups.novelaiPricing.note') }}</p>
    <div class="rounded-lg border border-gray-200 p-3 dark:border-dark-600">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <label class="flex items-center gap-2 text-sm font-medium">
          <input v-model="enabled" type="checkbox" class="rounded border-gray-300 text-primary-600" data-testid="novelai-custom-pricing" />
          {{ t('admin.groups.novelaiPricing.custom') }}
        </label>
        <button v-if="enabled && guide" type="button" class="btn btn-secondary btn-sm" data-testid="novelai-add-price" @click="emit('add', newTier(1, guide.max_small_pixels, 0))">
          + {{ t('admin.groups.novelaiPricing.add') }}
        </button>
      </div>
      <p class="mt-1 text-xs leading-relaxed text-gray-500 dark:text-gray-400">{{ t('admin.groups.novelaiPricing.hint') }}</p>
      <template v-if="enabled">
        <div v-for="(entry, index) in entries" :key="index" class="mt-4 space-y-2 border-t pt-3">
          <div class="flex items-center justify-between text-xs">
            <label class="font-medium">{{ t('admin.channels.form.models') }} · {{ t('admin.channels.billingMode.image') }}</label>
            <button type="button" class="text-red-600" @click="entries.splice(index, 1)">{{ t('admin.groups.novelaiPricing.remove') }}</button>
          </div>
          <ModelTagInput v-model:models="entry.models" platform="novelai" placeholder="nai-diffusion-4-5-*" />
          <p v-if="entry.billing_mode !== 'image' || entry.per_request_price != null" class="text-xs text-red-500">{{ t('admin.groups.novelaiPricing.invalid') }}</p>
          <template v-else>
            <IntervalRow
              v-for="(tier, i) in entry.intervals" :key="i" :interval="tier" mode="image" pixel-tiers
              @update="entry.intervals[i] = $event" @remove="entry.intervals.splice(i, 1)"
            />
            <button v-if="guide" type="button" class="text-xs font-medium text-primary-600" @click="addTier(entry, guide.max_small_pixels)">
              + {{ t('admin.channels.form.addTier') }}
            </button>
          </template>
        </div>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getNovelAIPricing, type NovelAIFormulaGuide } from '@/api/admin/groups'
import ModelTagInput from '@/components/admin/channel/ModelTagInput.vue'
import IntervalRow from '@/components/admin/channel/IntervalRow.vue'
import type { IntervalFormEntry, PricingFormEntry } from '@/components/admin/channel/types'

const { t } = useI18n()
const allowGeneration = defineModel<boolean>('allowGeneration', { required: true })
const enabled = defineModel<boolean>('enabled', { required: true })
const entries = defineModel<PricingFormEntry[]>('entries', { required: true })
const emit = defineEmits<{ add: [tier: IntervalFormEntry] }>()
const guide = ref<NovelAIFormulaGuide>()
const loadError = ref(false)
const modelNames: Record<string, string> = {
  'nai-diffusion-4-5-full': 'NAI 4.5',
  'nai-diffusion-5-full': 'NAI 5',
  'nai-diffusion-5-full-medium': 'NAI 5 Medium',
}

onMounted(() => getNovelAIPricing().then(data => { guide.value = data }, () => { loadError.value = true }))

function usd(amount: number | null) {
  if (amount === null) return '—'
  return amount === 0 ? t('admin.groups.novelaiPricing.free') : `$${amount.toFixed(2)}`
}

function newTier(min: number, max: number | null, order: number): IntervalFormEntry {
  return {
    min_tokens: min, max_tokens: max, tier_label: order === 0 ? '1MP' : '', sort_order: order,
    per_request_price: null, input_price: null, output_price: null,
    cache_write_price: null, cache_read_price: null, input_multiplier: null, output_multiplier: null,
    cache_write_multiplier: null, cache_read_multiplier: null,
  }
}

function addTier(entry: PricingFormEntry, smallPixels: number) {
  const last = entry.intervals.at(-1)
  entry.intervals.push(last ? newTier((last.max_tokens ?? last.min_tokens) + 1, null, entry.intervals.length) : newTier(1, smallPixels, 0))
}
</script>
