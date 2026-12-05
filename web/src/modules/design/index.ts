/**
 * The design module's public API. Other modules and the app shell import from `@/modules/design`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 *
 * Route components are exported as lazy loaders so importing this file doesn't pull the design
 * panel into the main bundle.
 */
export { useDesignStore } from "./store";

export const DesignPanel = () => import("./DesignPanel.vue");
