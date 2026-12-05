/**
 * The plugins module's public API. Other modules and the app shell import from
 * `@/modules/plugins` only (docs/conventions/architecture.md, rule 3).
 */
export const PluginsPanel = () => import("./PluginsPanel.vue");
