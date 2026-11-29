const KEY = "orso.chat.modelFavorites";

/** Picker value key: `{provider}:{modelId}` (e.g. `cursor:default`, `opencode:qwen/coder`). */
export function favoriteKey(provider: string, modelId: string): string {
  return `${provider}:${modelId}`;
}

export function loadModelFavorites(): Set<string> {
  try {
    const raw = localStorage.getItem(KEY);
    if (!raw) return new Set();
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return new Set();
    return new Set(parsed.filter((v): v is string => typeof v === "string" && v.includes(":")));
  } catch {
    return new Set();
  }
}

export function saveModelFavorites(favorites: Iterable<string>): void {
  localStorage.setItem(KEY, JSON.stringify([...favorites]));
}

export function toggleModelFavorite(favorites: Set<string>, value: string): Set<string> {
  const next = new Set(favorites);
  if (next.has(value)) next.delete(value);
  else next.add(value);
  saveModelFavorites(next);
  return next;
}