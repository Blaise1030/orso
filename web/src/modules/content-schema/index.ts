/**
 * The content-schema module's public API. Other modules and the app shell import from
 * `@/modules/content-schema` only, never from a file inside this folder
 * (docs/conventions/architecture.md, rule 3).
 */
export { default as ContentSchemaBuilder } from "./ContentSchemaBuilder.vue";
export { default as MediaLibrariesEditor } from "./MediaLibrariesEditor.vue";
