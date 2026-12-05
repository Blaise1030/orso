// Home landing page layout and shots.
import assert from "node:assert/strict";
import { test } from "node:test";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const read = (path) => readFileSync(resolve(root, path), "utf8");
const built = () => read("dist/index.html"); // npm test builds first
const messages = () => JSON.parse(read("src/i18n/messages/en.json"));

/** The ids landingShots.ts lists, read from its LANDING_SHOTS array. */
const landingIds = () => [...read("src/lib/landingShots.ts").match(/LANDING_SHOTS = \[([\s\S]*?)\]/)[1].matchAll(/"([a-z-]+)"/g)].map((m) => m[1]);

test("every landing shot exists in light and dark", () => {
  const ids = landingIds();
  assert.ok(ids.length >= 8, "landingShots.ts lists the landing captures");
  for (const id of ids) {
    for (const scheme of ["light", "dark"]) {
      assert.ok(existsSync(resolve(root, `src/assets/app/${id}-${scheme}.png`)), `${id}-${scheme}.png`);
    }
  }
});

test("app captures and clips are all in use", () => {
  const ids = new Set(landingIds());
  const stem = (file) => file.replace(/-(light|dark)\.(png|webm)$/, "");
  const stray = [
    ...readdirSync(resolve(root, "src/assets/app")).filter((f) => f.endsWith(".png")),
    ...readdirSync(resolve(root, "public/app")).filter((f) => f.endsWith(".webm")),
  ].filter((f) => !ids.has(stem(f)));
  assert.deepEqual(stray, [], "delete captures nothing on the page uses");
  for (const f of readdirSync(resolve(root, "public/app")).filter((f) => f.endsWith(".webm"))) {
    const twin = f.includes("-light.") ? f.replace("-light.", "-dark.") : f.replace("-dark.", "-light.");
    assert.ok(existsSync(resolve(root, "public/app", twin)), `${f} has its other scheme`);
  }
});

