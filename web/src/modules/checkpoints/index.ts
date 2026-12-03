/**
 * The checkpoints module's public API. Other modules and the app shell import from
 * `@/modules/checkpoints` only, never from a file inside this folder
 * (docs/conventions/architecture.md, rule 3).
 *
 * Route components and the diff views are exported as lazy loaders so importing this file
 * doesn't pull them into the importer's bundle.
 */
export { parseUnifiedDiff } from "./diff";
export type { FileDiff, ParsedDiff } from "./diff";

export const CheckpointsPanel = () => import("./CheckpointsPanel.vue");
export const loadDiffView = () => import("./DiffView.vue");
export const loadChangedFilesTree = () => import("./ChangedFilesTree.vue");
