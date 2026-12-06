import type { ContentEntry, ContentI18n } from "@/core/types";

/** One row of the entry's language menu. */
export interface LocaleItem { locale: string; label: string; exists: boolean; current: boolean; isDefault: boolean }

/**
 * The languages of a translated entry, in the collection's order: whether each file exists and
 * which one is open. Empty when the entry's collection is not translated.
 */
export function localeItems(entry: ContentEntry, i18n: ContentI18n | undefined): LocaleItem[] {
  const all = entry.translations ?? [];
  const fallback = i18n?.default ?? all[0]?.locale;
  return all.map(t => ({
    locale: t.locale,
    label: t.locale.toUpperCase(),
    exists: t.exists,
    current: t.locale === (entry.locale ?? fallback),
    isDefault: t.locale === fallback,
  }));
}
