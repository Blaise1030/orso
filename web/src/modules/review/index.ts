/**
 * The review module's public API. Other modules and the app shell import from `@/modules/review`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 *
 * Route components are exported as lazy loaders so importing this file doesn't pull the review
 * pages into the main bundle.
 */
export { useInbox } from "./queries";

export const ReviewPanel = () => import("./ReviewPanel.vue");
