// "Send feedback" opens a prefilled GitHub issue: orso has no server to send reports to, and the
// user sees (and can edit) everything before it leaves the Mac. No logs or project content.
const ISSUES_NEW = "https://github.com/Blaise1030/orso/issues/new";

export function feedbackUrl(version: string | null, system: string): string {
  const body = [
    "**What happened, or what would you like?**",
    "",
    "",
    "---",
    `orso ${version ? `v${version.replace(/^v/, "")}` : "unknown version"} · ${system}`,
  ].join("\n");
  return `${ISSUES_NEW}?${new URLSearchParams({ body })}`;
}
