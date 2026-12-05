/** Links and release details for the landing page. Copy comes from site/src/i18n/messages/en.json. */
const repo = "https://github.com/Blaise1030/cms";

export const site = {
  name: "Project Orso",
  title: "Project Orso: your repository is already a CMS",
  description:
    "Give your team an editor for the Markdown in your repo. Every change is a pull request. Content stays yours.",
  repo,
  releases: `${repo}/releases`,
  issues: `${repo}/issues`,
  license: `${repo}/blob/main/LICENSE`,
  /** Versionless aliases published by release.yml; they always serve the newest release. */
  download: {
    appleSilicon: `${repo}/releases/latest/download/orso-aarch64-apple-darwin.dmg`,
    intel: `${repo}/releases/latest/download/orso-x86_64-apple-darwin.dmg`,
  },
  setupCommand: "npx skills add Blaise1030/cms --skill setup-orso",
};
