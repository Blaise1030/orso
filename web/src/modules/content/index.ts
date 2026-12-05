/**
 * The content module's public API. Other modules and the app shell import from `@/modules/content`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 *
 * Route components and heavy editors are exported as lazy loaders so importing this file doesn't
 * pull them into the importer's bundle.
 */
export { default as FrontmatterForm } from "./FrontmatterForm.vue";
export { cloneValue, sameValue } from "./draft";
export { previewLink } from "./filename";
export { useContentStore } from "./store";

export const ContentPanel = () => import("./ContentPanel.vue");
export const loadMarkdownBodyEditor = () => import("./MarkdownBodyEditor.vue");
