import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  DEFAULT_SITE_THEME,
  THEME_NEUTRAL_OPTIONS,
  SITE_THEME_STYLE_ID,
  applySiteTheme,
  buildSiteThemeCss,
  normalizeSiteTheme,
  previewSiteTheme,
  previewSiteThemeMode,
  restoreSiteTheme,
  toggleColorMode,
  useSiteColorMode,
  useSiteTheme,
  setThemePreset,
  THEME_PRESETS,
  presetTheme
} from '../useSiteTheme'
import { paletteHex, paletteRgbChannels } from '@/theme/palettes'

function css(): string {
  return document.getElementById(SITE_THEME_STYLE_ID)?.textContent ?? ''
}

/** One rule of the generated stylesheet, from its selector to its closing brace. */
function block(out: string, selector: string): string {
  const start = out.indexOf(selector)
  expect(start, selector).toBeGreaterThanOrEqual(0)
  return out.slice(start, out.indexOf('}', start) + 1)
}

/** Nothing may be fetched for fonts: no <link>, @import or url() anywhere. */
function expectNoFontDownload(out: string) {
  expect(document.querySelectorAll('link')).toHaveLength(0)
  for (const fragment of ['googleapis', 'gstatic', '@import', 'url(', '@font-face']) {
    expect(out).not.toContain(fragment)
  }
}

function prefersDark(matches: boolean) {
  vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => ({ matches, media: query }) as MediaQueryList)
}

