/**
 * Interfaces layer (web UI): Vue rendering and user interaction.
 *
 * By classification the UI is: `@/app` (shell, setup), `@/modules/*`
 * (feature views + stores), `@/components` (shared primitives), and
 * `App.vue` / `router.ts`. Components render domain data and dispatch
 * through stores/application; they must not call `fetch` or the daemon
 * client directly. Enforced by `src/architecture.test.ts`.
 */
export { default as Shell } from "@/app/Shell.vue";
export { default as ProjectPage } from "@/app/ProjectPage.vue";
