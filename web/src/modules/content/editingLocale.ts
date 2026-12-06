import type { InjectionKey, Ref } from "vue";

/** The language the form is editing when a collection uses `i18n.scheme: fields`. */
export const EDITING_LOCALE: InjectionKey<Ref<string>> = Symbol("editingLocale");
