import test from "node:test";
import assert from "node:assert/strict";
import yaml from "js-yaml";

import {
  collectEntries,
  createLimiter,
  dateOnly,
  frontmatter,
  htmlToMarkdown,
  imageAssetName,
  imageDownloadUrl,
  parseHtml,
  rewriteImages,
  validateParsed,
} from "./lib.mjs";

function sitemap(...locs) {
  return `<urlset>${locs.map((loc) => `<url><loc>${loc}</loc></url>`).join("")}</urlset>`;
}

const POST_HTML = `<!doctype html><html><head>
  <meta name="description" content="A &amp; B description">
  <meta property="og:title" content="Post &amp; Title">
  <meta property="og:image" content="https://cdn.example.com/cover.png?w=400">
  <script type="application/ld+json">${JSON.stringify({
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": "Article",
        headline: "Post &amp; Title",
        description: "LD description",
        datePublished: "2026-11-20T00:00:00.000Z",
        dateModified: "2026-11-21T09:00:00.000Z",
        image: "https://cdn.example.com/cover.png",
        author: { "@type": "Person", name: "A", url: "https://respond.io/es/author/a" },
        genre: ["How To Article"],
      },
      {
        "@type": "BreadcrumbList",
        itemListElement: [
          { position: 1, item: "https://respond.io/" },
          { position: 2, item: "https://respond.io/es/category/how-to-article" },
        ],
      },
    ],
  })}</script>
</head><body>
  <article builder-id="post"><div class="builder-text"><h2>Body</h2><p>Hello</p><img src="https://cdn.example.com/inline.png?w=800" alt="Inline"></div></article>
  <a href="/es/tag/whatsapp">WhatsApp</a>
  <a href="/es/tag/automation">Automation</a>
</body></html>`;

const CATEGORY_HTML = `<html><body>
  <h1>How To Article ✍🏻</h1>
  <div class="builder-text">A step-by-step guides on how to</div>
  <div class="builder-text">🚀</div>
  <div class="builder-text">3x Your Business Results with Respond.io 🚀</div>
</body></html>`;

const TAG_HTML = `<html><body>
  <h1>WhatsApp</h1>
  <div class="builder-text">Articles tagged with this keyword.</div>
</body></html>`;

const AUTHOR_HTML = `<html><head>
  <script type="application/ld+json">${JSON.stringify({
    "@context": "https://schema.org",
    "@type": "Person",
    name: "Román Filgueira",
    description: "See all articles written by Román Filgueira.",
    image: "https://cdn.example.com/roman.svg",
  })}</script>
</head><body>
  <h1>Román Filgueira</h1>
  <div class="builder-text">Román Filgueira, a University of Vigo graduate.</div>
</body></html>`;

test("collectEntries groups localized post URLs and skips indexes", () => {
  const xml = sitemap(
    "https://respond.io/blog/whatsapp-automation",
    "https://respond.io/es/blog/whatsapp-automation",
    "https://respond.io/blog",
    "https://respond.io/es/blog",
    "https://respond.io/blog/categories/whatsapp",
  );

  assert.deepEqual(collectEntries(xml, "posts"), [
    { kind: "posts", locale: "en", slug: "whatsapp-automation", url: "https://respond.io/blog/whatsapp-automation" },
    { kind: "posts", locale: "es", slug: "whatsapp-automation", url: "https://respond.io/es/blog/whatsapp-automation" },
  ]);
});

test("collectEntries parses the category, tag and author sitemaps", () => {
  assert.deepEqual(collectEntries(sitemap("https://respond.io/category/concepts", "https://respond.io/ar/category/concepts"), "categories"), [
    { kind: "categories", locale: "en", slug: "concepts", url: "https://respond.io/category/concepts" },
    { kind: "categories", locale: "ar", slug: "concepts", url: "https://respond.io/ar/category/concepts" },
  ]);
  assert.deepEqual(collectEntries(sitemap("https://respond.io/tag/whatsapp"), "tags"), [
    { kind: "tags", locale: "en", slug: "whatsapp", url: "https://respond.io/tag/whatsapp" },
  ]);
  assert.deepEqual(collectEntries(sitemap("https://respond.io/author/roman-filgueira"), "authors"), [
    { kind: "authors", locale: "en", slug: "roman-filgueira", url: "https://respond.io/author/roman-filgueira" },
  ]);
});

