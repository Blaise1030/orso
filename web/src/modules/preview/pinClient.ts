import { daemonJson, type FetchLike } from "@/infrastructure";
import type { DaemonConfig } from "@/core/config";
import type { Device } from "@/components/ui/browser-frame";

/**
 * A canvas comment pin as the daemon stores it (`wails/preview/pins.go`). The pin types and this
 * client live in the preview module: the daemon's pin routes belong to it, not to the shared
 * API client.
 */
export interface CanvasPin {
  /** Its number, which is its identity within the project. */
  number: number;
  /** The page path it was left on, like `/pricing`. */
  path: string;
  device: Device;
  selector: string;
  file?: string;
  loc?: string;
  /** Where in the element's box it sits, as fractions (0 to 1) of its width and height. */
  fx: number;
  fy: number;
  /** The page point (px) it was left at. */
  x: number;
  y: number;
  sessionId: string;
  note: string;
  createdAt: number;
  resolved: boolean;
}

/** What `POST /api/projects/{id}/pins` takes; the daemon adds the number, time and state. */
export type NewCanvasPin = Omit<CanvasPin, "number" | "createdAt" | "resolved">;

/**
 * Talks to `/api/projects/{id}/pins` through the infrastructure layer's daemon request, which
 * carries the daemon connection's origin and token and reports failures like the shared client.
 */
export function createPinClient(config: () => DaemonConfig, fetchImpl?: FetchLike) {
  const path = (projectId: string) => `/api/projects/${encodeURIComponent(projectId)}/pins`;

  return {
    list: async (projectId: string): Promise<CanvasPin[]> =>
      (await daemonJson<{ pins: CanvasPin[] }>(config, "GET", path(projectId), undefined, fetchImpl)).pins,
    create: (projectId: string, pin: NewCanvasPin) =>
      daemonJson<CanvasPin>(config, "POST", path(projectId), pin, fetchImpl),
    /** Resolve (`true`) or reopen (`false`) one pin. Its chat is not touched. */
    setResolved: (projectId: string, number: number, resolved: boolean) =>
      daemonJson<CanvasPin>(config, "PATCH", `${path(projectId)}/${number}`, { resolved }, fetchImpl),
    /** Delete one pin. Its chat is not touched. */
    remove: async (projectId: string, number: number): Promise<void> => {
      await daemonJson<{ deleted: number }>(config, "DELETE", `${path(projectId)}/${number}`, undefined, fetchImpl);
    },
  };
}

export type PinClient = ReturnType<typeof createPinClient>;
