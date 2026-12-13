<template>
  <div v-if="!auth.isObserver" class="space-y-4" data-testid="openai-account-options">
    <div class="flex items-center justify-between gap-4">
      <label :id="id" class="input-label mb-0">{{ t('accountStatusCheck.videoBridge') }}</label>
      <Toggle v-model="bridge" :aria-labelledby="id" data-testid="astra-video-bridge" />
    </div>
    <AccountStatusCheckSection />
  </div>
</template>

<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import Toggle from '@/components/common/Toggle.vue'
import AccountStatusCheckSection from './AccountStatusCheckSection.vue'

const { t } = useI18n()
const id = useId()
const auth = useAuthStore()
const bridge = defineModel<boolean>({ required: true })
</script>