test("parseHtml reads a post's metadata, references and body", () => {
  const { fields, bodyHtml, imageUrls } = parseHtml("posts", POST_HTML, "https://respond.io/es/blog/whatsapp-automation");

  assert.equal(fields.title, "Post & Title");
  assert.equal(fields.description, "A & B description");
  assert.equal(fields.pubDate, "2026-11-20");
  assert.equal(fields.updated, "2026-11-21");
  assert.equal(fields.coverImage, "https://cdn.example.com/cover.png");
  assert.equal(fields.coverAlt, "Post & Title");
  assert.deepEqual(fields.categories, ["how-to-article"]);
  assert.deepEqual(fields.tags, ["automation", "whatsapp"]);
  assert.equal(fields.author, "a");
  assert.equal(fields.locale, "es");
  assert.equal(fields.sourceUrl, "https://respond.io/es/blog/whatsapp-automation");
  assert.match(bodyHtml, /<h2>Body<\/h2>/);
  assert.deepEqual(imageUrls, [
    "https://cdn.example.com/cover.png",
    "https://cdn.example.com/inline.png",
  ]);
});

test("parseHtml omits a cover and avatar when the page has no image", () => {
  const html = `<html><head>
    <script type="application/ld+json">${JSON.stringify({
      "@type": "Article",
      headline: "No image",
      author: { "@type": "Person", url: "https://respond.io/author/a" },
    })}</script>
  </head><body><article builder-id="post"><div class="builder-text"><p>Body</p></div></article></body></html>`;

  const post = parseHtml("posts", html, "https://respond.io/blog/no-image");
  assert.equal(post.fields.coverImage, "");
  assert.deepEqual(post.imageUrls, []);

  const author = parseHtml("authors", html, "https://respond.io/author/a");
  assert.equal(author.fields.avatar, "");
  assert.deepEqual(author.imageUrls, []);
});

test("parseHtml reads a category's title and tagline", () => {
  const { fields } = parseHtml("categories", CATEGORY_HTML, "https://respond.io/es/category/how-to-article");
  assert.equal(fields.title, "How To Article ✍🏻");
  assert.equal(fields.description, "A step-by-step guides on how to");
  assert.equal(fields.locale, "es");
});

test("parseHtml reads a tag's title and description", () => {
  const { fields } = parseHtml("tags", TAG_HTML, "https://respond.io/tag/whatsapp");
  assert.equal(fields.title, "WhatsApp");
  assert.equal(fields.description, "Articles tagged with this keyword.");
  assert.equal(fields.locale, "en");
});

test("parseHtml reads an author's name, bio and avatar", () => {
  const { fields, imageUrls } = parseHtml("authors", AUTHOR_HTML, "https://respond.io/author/roman-filgueira");
  assert.equal(fields.name, "Román Filgueira");
  assert.equal(fields.bio, "Román Filgueira, a University of Vigo graduate.");
  assert.equal(fields.avatar, "https://cdn.example.com/roman.svg");
  assert.equal(fields.locale, "en");
  assert.deepEqual(imageUrls, ["https://cdn.example.com/roman.svg"]);
});

