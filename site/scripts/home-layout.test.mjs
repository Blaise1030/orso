// Home landing page layout and shots.
import assert from "node:assert/strict";
import { test } from "node:test";
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const read = (path) => readFileSync(resolve(root, path), "utf8");
const built = () => read("dist/index.html"); // npm test builds first
const messages = () => JSON.parse(read("src/i18n/messages/en.json"));

test("landing shots fall back to stand-ins until both real files exist", () => {
  const src = read("src/lib/landingShots.ts");
  for (const [id, standIn] of Object.entries({ "hero-workspace": "hero-content", "task-new": "how-drafts", "task-edit": "how-agent", "task-review": "how-review", "task-publish": "hero-publish", "changes-diff": "hero-history" })) {
    assert.match(src, new RegExp(`"${id}":\\s*"${standIn}"`));
    assert.ok(existsSync(resolve(root, `src/assets/app/${standIn}-light.png`)));
    assert.ok(existsSync(resolve(root, `src/assets/app/${standIn}-dark.png`)));
  }
  assert.match(src, /hasAppShot\(id\)/);
});

test("hasAppShot needs both light and dark", () => {
  assert.match(read("src/lib/appShots.ts"), /export function hasAppShot\(id: string\): boolean/);
  assert.match(read("src/lib/appShots.ts"), /-light\.png[\s\S]*-dark\.png|-dark\.png[\s\S]*-light\.png/);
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
  assert.equal(story.title, "From request to live page, without you writing a line.");
  assert.deepEqual(Object.values(story.steps).map((s) => s.title), ["Start a task", "Edit, or ask the agent", "You review it", "Publish"]);
  const src = read("src/components/sections/TaskStory.astro");
  assert.match(src, /<ol\b/);
  assert.match(src, /md:grid-cols-2/);
  for (const id of ["task-new", "task-edit", "task-review", "task-publish"]) assert.match(src, new RegExp(`landingShot\\("${id}"\\)`));
});

test("how-it-works anchor appears exactly once on the built page", () => {
  assert.equal(built().match(/id="how-it-works"/g)?.length, 1);
});

test("repo-as-CMS section makes the agent argument", () => {
  const s = messages().home.repoCms;
  assert.equal(s.title, "GitHub is the CMS. Agents are the editors.");
  assert.deepEqual(Object.values(s.points).map((p) => p.title), ["Agents already speak Git.", "Every edit is a diff.", "More agents, more opportunity."]);
  assert.match(read("src/components/sections/RepoCms.astro"), /landingShot\("changes-diff"\)/);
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
  const order = ["<Hero", "<TaskStory", "<Logos", "<RepoCms", "<Keep", "<Setup", "<Faq"].map((tag) => home.indexOf(tag));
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
