/** One line under the Review inbox title in the project top bar. */
export function reviewInboxSubtitle(repo: string | null | undefined, labels: readonly string[]): string | null {
  if (!repo && labels.length === 0) return null;
  return `Shared changes${repo ? ` on ${repo}` : ""}${labels.length ? ` labelled ${labels.join(", ")}` : ""}`;
}