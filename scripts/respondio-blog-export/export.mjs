#!/usr/bin/env node
import { access, mkdir, rename, writeFile } from "node:fs/promises";
import path from "node:path";
import { parseArgs } from "node:util";

import {
  collectEntries,
  createLimiter,
  frontmatter,
  htmlToMarkdown,
  imageAssetName,
  imageDownloadUrl,
  parseHtml,
  rewriteImages,
  validateParsed,
} from "./lib.mjs";

const SITEMAPS = {
  posts: "https://respond.io/sitemap-blogs.xml",
  categories: "https://respond.io/sitemap-categories.xml",
  tags: "https://respond.io/sitemap-tags.xml",
  authors: "https://respond.io/sitemap-author.xml",
};

const FOLDERS = {
  posts: "posts",
  categories: "categories",
  tags: "tags",
  authors: "authors",
};

const USER_AGENT =
  "orso-blog-export/1.0 (+https://github.com/Blaise1030/cms; migration research)";
const IMAGE_HEADERS = { "user-agent": USER_AGENT, accept: "image/avif,image/webp,image/*,*/*;q=0.8" };
const HTML_HEADERS = {
  "user-agent": USER_AGENT,
  accept: "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
  "accept-language": "en-US,en;q=0.9",
};

const help = `Usage: node export.mjs [options]

Downloads respond.io blog posts, categories, tags and authors as Markdown.

Options:
  --out <dir>          Output directory (default: ./blog-export)
  --locale <list>      Comma-separated locale codes, e.g. en,es,ar (default: all)
  --only <list>        Collections to export: posts,categories,tags,authors
                       (default: all four)
  --limit <n>          Maximum entries per collection per locale (for test runs)
  --image-width <n>    Width requested from the image CDN (default: 1600; 0 = original)
  --no-images          Leave images pointing at the live CDN
  --concurrency <n>    Parallel page requests (default: 4)
  --image-concurrency  Parallel image downloads (default: 8)
  --delay <ms>         Minimum gap between page request starts (default: 250)
  --force              Overwrite existing Markdown files
  --dry-run            Print what would be downloaded without fetching pages
  -h, --help           Show this help
`;

function parseNumber(value, name, { min = 0 } = {}) {
  const parsed = Number(value);
  if (!Number.isFinite(parsed) || parsed < min) throw new Error(`Invalid --${name}: ${value}`);
  return parsed;
}

const { values } = parseArgs({
  options: {
    out: { type: "string", default: "blog-export" },
    locale: { type: "string" },
    only: { type: "string", default: "posts,categories,tags,authors" },
    limit: { type: "string" },
    "image-width": { type: "string", default: "1600" },
    "no-images": { type: "boolean", default: false },
    concurrency: { type: "string", default: "4" },
    "image-concurrency": { type: "string", default: "8" },
    delay: { type: "string", default: "250" },
    force: { type: "boolean", default: false },
    "dry-run": { type: "boolean", default: false },
    help: { type: "boolean", short: "h", default: false },
  },
});

if (values.help) {
  process.stdout.write(help);
  process.exit(0);
}

const outDir = path.resolve(values.out);
const locales = values.locale
  ? new Set(values.locale.split(",").map((value) => value.trim()).filter(Boolean))
  : null;
const only = values.only.split(",").map((value) => value.trim()).filter(Boolean);
for (const kind of only) {
  if (!FOLDERS[kind]) throw new Error(`Unknown --only value: ${kind}`);
}
const limit = values.limit ? parseNumber(values.limit, "limit", { min: 1 }) : 0;
const imageWidth = parseNumber(values["image-width"], "image-width");
const concurrency = parseNumber(values.concurrency, "concurrency", { min: 1 });
const imageConcurrency = parseNumber(values["image-concurrency"], "image-concurrency", { min: 1 });
const delay = parseNumber(values.delay, "delay");
const noImages = values["no-images"];
const force = values.force;

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

