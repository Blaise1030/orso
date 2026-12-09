import { ref } from "vue";

/**
 * Experimental features: parts of the app that stay hidden until the designer turns them on in
 * App settings → Experimental. Off by default. The daemon keeps the list (the desktop UI's
 * origin, and so its localStorage, changes on every launch); localStorage is the copy read
 * synchronously at start-up, so a hidden tab never flashes in before the daemon answers.
 */
export type FeatureId = "plugins";

/** Every feature the app knows, in the order Settings lists them. */
export const FEATURES: readonly FeatureId[] = ["plugins"];

export const FEATURES_KEY = "orso.features";

function parse(value: unknown): FeatureId[] {
  if (!Array.isArray(value)) return [];
  return FEATURES.filter((id) => value.includes(id));
}

function readSaved(): FeatureId[] {
  try {
    return parse(JSON.parse(localStorage.getItem(FEATURES_KEY) ?? "null"));
  } catch {
    // No storage (private window) or a bad value: nothing turned on.
    return [];
  }
}

function writeSaved(ids: readonly FeatureId[]) {
  try {
    localStorage.setItem(FEATURES_KEY, JSON.stringify(ids));
  } catch {
    // Not persisted here; the daemon's copy still holds.
  }
}

const enabled = ref<FeatureId[]>(readSaved());

/** Where the list is kept beyond this browser (the daemon). */
export interface FeatureStore {
  load(): Promise<string[]>;
  save(enabled: string[]): Promise<unknown>;
}

let remote: FeatureStore | null = null;

/** Whether `id` is turned on. Reactive: a component or computed reading it updates on a change. */
export function isFeatureOn(id: FeatureId): boolean {
  return enabled.value.includes(id);
}

export function setFeature(id: FeatureId, on: boolean) {
  const next = FEATURES.filter((f) => (f === id ? on : enabled.value.includes(f)));
  enabled.value = next;
  writeSaved(next);
  void remote?.save([...next]).catch(() => undefined);
}

/** Read the daemon's list into the local copy. Never throws: on failure the local copy holds. */
export async function connectFeatures(store: FeatureStore): Promise<void> {
  remote = store;
  let saved: string[];
  try {
    saved = await store.load();
  } catch {
    return;
  }
  const next = parse(saved);
  enabled.value = next;
  writeSaved(next);
}
