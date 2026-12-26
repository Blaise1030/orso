/**
 * Updates the header GitHub star count in the browser, so a preview or a published page
 * can show a new count without waiting for the next site build.
 */
import { repoSlugFromUrl } from "./githubStars.ts";

const fill = (template: string, count: number) => template.replaceAll("{count}", String(count));

export async function refreshGithubStars(root: ParentNode = document, fetchImpl: typeof fetch = fetch) {
  const link = root.querySelector<HTMLAnchorElement>("a[data-github-stars]");
  if (!link) return;
  const href = link.dataset.githubHref ?? link.href;
  const slug = repoSlugFromUrl(href);
  if (!slug) return;
  try {
    const res = await fetchImpl(`https://api.github.com/repos/${slug}`, {
      headers: { Accept: "application/vnd.github+json" },
      cache: "no-store",
    });
    if (!res.ok) return;
    const data = (await res.json()) as { stargazers_count?: unknown };
    const count =
      typeof data?.stargazers_count === "number" && Number.isFinite(data.stargazers_count) && data.stargazers_count >= 0
        ? Math.floor(data.stargazers_count)
        : 0;
    const countEl = link.querySelector("[data-github-star-count]");
    if (countEl) countEl.textContent = String(count);
    const one = link.dataset.starLabelOne;
    const other = link.dataset.starLabelOther;
    if (one && other) link.setAttribute("aria-label", fill(count === 1 ? one : other, count));
  } catch {
    // Keep the count already on the page.
  }
}
