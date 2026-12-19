/**
 * The chat module's public API. Other modules and the app shell import from `@/modules/chat`
 * only, never from a file inside this folder (docs/conventions/architecture.md, rule 3).
 */
export { default as AgentFloatingHost } from "./AgentFloatingHost.vue";
export { default as AgentPanel } from "./AgentPanel.vue";
export { default as ProviderIcon } from "./ProviderIcon.vue";
export { openWebLink } from "./links";
export { useAgentOutboxStore } from "./outbox";
export { useAgentProvidersStore } from "./providers";
export { useChatStore } from "./store";
export { syncIsTerminal } from "./parts";
