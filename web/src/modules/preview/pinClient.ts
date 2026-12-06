import { ApiError, NetworkError, mapErrorResponse } from "@/infrastructure";
import type { DaemonConfig } from "@/core/config";
import type { Device } from "@/components/ui/browser-frame";

/**
 * A canvas comment pin as the daemon stores it (`src/preview/pins.rs`). The pin types and this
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

type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;

/**
 * Talks to `/api/projects/{id}/pins` with the daemon connection's origin and token, and
 * reports failures the way the shared client does (`ApiError`, `NetworkError`).
 */
export function createPinClient(
  config: () => DaemonConfig,
  fetchImpl: FetchLike = (input, init) => fetch(input, init),
) {
  async function send<T>(method: string, projectId: string, body?: unknown): Promise<T> {
    const { origin, token } = config();
    const headers: Record<string, string> = {};
    if (token) headers.Authorization = `Bearer ${token}`;
    const init: RequestInit = { method, headers };
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(body);
    }
    let res: Response;
    try {
      res = await fetchImpl(`${origin}/api/projects/${encodeURIComponent(projectId)}/pins`, init);
    } catch (cause) {
      throw new NetworkError(`cannot reach daemon at ${origin}`, { cause });
    }
    if (!res.ok) throw mapErrorResponse(res.status, res.statusText, await res.text().catch(() => ""));
    try {
      return (await res.json()) as T;
    } catch {
      throw new ApiError("UNKNOWN", "daemon returned invalid JSON", res.status);
    }
  }

  return {
    list: async (projectId: string): Promise<CanvasPin[]> =>
      (await send<{ pins: CanvasPin[] }>("GET", projectId)).pins,
    create: (projectId: string, pin: NewCanvasPin) => send<CanvasPin>("POST", projectId, pin),
  };
}

export type PinClient = ReturnType<typeof createPinClient>;
