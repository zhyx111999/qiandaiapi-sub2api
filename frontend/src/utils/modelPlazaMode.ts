import type { ModelPlazaMode } from '@/types'

export const modelPlazaModes = ['v1', 'v2', 'v3'] as const
export const defaultModelPlazaMode: ModelPlazaMode = 'v3'

export function usesPlazaCatalog(mode?: string): mode is 'v2' | 'v3' {
  return mode === 'v2' || mode === 'v3'
}

export function resolveModelPlazaMode(mode?: string): ModelPlazaMode {
  if (!mode) return defaultModelPlazaMode
  return usesPlazaCatalog(mode) ? mode : 'v1'
}
