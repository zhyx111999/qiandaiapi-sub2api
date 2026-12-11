import { useSiteColorMode } from '@/composables/useSiteTheme'

/** The Qiandai cover and glass canvas follow the native site's color-mode state. */
export function useTheme() {
  const { isDark, toggle } = useSiteColorMode()
  return { isDark, toggleTheme: toggle }
}