describe('useSiteTheme', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.classList.remove('dark')
    setThemePreset(null)
    applySiteTheme(DEFAULT_SITE_THEME)
  })

  afterEach(() => {
    vi.restoreAllMocks()
    document.getElementById(SITE_THEME_STYLE_ID)?.remove()
  })

  it('matches the Qiandai cover before any visitor preference, even on a dark OS', () => {
    prefersDark(true)
    applySiteTheme({}, { colorMode: true })
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(document.documentElement.dataset.themePrimary).toBe('botanical')
    expect(document.documentElement.dataset.themeNeutral).toBe('ivory')
    const light = block(css(), 'html:root:not(.dark){')
    expect(light).toContain('--c-primary-500:59 146 113;')
    expect(light).toContain('--c-neutral-50:246 242 234;')
    expect(light).toContain('--signal-text:#1f1d1a;')
    expect(light).toContain('--signal-surface:#fbf8f2;')
    const dark = block(css(), 'html:root.dark{')
    expect(dark).toContain('--c-dark-950:2 6 23;')
    expect(dark).toContain('--signal-bg:#020617;')
    expect(dark).toContain('--signal-surface:#0f172a;')
    expect(localStorage.getItem('theme')).toBeNull()
  })

  it.each(THEME_NEUTRAL_OPTIONS)('keeps %s row hover darker than ivory paper in light mode', theme_neutral => {
    const out = buildSiteThemeCss({ ...DEFAULT_SITE_THEME, theme_neutral })
    const light = block(out, 'html:root:not(.dark){')
    const hover = paletteHex(theme_neutral, theme_neutral === 'ivory' ? 50 : 100)
    expect(light).toContain(`--table-row-hover:${hover};`)
    const brightness = (hex: string) => [0.2126, 0.7152, 0.0722].reduce((sum, weight, i) =>
      sum + weight * parseInt(hex.slice(1 + i * 2, 3 + i * 2), 16), 0)
    expect(brightness(hover)).toBeLessThan(brightness('#fbf8f2'))
    const dark = block(out, 'html:root.dark{')
    expect(dark).toContain(`--table-row-hover:${paletteHex(theme_neutral === 'ivory' ? 'night' : theme_neutral, 800)};`)
  })

  it('restores the glass palette after an explicit teal choice or a preview', () => {
    setThemePreset('teal')
    expect(document.documentElement.dataset.themeNeutral).toBe('slate')
    expect(css()).toContain(`--c-primary-500:${paletteRgbChannels('teal', 500)};`)
    previewSiteTheme(DEFAULT_SITE_THEME)
    expect(document.documentElement.dataset.themeNeutral).toBe('ivory')
    restoreSiteTheme()
    expect(document.documentElement.dataset.themePrimary).toBe('teal')
    setThemePreset(null)
    expect(document.documentElement.dataset.themeNeutral).toBe('ivory')
    expect(document.documentElement.dataset.themePrimary).toBe('botanical')
  })

  it('supplies surfaces, controls and chart colors for every preset in both modes', () => {
    for (const preset of THEME_PRESETS) {
      const out = buildSiteThemeCss(presetTheme(preset.id, { ...DEFAULT_SITE_THEME }))
      const primary = preset.primary === 'black' ? preset.neutral : preset.primary
      for (const dark of [false, true]) {
        const rule = block(out, dark ? 'html:root.dark{' : 'html:root:not(.dark){')
        expect(rule).toContain(`--chart-primary:${paletteHex(primary, dark ? 400 : 700)};`)
        expect(rule).toContain(`--c-primary-600:${paletteRgbChannels(primary, 600)};`)
        const surface = dark && preset.neutral === 'ivory' ? 'night' : preset.neutral
        expect(rule).toContain(`--signal-bg:${paletteHex(surface, dark ? 950 : 50)};`)
        expect(rule).toContain('--signal-command-text:#ffffff;')
      }
      expectNoFontDownload(out)
    }
  })

  it('uses local fonts only and clears a previous font/radius override', () => {
    applySiteTheme({ ...DEFAULT_SITE_THEME, theme_radius: 0, theme_font: 'inter' })
    expect(css()).toContain('--ui-radius:0rem;')
    expect(css()).toContain("--font-sans:'Inter', system-ui")
    expectNoFontDownload(css())
    applySiteTheme(DEFAULT_SITE_THEME)
    expect(css()).toContain('--ui-radius:0.375rem;')
    expect(css()).not.toContain("--font-sans:'Inter'")
    expect(document.querySelectorAll(`#${SITE_THEME_STYLE_ID}`)).toHaveLength(1)
  })

  it('keeps visitor presets independent from site settings and restores the latest default', () => {
    const state = useSiteTheme()
    setThemePreset('orange')
    applySiteTheme({ ...DEFAULT_SITE_THEME, theme_primary: 'blue' })
    expect(state.theme.value.theme_primary).toBe('blue')
    expect(state.effectiveTheme.value.theme_primary).toBe('orange')
    expect(localStorage.getItem('site-theme-preset')).toBe('orange')
    previewSiteTheme({ ...DEFAULT_SITE_THEME, theme_primary: 'violet' })
    restoreSiteTheme()
    expect(css()).toContain(paletteHex('orange', 700))
    setThemePreset(null)
    expect(css()).toContain(paletteHex('blue', 700))
    expect(localStorage.getItem('site-theme-preset')).toBeNull()
    setThemePreset('invalid')
    expect(state.effectiveTheme.value.theme_primary).toBe('blue')
  })

  it('syncs cross-tab presets and invalid saved values fall back to the site', () => {
    localStorage.setItem('site-theme-preset', 'violet')
    window.dispatchEvent(new StorageEvent('storage', { key: 'site-theme-preset' }))
    expect(useSiteTheme().preset.value).toBe('violet')
    localStorage.setItem('site-theme-preset', 'invalid')
    window.dispatchEvent(new StorageEvent('storage', { key: 'site-theme-preset' }))
    expect(useSiteTheme().preset.value).toBeNull()
  })

  it('never writes a value outside the allowlist', () => {
    const hostile = {
      theme_primary: 'red;}body{display:none',
      theme_neutral: 'url(javascript:alert(1))',
      theme_radius: '0.5',
      theme_font: 'https://evil.example/font.css',
      theme_default_mode: 'dark;color:red'
    }
    expect(normalizeSiteTheme(hostile)).toEqual(DEFAULT_SITE_THEME)
    expect(normalizeSiteTheme({ theme_radius: 99 }).theme_radius).toBe(0.375)
    expect(normalizeSiteTheme(null)).toEqual(DEFAULT_SITE_THEME)
    expect(normalizeSiteTheme('green')).toEqual(DEFAULT_SITE_THEME)
    applySiteTheme(hostile)
    const out = css()
    for (const fragment of ['display:none', 'javascript', 'evil.example', 'color:red']) {
      expect(out).not.toContain(fragment)
    }
    expectNoFontDownload(out)
  })

  it('previews without changing the remembered theme, and restore puts it back', () => {
    const { theme } = useSiteTheme()
    applySiteTheme({ ...DEFAULT_SITE_THEME, theme_primary: 'green' })
    previewSiteTheme({ ...DEFAULT_SITE_THEME, theme_primary: 'violet' })
    expect(css()).toContain(paletteHex('violet', 700))
    expect(theme.value.theme_primary).toBe('green')
    restoreSiteTheme()
    expect(css()).toContain(paletteHex('green', 700))
    expect(css()).not.toContain(paletteHex('violet', 700))
  })

  it('applies the default mode at startup unless the visitor chose light or dark', () => {
    prefersDark(false)
    applySiteTheme({ ...DEFAULT_SITE_THEME, theme_default_mode: 'dark' }, { colorMode: true })
    expect(document.documentElement.classList.contains('dark')).toBe(true)

    applySiteTheme({ ...DEFAULT_SITE_THEME, theme_default_mode: 'system' }, { colorMode: true })
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    localStorage.setItem('theme', 'light')
    applySiteTheme({ ...DEFAULT_SITE_THEME, theme_default_mode: 'dark' }, { colorMode: true })
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    applySiteTheme({ ...DEFAULT_SITE_THEME, theme_default_mode: 'dark' })
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    previewSiteThemeMode('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    previewSiteThemeMode('nonsense')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })

  it('lets a visitor choose light, dark or system; system follows the OS over the site default', () => {
    prefersDark(false)
    const mode = useSiteColorMode()
    applySiteTheme({ ...DEFAULT_SITE_THEME, theme_default_mode: 'dark' }, { colorMode: true })
    expect(mode.preference.value).toBe('dark')
    expect(mode.isDark.value).toBe(true)

    mode.setPreference('system')
    expect(localStorage.getItem('theme')).toBe('system')
    expect(mode.preference.value).toBe('system')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(mode.isDark.value).toBe(false)
    // A reload keeps following the OS, not the dark site default.
    applySiteTheme({ ...DEFAULT_SITE_THEME, theme_default_mode: 'dark' }, { colorMode: true })
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    mode.setPreference('dark')
    expect(localStorage.getItem('theme')).toBe('dark')
    expect(mode.isDark.value).toBe(true)
  })

  it('toggles from the mode actually on <html> and mirrors class changes made elsewhere', async () => {
    const mode = useSiteColorMode()
    document.documentElement.classList.add('dark')
    await Promise.resolve()
    expect(mode.isDark.value).toBe(true)

    toggleColorMode()
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(localStorage.getItem('theme')).toBe('light')
    expect(mode.isDark.value).toBe(false)

    // Another page's own toggle writes the class and localStorage directly.
    document.documentElement.classList.add('dark')
    localStorage.setItem('theme', 'dark')
    await Promise.resolve()
    expect(mode.isDark.value).toBe(true)
    expect(useSiteColorMode().preference.value).toBe('dark')
  })
})
