/**
 * The changes module's public API. Other modules and the app shell import from `@/modules/changes`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 *
 * Route components are exported as lazy loaders so importing this file doesn't pull the changes
 * page into the main bundle.
 */
export { default as ChangesBranchPicker } from "./ChangesBranchPicker.vue";
export { default as CleanupChangeButton } from "./CleanupChangeButton.vue";
export { default as ConfirmSwitchDialog } from "./ConfirmSwitchDialog.vue";
export { default as ConflictView } from "./ConflictView.vue";
export { default as GetLatestButton } from "./GetLatestButton.vue";
export { default as NewChangeDialog } from "./NewChangeDialog.vue";
export { default as TaskActions } from "./TaskActions.vue";
export { draftsUpdated } from "./draftsUpdated";
export { getLatest } from "./getLatest";
export { newTaskOpen } from "./newTask";
export { chatDraftName, onDraft, saveOnDraft } from "./onDraft";
export { useChangesStore } from "./store";

export const ChangesPage = () => import("./ChangesPage.vue");