test("htmlToMarkdown keeps headings, lists, tables, code and iframes", () => {
  const markdown = htmlToMarkdown(`
    <h2>Heading</h2>
    <p>Hello <strong>world</strong> and <a href="https://example.com">link</a>.</p>
    <ul><li>One</li><li>Two</li></ul>
    <table><thead><tr><th>A</th><th>B</th></tr></thead><tbody><tr><td>1</td><td>2</td></tr></tbody></table>
    <pre><code class="language-js">const a = 1;</code></pre>
    <iframe src="https://www.youtube.com/embed/abc"></iframe>
  `);

  assert.match(markdown, /^## Heading$/m);
  assert.match(markdown, /\*\*world\*\*/);
  assert.match(markdown, /^- One$/m);
  assert.match(markdown, /^\| A\s+\| B\s+\|$/m);
  assert.match(markdown, /^```js\nconst a = 1;\n```$/m);
  assert.match(markdown, /<iframe src="https:\/\/www.youtube.com\/embed\/abc"><\/iframe>/);
});

test("htmlToMarkdown drops whitespace-only lines inside lists", () => {
  const markdown = htmlToMarkdown("<ul><li><p>One</p></li><li><p>Two</p></li></ul>");
  assert.doesNotMatch(markdown, /^[ \t]+$/m);
  assert.match(markdown, /^- One$/m);
});

test("rewriteImages replaces src with a local path and drops srcset", () => {
  const html = '<p><img src="https://cdn.example.com/x.png?w=400" srcset="https://cdn.example.com/x.png?w=800 800w" alt="X"></p>';
  const out = rewriteImages(html, { "https://cdn.example.com/x.png": "../../images/abc-x.png" });
  assert.match(out, /src="\.\.\/\.\.\/images\/abc-x\.png"/);
  assert.doesNotMatch(out, /srcset/);
  assert.match(out, /alt="X"/);
});

test("frontmatter writes YAML that round-trips", () => {
  const out = frontmatter({
    title: 'A: "B"',
    pubDate: "2026-01-02",
    tags: ["x", "y"],
    description: "Line\nbreak",
  });
  assert.match(out, /^---\n/);
  const parsed = yaml.load(out.replace(/^---\n/, "").replace(/\n---\n?$/, ""));
  assert.deepEqual(parsed, {
    title: 'A: "B"',
    pubDate: "2026-01-02",
    tags: ["x", "y"],
    description: "Line\nbreak",
  });
});

test("imageAssetName dedupes by URL and keeps the extension", () => {
  const a = imageAssetName("https://cdn.example.com/a/My%20Cover.PNG?w=400");
  const b = imageAssetName("https://cdn.example.com/a/My%20Cover.PNG?w=1200");
  const c = imageAssetName("https://cdn.example.com/b/My%20Cover.PNG");
  assert.equal(a, b);
  assert.notEqual(a, c);
  assert.match(a, /-My-Cover\.png$/);
});

test("imageDownloadUrl asks for a resized original and leaves SVGs alone", () => {
  assert.equal(
    imageDownloadUrl("https://cdn.example.com/x.png?q=70&w=400", 1600),
    "https://cdn.example.com/x.png?w=1600&q=80",
  );
  assert.equal(imageDownloadUrl("https://cdn.example.com/x.png", 0), "https://cdn.example.com/x.png");
  assert.equal(imageDownloadUrl("https://cdn.example.com/x.svg?w=400", 1600), "https://cdn.example.com/x.svg");
});

test("validateParsed rejects a page that parsed to nothing", () => {
  assert.throws(
    () => validateParsed("posts", { fields: { title: "" }, bodyHtml: "" }),
    /no title/,
  );
  assert.throws(
    () => validateParsed("posts", { fields: { title: "A" }, bodyHtml: "  " }),
    /no body/,
  );
  assert.doesNotThrow(() =>
    validateParsed("posts", { fields: { title: "A" }, bodyHtml: "<p>Body</p>" }),
  );
});

test("createLimiter never runs more than its limit at once", async () => {
  let active = 0;
  let peak = 0;
  const limit = createLimiter(2);
  const results = await Promise.all(
    Array.from({ length: 6 }, (_, index) =>
      limit(async () => {
        active++;
        peak = Math.max(peak, active);
        await new Promise((resolve) => setTimeout(resolve, 5));
        active--;
        return index;
      }),
    ),
  );
  assert.deepEqual(results, [0, 1, 2, 3, 4, 5]);
  assert.equal(peak, 2);
});

test("dateOnly keeps the calendar date", () => {
  assert.equal(dateOnly("2026-11-20T23:30:00.000Z"), "2026-11-20");
  assert.equal(dateOnly("2026-11-20"), "2026-11-20");
  assert.equal(dateOnly(undefined), undefined);
});
