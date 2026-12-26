/**
 * GitHub star count for the header link. Successful reads are reused for a short time so a
 * static build shares one request. A failed request is not kept, so the next page can try
 * again. A missing repo, a failed request, or a repo with no stars all show as 0.
 */
type FetchLike = (input: string, init?: { headers?: Record<string, string>; cache?: RequestCache }) => Promise<{
  ok: boolean;
  json: () => Promise<unknown>;
}>;

export type StarCountOptions = {
  now?: () => number;
  ttlMs?: number;
};

const DEFAULT_TTL_MS = 30_000;

let cached: number | undefined;
let cachedAt = 0;
let inflight: Promise<number> | undefined;

/** `owner/name` from a github.com URL, or undefined when the link is not a repo. */
export function repoSlugFromUrl(href: string): string | undefined {
  try {
    const url = new URL(href);
    if (url.hostname !== "github.com" && url.hostname !== "www.github.com") return undefined;
    const [owner, name] = url.pathname.replace(/^\/+|\/+$/g, "").split("/");
    if (!owner || !name) return undefined;
    return `${owner}/${name.replace(/\.git$/i, "")}`;
  } catch {
    return undefined;
  }
}

const asCount = (value: unknown) =>
  typeof value === "number" && Number.isFinite(value) && value >= 0 ? Math.floor(value) : 0;

async function load(href: string, fetchImpl: FetchLike): Promise<number | undefined> {
  const slug = repoSlugFromUrl(href);
  if (!slug) return 0;
  try {
    const headers: Record<string, string> = {
      Accept: "application/vnd.github+json",
      "User-Agent": "orso-site",
    };
    const token = typeof process !== "undefined" ? process.env.GITHUB_TOKEN : undefined;
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await fetchImpl(`https://api.github.com/repos/${slug}`, { headers, cache: "no-store" });
    if (!res.ok) return undefined;
    const data = (await res.json()) as { stargazers_count?: unknown };
    return asCount(data?.stargazers_count);
  } catch {
    return undefined;
  }
}

/** Star count for a GitHub repo URL. Always a whole number; 0 when unknown. */
export async function githubStarCount(
  href: string,
  fetchImpl: FetchLike = fetch,
  { now = Date.now, ttlMs = DEFAULT_TTL_MS }: StarCountOptions = {},
): Promise<number> {
  const t = now();
  if (cached !== undefined && t - cachedAt < ttlMs) return cached;
  if (!inflight) {
    inflight = load(href, fetchImpl).then((count) => {
      inflight = undefined;
      if (count === undefined) return cached ?? 0;
      cached = count;
      cachedAt = now();
      return count;
    });
  }
  return inflight;
}

/** Clears the process cache. Tests only. */
export function resetGithubStarCount() {
  cached = undefined;
  cachedAt = 0;
  inflight = undefined;
}
