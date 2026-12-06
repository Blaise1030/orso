/**
 * The files module's public API. Other modules and the app shell import from `@/modules/files`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 *
 * Route components are exported as lazy loaders so importing this file doesn't pull the files
 * panel into the main bundle.
 */
export { useFilesStore } from "./store";

export const FilesPanel = () => import("./FilesPanel.vue");