test("hero keeps the headline and speaks to the developer", () => {
  const hero = messages().home.hero;
  assert.equal(hero.headline, "Your repository is already a CMS.");
  assert.equal(hero.body, "Orso is a Mac app that lets your content team edit the site in your repo, with forms, a live preview and their own AI agent. Every edit is a pull request you review. Nothing goes live until someone clicks Publish.");
  assert.equal(hero.note, "Free, open-source Mac app. Content stays in your repo.");
  assert.match(read("src/components/sections/Hero.astro"), /landingShot\("hero-workspace"\)/);
  assert.match(read("src/components/sections/Hero.astro"), /#how-it-works/);
});

test("task story has four ordered steps with real shots", () => {
  const story = messages().home.taskStory;
  assert.equal(story.title, "From request to live page, using the proven workflow developers rely on.");
  assert.deepEqual(Object.values(story.steps).map((s) => s.title), ["Start a task", "Edit, or ask the agent", "You review it", "Publish"]);
  const src = read("src/components/sections/TaskStory.astro");
  // Each step is its own block: intro, full-width visual, then two points side by side.
  assert.match(src, /<article\b/);
  assert.match(src, /md:grid-cols-2/);
  for (const id of ["task-new", "task-edit", "review-inbox", "review-conversation", "review-changes", "task-publish", "task-merged"]) {
    assert.match(src, new RegExp(`"${id}"`), `${id} is shown`);
  }
  // Steps 1 and 2 play a clip of the action; 3 and 4 step through it as slides.
  assert.match(src, /ShotSlideshow/);
  const html = built();
  for (const clip of ["task-new", "task-edit"]) assert.match(html, new RegExp(`/app/${clip}-light\\.webm`));
});

test("every slide and clip has its own alt text", () => {
  const steps = messages().home.taskStory.steps;
  for (const key of ["review", "publish"]) {
    const slides = Object.values(steps[key].slides);
    assert.ok(slides.length >= 2, `${key} has slides`);
    for (const slide of slides) {
      assert.ok(slide.alt.length > 20, `${key} slide alt`);
      assert.ok(slide.caption.length > 10, `${key} slide caption`);
    }
  }
  for (const key of ["start", "edit"]) assert.ok(steps[key].shotAlt.length > 20, `${key} alt`);
});

test("how-it-works anchor appears exactly once on the built page", () => {
  assert.equal(built().match(/id="how-it-works"/g)?.length, 1);
});

test("repo-as-CMS section makes the agent argument", () => {
  const s = messages().home.repoCms;
  assert.equal(s.title, "GitHub is the CMS. Agents are the editors.");
  assert.deepEqual(Object.values(s.points).map((p) => p.title), ["Agents already speak Git.", "Every edit is a diff.", "More agents, more opportunity."]);
  assert.match(read("src/components/sections/RepoCms.astro"), /landingShot\("repo-diff"\)/);
  assert.match(built(), /GitHub is the CMS\. Agents are the editors\./);
});

test("keep grid lists six things the developer keeps", () => {
  const k = messages().home.keep;
  assert.equal(k.title, "What you keep");
  assert.deepEqual(Object.values(k.items).map((i) => i.title), ["Your repo.", "Your deploy.", "Your rules.", "Your agent plan.", "Nothing to host.", "Nothing to undo."]);
  assert.match(read("src/components/sections/Keep.astro"), /grid-cols-1[^"]*sm:grid-cols-2[^"]*lg:grid-cols-3/);
});

test("setup shows three steps, download button and requirements", () => {
  const s = messages().home.setup;
  assert.equal(s.title, "Set it up in an afternoon");
  assert.deepEqual(Object.values(s.steps).map((x) => x.title), ["Download the Mac app.", "Open your repo.", "Run the setup skill."]);
  assert.equal(s.requirements, "macOS 11 or later · Astro 7 · a GitHub repo");
  const src = read("src/components/sections/Setup.astro");
  assert.match(src, /DownloadButton/);
  assert.match(src, /\/help\/is-my-site-compatible\//);
});

test("FAQ keeps the developer questions and JSON-LD matches", () => {
  assert.deepEqual(Object.keys(messages().home.faq.items), ["sites", "live", "break", "agent", "requirements", "free", "stop"]);
  const ld = [...built().matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)].map((m) => JSON.parse(m[1])).find((j) => j["@type"] === "FAQPage");
  assert.equal(ld.mainEntity.length, 7);
});

test("closing CTA hands the site to the content team", () => {
  assert.equal(messages().home.cta.title, "Give your content team the site. Keep the pull requests.");
});

test("landing renders the sections in the agreed order", () => {
  const home = read("src/pages/[...locale]/index.astro");
  const order = ["<Hero", "<Logos", "<TaskStory", "<RepoCms", "<Keep", "<Setup", "<Faq"].map((tag) => home.indexOf(tag));
  assert.ok(order.every((i) => i >= 0), "every section rendered");
  assert.deepEqual([...order].sort((a, b) => a - b), order);
  assert.match(home, /max-w-6xl/);
  assert.ok(!home.includes("<Bands"));
});

test("old sections and mocks are gone, with their copy", () => {
  for (const f of ["sections/HowItWorks.astro", "sections/Bands.astro", "vue/BentoHeroEditor.vue", "vue/GitDiffMock.vue", "vue/OpsCarousel.vue"]) assert.ok(!existsSync(resolve(root, `src/components/${f}`)), f);
  const home = messages().home;
  for (const k of ["howItWorks", "bands"]) assert.equal(home[k], undefined, k);
});

test("setup help link points at the compatibility article when it exists", () => {
  assert.ok(existsSync(resolve(root, "src/content/helpDocs/en/is-my-site-compatible.md")));
  assert.match(built(), /href="\/help\/is-my-site-compatible\/"/);
  assert.match(read("src/components/sections/Setup.astro"), /loadHelp/);
});

test("landing copy shows no literal backticks outside scripts and code", () => {
  const visible = built().replace(/<script[\s\S]*?<\/script>/g, "").replace(/<code[\s\S]*?<\/code>/g, "").replace(/<style[\s\S]*?<\/style>/g, "");
  assert.ok(!visible.includes("`"), "no backtick in rendered landing HTML");
});
