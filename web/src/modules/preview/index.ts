/**
 * The preview module's public API. Other modules and the app shell import from `@/modules/preview`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 */
export { default as PreviewPanel } from "./PreviewPanel.vue";
export { default as ScreenshotHost } from "./ScreenshotHost.vue";
export { sectionIdForFile } from "./conflictHighlight";
export { elementPrompt } from "./elementPicker";
export type { PickedElement } from "./elementPicker";
export { usePreviewStore } from "./store";
