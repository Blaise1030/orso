/**
 * Where the demo opens, from the site page the visitor came from (`?path=/blog/welcome/`): a blog post
 * or help article opens that entry in Content, the Blog and Help indexes open their collection, and
 * any other page opens in the preview. The preview always shows the page they came from.
 * Only the landing page starts on first-run setup; the others go straight to their module.
 */
export interface DemoStart {
  /** Route inside the demo project. */
  route: string;
  /** Page the preview frame shows. */
  previewPath: string;
  /** Show first-run setup first. */
  setup: boolean;
}

const PROJECT = "/p/demo";

export function demoStart(raw: string | null): DemoStart {
  // Only a site path: never another origin, whatever the query says. A parser reads `\` as `/` and drops tabs and
  // newlines, so `/\host` and `/<tab>/host` are other origins too.
  const full = raw && /^\/(?![/\\])/.test(raw) && !/[\\\u0000-\u001f]/.test(raw) ? raw : "/";
  // Content is English; other languages still preview their own page.
  const path = full.replace(/^\/(zh|ms)(?=\/|$)/, "") || "/";
  const page = path.match(/^\/(blog|help)\/([^/]+)\/?$/);
  const collections: Record<string, string> = { blog: "blog", help: "helpDocs" };
  if (page && page[2] !== "categories" && page[2] !== "category") {
    return { route: `${PROJECT}/content/${collections[page[1]!]}/${page[2]}`, previewPath: full, setup: false };
  }
  const index = path.match(/^\/(blog|help)\/?$/);
  if (index) return { route: `${PROJECT}/content/${collections[index[1]!]}`, previewPath: full, setup: false };
  return { route: `${PROJECT}/preview`, previewPath: full, setup: path === "/" };
}
