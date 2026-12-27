import en from "./i18n/messages/en.json";

/**
 * Site-wide name, links and release details, rendered by `layouts/Base.astro`. Every label the
 * visitor reads lives in `src/i18n/messages/en.json` (and its translations); links here name
 * their label by `key`: `nav.<key>` for header and footer nav links, `footer.links.<key>` for footer links.
 */
export type FooterLink = { key: keyof typeof en.footer.links; href: string };

export const site = {
  name: "Project Orso",
  /** Short promise, used after the name in the home page title. Edit it in messages/en.json (`site.tagline`). */
  tagline: en.site.tagline,
  /** Default meta description, social card text and llms.txt summary (under 160 characters). Edit it in messages/en.json (`site.description`). */
  description: en.site.description,
  /** Live origin for canonicals, sitemap, OG tags and JSON-LD. PUBLIC_SITE_URL overrides this at build. */
  url: "https://projectorso.cc",
  /** Default social card, served from `public/`. */
  ogImage: "/og-default.png",
  nav: [
    { key: "product", href: "#product" },
    { key: "howItWorks", href: "#how-it-works" },
    { key: "faq", href: "#faq" },
    { key: "blog", href: "/blog/" },
    { key: "help", href: "/help/" },
  ],
  /** Header links, shown in the right-hand island. */
  headerNav: [
    { key: "blog", href: "/blog/" },
    { key: "help", href: "/help/" },
  ],
  /** Header secondary action; set to `null` to hide it. */
  secondaryCta: { key: "github", href: "https://github.com/Blaise1030/orso" },
  /** Header call to action; set to `null` to hide it. */
  cta: { key: "getOrso", href: "#get-orso" },
  /**
   * Download button. Links use GitHub's `releases/latest/download` alias, so they always serve the
   * newest release; every release must publish assets named `orso-<target>.<ext>` (see release.yml
   * and desktop-release.yml).
   */
  release: {
    repo: "https://github.com/Blaise1030/orso",
    /** Shown in the thank-you popup after a download. */
    sponsorUrl: "https://github.com/sponsors/Blaise1030",
    /** "Tell me what broke" link beside the download buttons: opens a new GitHub issue. */
    feedbackUrl: "https://github.com/Blaise1030/orso/issues/new",
    downloads: [
      { os: "mac", label: "macOS", detail: "Apple Silicon", target: "aarch64-apple-darwin", ext: "dmg" },
      { os: "mac", label: "macOS", detail: "Intel", target: "x86_64-apple-darwin", ext: "dmg" },
    ],
  },
  footer: {
    links: [
      { key: "privacy", href: "/privacy/" },
      { key: "terms", href: "/terms/" },
    ],
    source: { key: "openSource", href: "https://github.com/Blaise1030/orso" },
    license: { key: "licence", href: "https://github.com/Blaise1030/orso/blob/main/LICENSE" },
    /** Footer-only links, appended to the column of the same name after the header nav links. */
    extra: {
      Product: [
        { key: "download", href: "#cta" },
        { key: "changelog", href: "/changelog/" },
        { key: "releases", href: "https://github.com/Blaise1030/orso/releases" },
      ],
      Resources: [
        { key: "blogTopics", href: "/blog/categories/" },
        { key: "compare", href: "/compare/" },
        { key: "llms", href: "/llms.txt" },
        { key: "brand", href: "/brand/" },
      ],
      More: [
        { key: "reportIssue", href: "https://github.com/Blaise1030/orso/issues/new?template=bug_report.yml" },
        { key: "requestFeature", href: "https://github.com/Blaise1030/orso/issues/new?template=feature_request.yml" },
        { key: "sponsor", href: "https://github.com/sponsors/Blaise1030" },
      ],
    } as Record<string, FooterLink[]>,
  },
  socials: [
    { key: "github", href: "https://github.com/Blaise1030/orso", icon: "github" as const },
    { key: "portfolio", href: "https://blaisetiong.dev", icon: "globe" as const },
    { key: "x", href: "https://x.com/blaise1030", icon: "x" as const },
  ],
  /** Product Hunt featured badge in the footer. Light and dark SVGs follow the colour scheme. */
  productHunt: {
    href: "https://www.producthunt.com/products/orso-2?embed=true&utm_source=badge-featured&utm_medium=badge&utm_campaign=badge-orso-2",
    badge: {
      light: "https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=1383342&theme=light",
      dark: "https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=1383342&theme=dark",
    },
  },
};
