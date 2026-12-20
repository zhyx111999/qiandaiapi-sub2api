import type { ModelPlazaGroup } from '@/api/modelPlaza'
import type { CatalogEntry } from './plazaCatalog'
import { effectiveRate } from './plazaRates'

// Work from filtered offers, never from group.models: a composite group may also
// contain other platforms, and the search may match only one of its NAI rows.
export function splitHybridCatalog(entries: CatalogEntry[]) {
  const catalog: CatalogEntry[] = []
  const groups = new Map<number, ModelPlazaGroup>()
  for (const entry of entries) {
    if (entry.platform !== 'novelai') {
      catalog.push(entry)
      continue
    }
    for (const { group, model } of entry.offers) {
      let section = groups.get(group.id)
      if (!section) {
        section = { ...group, models: [] }
        groups.set(group.id, section)
      }
      section.models.push(model)
    }
  }
  const novelAI = [...groups.values()].sort((a, b) => effectiveRate(a) - effectiveRate(b))
  return { catalog, novelAI }
}
