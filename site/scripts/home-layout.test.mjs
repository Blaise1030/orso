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
  assert.equal(hero.headline, "Your GitHub repository is already an AI-native CMS.");
  assert.match(hero.body, /visually.*review.*pull request/i);
  assert.match(hero.note, /open source.*GitHub/i);
  const source = read("src/components/sections/Hero.astro");
  assert.match(source, /key: "preview", id: "studio-preview"/);
  assert.match(source, /path\("\/try\/"\)/);
});

test("hero painting offers smaller copies and loads the large paint first", () => {
  assert.match(read("src/components/sections/Hero.astro"), /paintingSrcSet\("daybreak"\)/);
  assert.match(read("src/components/vue/HeroLandscape.vue"), /hero-peaks-soft[\s\S]*fetchpriority="high"/);
  assert.match(read("src/lib/paintings.ts"), /daybreak: \[640, 960, 1280, 1920\]/);
  for (const width of [640, 960, 1280]) {
    assert.ok(existsSync(resolve(root, `public/paintings/alpine-daybreak-${width}.webp`)), `alpine-daybreak-${width}.webp`);
  }
});

test("task story has four ordered steps with real shots", () => {
  const story = messages().home.taskStory;
  assert.equal(story.title, "How a post goes live");
  assert.deepEqual(Object.values(story.steps).map((s) => s.title), ["Start a task", "Write the post", "Review the changes", "Publish"]);
  const src = read("src/components/sections/TaskStory.astro");
  assert.match(src, /Walkthrough/);
  for (const id of ["task-new", "task-edit", "review-inbox", "review-conversation", "review-changes", "task-publish", "task-merged"]) {
    assert.match(src, new RegExp(`"${id}"`), `${id} is shown`);
  }
  const html = built();
  for (const clip of ["task-new", "task-edit"]) assert.match(html, new RegExp(`/app/${clip}-light\\.webm`));
  assert.match(html, /Watch the tour/);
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

test("setup shows two starting paths, copyable commands and a download", () => {
  const s = messages().home.setup;
  assert.equal(s.title, "Set up Orso");
  assert.equal(s.existing, "Existing site");
  assert.equal(s.newSite, "New site");
  assert.match(s.command, /npx skills add Blaise1030\/orso --skill setup-orso/);
  const src = read("src/components/sections/Setup.astro");
  assert.match(src, /SetupPaths/);
  assert.match(src, /id="toledo"/);
  assert.match(src, /\/help\/is-my-site-compatible\//);
  assert.match(read("src/components/vue/SetupPaths.vue"), /DownloadButton/);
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
  assert.match(read("src/components/sections/Hero.astro"), /max-w-page/);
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
