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
