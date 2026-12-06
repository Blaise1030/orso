import type { InjectionKey, Ref } from "vue";

/** The language the form is editing when a collection uses `i18n.scheme: fields`. */
export const EDITING_LOCALE: InjectionKey<Ref<string>> = Symbol("editingLocale");
/** The collection's default language; used when promoting a legacy scalar into a locale map. */
export const DEFAULT_LOCALE: InjectionKey<Ref<string>> = Symbol("defaultLocale");
