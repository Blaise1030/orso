/**
 * The assistant module's public API. Other modules and the app shell import from `@/modules/assistant`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 */
export { default as AssistantDialog } from "./AssistantDialog.vue";
export { default as CliGuide } from "./CliGuide.vue";
export { default as ProviderRow } from "./ProviderRow.vue";
export { assistantDialogOpen, openAssistantSetup } from "./dialog";
export { installGuide, INSTALL_GUIDES } from "./install";
export { formatDownloadSize, sourceLabel } from "./presentation";
export { PROVIDER_NAMES, deriveRow, siteBuilderCard } from "./rows";
export type { AssistantRow, RowTone, RowAction, SiteBuilderCard } from "./rows";
export { useAssistantStore, toastSetupCheckFailed } from "./store";