let nextRequestAt = 0;
async function throttle() {
  const now = Date.now();
  const wait = Math.max(0, nextRequestAt - now);
  nextRequestAt = Math.max(now, nextRequestAt) + delay;
  if (wait > 0) await sleep(wait);
}

async function request(url, headers, { retries = 3, throttled = true } = {}) {
  let lastError;
  for (let attempt = 0; attempt <= retries; attempt++) {
    try {
      if (throttled) await throttle();
      const response = await fetch(url, { headers, redirect: "follow" });
      if (!response.ok) throw new Error(`${response.status} ${response.statusText}`);
      return response;
    } catch (error) {
      lastError = error;
      if (attempt < retries) await sleep(1000 * 2 ** attempt);
    }
  }
  throw lastError;
}

async function fetchText(url) {
  const response = await request(url, HTML_HEADERS);
  return response.text();
}

async function exists(file) {
  try {
    await access(file);
    return true;
  } catch {
    return false;
  }
}

async function mapLimit(items, limitCount, worker) {
  let cursor = 0;
  const runners = Array.from({ length: Math.min(limitCount, items.length) }, async () => {
    while (cursor < items.length) {
      const item = items[cursor++];
      await worker(item);
    }
  });
  await Promise.all(runners);
}

function selectEntries(entries) {
  const chosen = [];
  const counts = new Map();
  for (const entry of entries) {
    if (locales && !locales.has(entry.locale)) continue;
    const count = counts.get(entry.locale) ?? 0;
    if (limit && count >= limit) continue;
    counts.set(entry.locale, count + 1);
    chosen.push(entry);
  }
  return chosen;
}

function safeSlug(value) {
  return (
    value
      .replace(/[^a-zA-Z0-9._-]+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-|-$/g, "") || "entry"
  );
}

function cleanFields(fields) {
  return Object.fromEntries(
    Object.entries(fields).filter(([, value]) => {
      if (value === undefined || value === null || value === "") return false;
      if (Array.isArray(value) && value.length === 0) return false;
      return true;
    }),
  );
}

const imageJobs = new Map();
const imageLimit = createLimiter(imageConcurrency);

async function downloadImage(url) {
  const name = imageAssetName(url);
  const destination = path.join(outDir, "images", name);
  if (await exists(destination)) return name;

  return imageLimit(async () => {
    if (await exists(destination)) return name;
    const response = await request(imageDownloadUrl(url, imageWidth), IMAGE_HEADERS, {
      throttled: false,
    });
    const bytes = Buffer.from(await response.arrayBuffer());
    await mkdir(path.dirname(destination), { recursive: true });
    const temporary = `${destination}.tmp-${process.pid}-${Math.random().toString(36).slice(2)}`;
    await writeFile(temporary, bytes);
    await rename(temporary, destination);
    return name;
  });
}

function ensureImage(url) {
  if (imageJobs.has(url)) return imageJobs.get(url);
  const job = downloadImage(url).catch((error) => {
    process.stderr.write(`  ! image failed ${url}: ${error.message}\n`);
    return null;
  });
  imageJobs.set(url, job);
  return job;
}

async function exportEntry(entry, stats) {
  const destination = path.join(outDir, FOLDERS[entry.kind], entry.locale, `${safeSlug(entry.slug)}.md`);
  if (!force && (await exists(destination))) {
    stats.skipped++;
    return { state: "skipped" };
  }

  const html = await fetchText(entry.url);
  const parsed = parseHtml(entry.kind, html, entry.url);
  validateParsed(entry.kind, parsed);
  const fields = { ...parsed.fields };

  let body = "";
  if (entry.kind === "posts") {
    const mapping = {};
    if (!noImages) {
      await Promise.all(
        parsed.imageUrls.map(async (url) => {
          const name = await ensureImage(url);
          if (name) mapping[url] = `../../images/${name}`;
        }),
      );
    }
    if (fields.coverImage && mapping[fields.coverImage]) fields.coverImage = mapping[fields.coverImage];
    const rewritten = rewriteImages(parsed.bodyHtml, mapping);
    body = htmlToMarkdown(rewritten);
  } else if (entry.kind === "authors" && fields.avatar && !noImages) {
    const name = await ensureImage(fields.avatar);
    if (name) fields.avatar = `../../images/${name}`;
  }

  const content = frontmatter(cleanFields(fields)) + (body ? `\n${body}` : "");
  await mkdir(path.dirname(destination), { recursive: true });
  const temporary = `${destination}.tmp-${process.pid}-${Math.random().toString(36).slice(2)}`;
  await writeFile(temporary, content);
  await rename(temporary, destination);
  stats.written++;
  return { state: "written" };
}

