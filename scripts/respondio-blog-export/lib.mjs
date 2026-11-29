import { createHash } from "node:crypto";

import yaml from "js-yaml";
import { parseHTML } from "linkedom";
import TurndownService from "turndown";
import gfmPlugin from "turndown-plugin-gfm";

const { gfm } = gfmPlugin;

/** The sitemap section for each exported collection. */
export const SECTIONS = {
  posts: "blog",
  categories: "category",
  tags: "tag",
  authors: "author",
};

const LOCALE = /^[a-z]{2}$/;

function stripQuery(value) {
  const url = new URL(value, "https://respond.io");
  url.search = "";
  url.hash = "";
  return url.toString();
}

function pathParts(value) {
  return new URL(value).pathname.replace(/^\/+|\/+$/g, "").split("/").filter(Boolean);
}

function localeFor(url, section) {
  const parts = pathParts(url);
  const at = parts.indexOf(section);
  if (at > 0 && LOCALE.test(parts[0])) return parts[0];
  return "en";
}

function decodeEntities(value = "") {
  return value
    .replace(/&#(\d+);/g, (_, code) => String.fromCodePoint(Number(code)))
    .replace(/&#x([0-9a-f]+);/gi, (_, code) => String.fromCodePoint(parseInt(code, 16)))
    .replace(/&(amp|lt|gt|quot|apos|nbsp|ndash|mdash|hellip|rsquo|lsquo|ldquo|rdquo);/g, (_, name) => ({
      amp: "&",
      lt: "<",
      gt: ">",
      quot: '"',
      apos: "'",
      nbsp: " ",
      ndash: "–",
      mdash: "—",
      hellip: "…",
      rsquo: "’",
      lsquo: "‘",
      ldquo: "“",
      rdquo: "”",
    })[name]);
}

function textOf(element) {
  return decodeEntities(element?.textContent ?? "").replace(/\s+/g, " ").trim();
}

function meta(document, key) {
  const element = document.querySelector(`meta[property="${key}"], meta[name="${key}"]`);
  return element?.getAttribute("content")?.trim() ?? "";
}

function jsonLdNodes(document) {
  const nodes = [];
  const visit = (value) => {
    if (Array.isArray(value)) {
      value.forEach(visit);
    } else if (value && typeof value === "object") {
      if (Array.isArray(value["@graph"])) value["@graph"].forEach(visit);
      else if (value["@type"]) nodes.push(value);
    }
  };
  for (const script of document.querySelectorAll('script[type="application/ld+json"]')) {
    try {
      visit(JSON.parse(script.textContent));
    } catch {
      // A malformed block should not hide the rest of the page.
    }
  }
  return nodes;
}

function nodeOfType(nodes, type) {
  return nodes.find((node) => (Array.isArray(node["@type"]) ? node["@type"].includes(type) : node["@type"] === type));
}

function imageValue(value) {
  if (typeof value === "string") return value;
  if (Array.isArray(value)) return imageValue(value[0]);
  if (value && typeof value === "object") return imageValue(value.url ?? value["@id"]);
  return "";
}

function classNameOf(element) {
  const value = element?.getAttribute?.("class");
  return typeof value === "string" ? value : "";
}

/** Ignore Builder.io chrome and empty placeholders when looking for page copy. */
function meaningful(value) {
  const text = decodeEntities(value).replace(/\s+/g, " ").trim();
  return text && !/^(?:🚀|Oops!|We could not find|3x Your Business Results)/i.test(text) ? text : "";
}

function firstMeaningfulBuilderText(document) {
  for (const element of document.querySelectorAll(".builder-text")) {
    const value = meaningful(textOf(element));
    if (value) return value;
  }
  return "";
}

/**
 * A small FIFO concurrency limiter, used to keep image downloads busy without
 * tying them to the polite page-request rate.
 */
export function createLimiter(max) {
  let active = 0;
  const queue = [];
  const next = () => {
    if (active >= max || queue.length === 0) return;
    const { task, resolve, reject } = queue.shift();
    active++;
    Promise.resolve()
      .then(task)
      .then(resolve, reject)
      .finally(() => {
        active--;
        next();
      });
  };
  return (task) =>
    new Promise((resolve, reject) => {
      queue.push({ task, resolve, reject });
      next();
    });
}

/** Read one sitemap and return only the URLs of the requested collection. */
export function collectEntries(xml, kind) {
  const section = SECTIONS[kind];
  if (!section) throw new Error(`Unknown collection: ${kind}`);

  const seen = new Set();
  const entries = [];
  for (const match of xml.matchAll(/<loc>\s*([^<\s]+)\s*<\/loc>/g)) {
    const url = match[1].replace(/\/+$/, "");
    const parts = pathParts(url);
    const at = parts.indexOf(section);
    if (at === -1) continue;
    if (parts.length !== at + 2) continue;
    if (at === 1 && !LOCALE.test(parts[0])) continue;
    const slug = decodeURIComponent(parts.at(-1));
    if (!slug || seen.has(url)) continue;
    seen.add(url);
    entries.push({ kind, locale: localeFor(url, section), slug, url });
  }
  return entries;
}

/** Turn an ISO timestamp into the YYYY-MM-DD string Astro's date fields expect. */
export function dateOnly(value) {
  const match = String(value ?? "").match(/^\d{4}-\d{2}-\d{2}/);
  return match?.[0];
}

function referenceSlug(href, section) {
  const parts = pathParts(new URL(href, "https://respond.io"));
  const at = parts.indexOf(section);
  if (at === -1 || parts.length !== at + 2) return "";
  return decodeURIComponent(parts.at(-1));
}

function references(document, section) {
  const found = new Set();
  for (const anchor of document.querySelectorAll("a[href]")) {
    const slug = referenceSlug(anchor.getAttribute("href"), section);
    if (slug) found.add(slug);
  }
  return found;
}

function categoryReferences(document, nodes) {
  const found = new Set();
  for (const node of nodes) {
    if (nodeOfType([node], "BreadcrumbList") === undefined) continue;
    for (const item of node.itemListElement ?? []) {
      const slug = referenceSlug(item.item ?? "", "category");
      if (slug) found.add(slug);
    }
  }
  for (const slug of references(document, "category")) found.add(slug);
  return [...found].sort();
}

function tagReferences(document) {
  return [...references(document, "tag")].sort();
}

function authorReference(document, nodes) {
  const article = nodeOfType(nodes, "Article") ?? nodeOfType(nodes, "BlogPosting");
  const author = Array.isArray(article?.author) ? article.author[0] : article?.author;
  const fromLd = referenceSlug(author?.url ?? "", "author");
  if (fromLd) return fromLd;
  return references(document, "author").values().next().value ?? "";
}

function bodyImages(html) {
  const { document } = parseHTML(`<html><body>${html}</body></html>`);
  const found = [];
  const seen = new Set();
  for (const image of document.querySelectorAll("img[src]")) {
    const src = image.getAttribute("src") ?? "";
    if (!src || src.startsWith("data:")) continue;
    const clean = stripQuery(src);
    if (seen.has(clean)) continue;
    seen.add(clean);
    found.push(clean);
  }
  return found;
}

/**
 * Read a post, category, tag or author page.
 *
 * Returns `{ fields, bodyHtml, imageUrls }`; only posts have a body, and image
 * URLs are absolute and free of CDN query strings so they can be deduplicated.
 */
export function parseHtml(kind, html, url) {
  const { document } = parseHTML(html);
  const nodes = jsonLdNodes(document);
  const locale = localeFor(url, SECTIONS[kind]);
  const sourceUrl = stripQuery(url);

  if (kind === "posts") {
    const article = nodeOfType(nodes, "Article") ?? nodeOfType(nodes, "BlogPosting") ?? {};
    const title = textOf(document.querySelector("h1")) || decodeEntities(article.headline) || meta(document, "og:title");
    const description = meta(document, "description") || decodeEntities(article.description) || meta(document, "og:description");
    const rawCover = imageValue(article.image) || meta(document, "og:image");
    const coverImage = rawCover ? stripQuery(rawCover) : "";
    const coverAlt = meta(document, "og:image:alt") || title;
    const articleElement = document.querySelector("article[builder-id]");
    const blocks = [...(articleElement?.querySelectorAll(".builder-text") ?? [])];
    const bodyHtml = blocks.length
      ? blocks.map((block) => block.innerHTML).join("\n")
      : (articleElement?.innerHTML ?? "");
    const imageUrls = [...new Set([coverImage, ...bodyImages(bodyHtml)].filter(Boolean))];

    const fields = {
      title,
      description,
      pubDate: dateOnly(article.datePublished || meta(document, "article:published_time")),
      updated: dateOnly(article.dateModified),
      coverImage,
      coverAlt,
      categories: categoryReferences(document, nodes),
      tags: tagReferences(document),
      author: authorReference(document, nodes),
      locale,
      sourceUrl,
    };
    return { fields, bodyHtml, imageUrls };
  }

  if (kind === "categories") {
    return {
      fields: {
        title: textOf(document.querySelector("h1")) || meta(document, "og:title"),
        description: firstMeaningfulBuilderText(document) || meta(document, "description"),
        locale,
        sourceUrl,
      },
      bodyHtml: "",
      imageUrls: [],
    };
  }

  if (kind === "tags") {
    return {
      fields: {
        title: textOf(document.querySelector("h1")) || meta(document, "og:title"),
        description: firstMeaningfulBuilderText(document) || meta(document, "description"),
        locale,
        sourceUrl,
      },
      bodyHtml: "",
      imageUrls: [],
    };
  }

  if (kind === "authors") {
    const person = nodeOfType(nodes, "Person") ?? {};
    const rawAvatar = imageValue(person.image);
    const avatar = rawAvatar ? stripQuery(rawAvatar) : "";
    return {
      fields: {
        name: decodeEntities(person.name) || textOf(document.querySelector("h1")),
        bio: firstMeaningfulBuilderText(document) || decodeEntities(person.description),
        avatar,
        locale,
        sourceUrl,
      },
      bodyHtml: "",
      imageUrls: avatar ? [avatar] : [],
    };
  }

  throw new Error(`Unknown collection: ${kind}`);
}

/** Refuse a page that parsed to a challenge screen or an empty article. */
export function validateParsed(kind, parsed) {
  if (!parsed.fields?.title?.trim()) throw new Error("page has no title");
  if (kind === "posts" && !parsed.bodyHtml?.trim()) throw new Error("post has no body");
}

/** Replace image sources with downloaded files and drop responsive variants. */
export function rewriteImages(html, mapping) {
  const { document } = parseHTML(`<html><body>${html}</body></html>`);
  for (const image of document.querySelectorAll("img")) {
    const src = image.getAttribute("src") ?? "";
    const local = mapping[stripQuery(src)] ?? mapping[src];
    if (local) image.setAttribute("src", local);
    image.removeAttribute("srcset");
    image.removeAttribute("sizes");
  }
  return document.body.innerHTML;
}

const turndown = new TurndownService({
  headingStyle: "atx",
  codeBlockStyle: "fenced",
  bulletListMarker: "-",
  emDelimiter: "*",
  strongDelimiter: "**",
  linkStyle: "inlined",
});

turndown.use(gfm);
turndown.remove(["style", "script", "noscript", "svg", "button", "form"]);
turndown.addRule("iframe", {
  filter: "iframe",
  replacement: (_content, node) => {
    const src = node.getAttribute("src");
    return src ? `\n\n<iframe src="${src}"></iframe>\n\n` : "";
  },
});

/** Convert the Builder.io rich-text HTML into Markdown. */
export function htmlToMarkdown(html) {
  return turndown
    .turndown(html)
    .replace(/\u00a0/g, " ")
    .replace(/^- {2,}/gm, "- ")
    .replace(/^[ \t]+$/gm, "")
    .replace(/\n{3,}/g, "\n\n")
    .trim()
    .concat("\n");
}

/** YAML frontmatter for one exported entry. */
export function frontmatter(fields) {
  const body = yaml.dump(fields, {
    lineWidth: -1,
    noRefs: true,
    sortKeys: false,
    quotingType: '"',
  });
  return `---\n${body}---\n`;
}

/** Stable, readable filename for an image URL. */
export function imageAssetName(value) {
  const clean = stripQuery(value);
  const path = new URL(clean).pathname;
  let base = decodeURIComponent(path.split("/").pop() || "image");
  base = base.replace(/[^a-zA-Z0-9._-]+/g, "-").replace(/-+/g, "-").replace(/^-|-$/g, "") || "image";
  const extension = base.match(/\.([a-zA-Z0-9]+)$/);
  if (extension) base = `${base.slice(0, -extension[0].length)}.${extension[1].toLowerCase()}`;
  const hash = createHash("sha1").update(clean).digest("hex").slice(0, 10);
  return `${hash}-${base}`;
}

/** Ask the Contentful proxy for a resized copy; SVGs stay untouched. */
export function imageDownloadUrl(value, width) {
  const clean = stripQuery(value);
  if (!width || /\.svg$/i.test(new URL(clean).pathname)) return clean;
  return `${clean}?w=${width}&q=80`;
}
