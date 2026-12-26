/**
 * GitHub star count for the header link. Read once per process from GitHub's public repo
 * API, so a static build (and `astro dev`) shares one request. A missing repo, a failed
 * request, or a repo with no stars all show as 0.
 */
type FetchLike = (input: string, init?: { headers?: Record<string, string> }) => Promise<{
  ok: boolean;
  json: () => Promise<unknown>;
}>;

let cached: number | undefined;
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

async function load(href: string, fetchImpl: FetchLike): Promise<number> {
  const slug = repoSlugFromUrl(href);
  if (!slug) return 0;
  try {
    const headers: Record<string, string> = {
      Accept: "application/vnd.github+json",
      "User-Agent": "orso-site",
    };
    const token = typeof process !== "undefined" ? process.env.GITHUB_TOKEN : undefined;
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await fetchImpl(`https://api.github.com/repos/${slug}`, { headers });
    if (!res.ok) return 0;
    const data = (await res.json()) as { stargazers_count?: unknown };
    return asCount(data?.stargazers_count);
  } catch {
    return 0;
  }
}

/** Star count for a GitHub repo URL. Always a whole number; 0 when unknown. */
export async function githubStarCount(href: string, fetchImpl: FetchLike = fetch): Promise<number> {
  if (cached !== undefined) return cached;
  if (!inflight) {
    inflight = load(href, fetchImpl).then((count) => {
      cached = count;
      return count;
    });
  }
  return inflight;
}

/** Clears the process cache. Tests only. */
export function resetGithubStarCount() {
  cached = undefined;
  inflight = undefined;
}