function countByLocale(entries) {
  const counts = {};
  for (const entry of entries) counts[entry.locale] = (counts[entry.locale] ?? 0) + 1;
  return counts;
}

function formatCounts(counts) {
  return Object.entries(counts)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([locale, count]) => `${locale} ${count}`)
    .join(", ");
}

async function main() {
  const started = Date.now();
  const xmlByKind = {};
  for (const kind of only) {
    xmlByKind[kind] = await fetchText(SITEMAPS[kind]);
  }

  const work = {};
  for (const kind of only) {
    const entries = selectEntries(collectEntries(xmlByKind[kind], kind)).sort(
      (a, b) => a.locale.localeCompare(b.locale) || a.slug.localeCompare(b.slug),
    );
    work[kind] = entries;
  }

  if (values["dry-run"]) {
    for (const kind of only) {
      const entries = work[kind];
      process.stdout.write(
        `${kind}: ${entries.length} total — ${formatCounts(countByLocale(entries))}\n`,
      );
    }
    return;
  }

  await mkdir(outDir, { recursive: true });
  const stats = {};
  const failures = [];
  for (const kind of only) {
    stats[kind] = {};
  }

  for (const kind of only) {
    const entries = work[kind];
    process.stdout.write(`\n${kind}: ${entries.length} entries\n`);
    let done = 0;
    await mapLimit(entries, concurrency, async (entry) => {
      const localeStats = (stats[kind][entry.locale] ??= { written: 0, skipped: 0, failed: 0 });
      const startedAt = Date.now();
      try {
        const result = await exportEntry(entry, localeStats);
        done++;
        process.stdout.write(
          `  [${done}/${entries.length}] ${entry.locale}/${entry.slug} ${result.state} ${Date.now() - startedAt}ms\n`,
        );
      } catch (error) {
        localeStats.failed++;
        done++;
        failures.push({
          collection: kind,
          locale: entry.locale,
          slug: entry.slug,
          url: entry.url,
          error: error.message,
        });
        process.stderr.write(`  [${done}/${entries.length}] ${entry.locale}/${entry.slug} FAILED: ${error.message}\n`);
      }
    });
  }

  const manifest = {
    source: "https://respond.io",
    generatedAt: new Date().toISOString(),
    out: outDir,
    options: {
      locales: locales ? [...locales] : null,
      only,
      limit: limit || null,
      imageWidth,
      noImages,
    },
    collections: stats,
    failures,
    elapsedSeconds: Math.round((Date.now() - started) / 1000),
  };
  await writeFile(path.join(outDir, "manifest.json"), `${JSON.stringify(manifest, null, 2)}\n`);

  const written = Object.values(stats).flatMap((localesForKind) =>
    Object.values(localesForKind).map((entry) => entry.written),
  ).reduce((sum, value) => sum + value, 0);
  const skipped = Object.values(stats).flatMap((localesForKind) =>
    Object.values(localesForKind).map((entry) => entry.skipped),
  ).reduce((sum, value) => sum + value, 0);

  process.stdout.write(
    `\nDone: ${written} written, ${skipped} skipped, ${failures.length} failed in ${manifest.elapsedSeconds}s\n`,
  );
  process.stdout.write(`Manifest: ${path.join(outDir, "manifest.json")}\n`);
}

main().catch((error) => {
  process.stderr.write(`Export failed: ${error.stack ?? error.message}\n`);
  process.exit(1);
});
