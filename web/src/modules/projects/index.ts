/**
 * The projects module's public API. Other modules and the app shell import from `@/modules/projects`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 */
export { default as ConnectGithubDialog } from "./ConnectGithubDialog.vue";
export { default as GitWaiting } from "./GitWaiting.vue";
export { default as ProjectSetupPrompt } from "./ProjectSetupPrompt.vue";
export { default as ProjectsGrid } from "./ProjectsGrid.vue";
export { default as RepoBrowser } from "./RepoBrowser.vue";
export { default as TemplateGallery } from "./TemplateGallery.vue";
export { useProjectsStore } from "./store";
