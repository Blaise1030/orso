/**
 * The settings module's public API. Other modules and the app shell import from `@/modules/settings`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 *
 * Route components are exported as lazy loaders so importing this file doesn't pull the settings
 * pages into the main bundle.
 */
export { default as FeedbackButton } from "./FeedbackButton.vue";
export { default as SettingsRow } from "./SettingsRow.vue";
export { useSettingsStore } from "./store";

export const AppSettingsPage = () => import("./AppSettingsPage.vue");
export const SettingsPanel = () => import("./SettingsPanel.vue");
