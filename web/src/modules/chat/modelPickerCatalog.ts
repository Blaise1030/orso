import { groupModels, type ModelChoice } from "./modelGroups";

export type ModelCatalogEntry = { label: string; nested: boolean; search: string };

/** Index models once per provider for fast search and favorites resolution. */
export function buildModelCatalog(
  providers: string[],
  modelsFor: (provider: string) => ModelChoice[],
): Map<string, Map<string, ModelCatalogEntry>> {
  const catalog = new Map<string, Map<string, ModelCatalogEntry>>();
  for (const p of providers) {
    const byId = new Map<string, ModelCatalogEntry>();
    for (const g of groupModels(modelsFor(p))) {
      const heading = g.heading;
      for (const m of g.items) {
        const search = heading ? `${m.id} ${heading} ${m.label}` : `${m.id} ${m.label}`;
        byId.set(m.id, { label: m.label, nested: heading !== null, search });
      }
    }
    catalog.set(p, byId);
  }
  return catalog;
}