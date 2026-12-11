<template>
  <div class="site-page min-h-screen bg-gray-50 dark:bg-dark-950"
    :class="{ 'customer-layout': !isAdmin }">
    <!-- Background Decoration -->
    <div class="pointer-events-none fixed inset-0 bg-mesh-gradient"></div>
    <ConsoleBackdrop :sidebar="sidebarEl" :scene="scene" />

    <!-- Sidebar -->
    <AppSidebar ref="sidebarRef" :scene="scene" />

    <!-- Main Content Area -->
    <div
      class="app-content relative min-h-screen transition-all duration-300"
      :class="[sidebarCollapsed ? 'lg:ml-[96px]' : 'lg:ml-[280px]']"
    >
      <!-- Header -->
      <AppHeader />

      <!-- Main Content -->
      <main class="p-4 md:p-6 lg:p-8">
        <slot />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import '@/styles/customer-mobile.css'
import '@/styles/customer-workspace.css'
import { computed, onMounted, ref } from 'vue'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'
import ConsoleBackdrop from './ConsoleBackdrop.vue'
import { createGlassScene } from './glassScene'
import { useConsolePresence } from './siteNav/consolePresence'

const appStore = useAppStore()
const authStore = useAuthStore()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
/** The field behind the sidebar is seen through its glass; the capsule's box goes through the scene. */
const scene = createGlassScene()
const sidebarRef = ref<InstanceType<typeof AppSidebar> | null>(null)
const sidebarEl = computed(() => sidebarRef.value?.aside ?? null)

// The site nav shows while a console layout is on screen.
useConsolePresence()
const isAdmin = computed(() => authStore.user?.role === 'admin')

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>
