import { ApiError, NetworkError, mapErrorResponse } from "@/core/api";
import type { DaemonConfig } from "@/core/config";

export type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;

/**
 * One JSON request to the daemon, with its origin and token, for a module whose routes aren't in
 * the shared API client. Failures are reported as that client reports them: `ApiError` for an
 * answer that is an error, `NetworkError` when the daemon can't be reached.
 */
export async function daemonJson<T>(
  config: () => DaemonConfig,
  method: string,
  path: string,
  body?: unknown,
  fetchImpl: FetchLike = (input, init) => fetch(input, init),
): Promise<T> {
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
    res = await fetchImpl(`${origin}${path}`, init);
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
