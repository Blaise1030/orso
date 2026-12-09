/**
 * Infrastructure layer (web): adapters to external systems.
 *
 * The daemon REST/WebSocket clients in `@/core` are infrastructure by
 * classification and are the adapters satisfying application ports
 * (`DaemonPort`). New external clients (storage, desktop shell) belong here.
 * UI and application code must go through this layer, never raw `fetch`.
 */
export { createApi, ApiError, NetworkError, mapErrorResponse } from "@/core/api";
export type { Api } from "@/core/api";
export { createEventSocket, buildEventsUrl, decodeEvent } from "@/core/socket";
export type { DaemonEvent } from "@/core/types";
export { useDaemon } from "@/core/daemon";
export { daemonJson } from "./daemonRequest";
export type { FetchLike } from "./daemonRequest";
