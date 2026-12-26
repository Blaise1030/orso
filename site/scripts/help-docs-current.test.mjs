import assert from "node:assert/strict";
import { test } from "node:test";
import { readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";

// Help articles and landing copy must name the app as it is today (#208).
const root = resolve(import.meta.dirname, "..");
const helpDir = join(root, "src/content/helpDocs/en");
const help = readdirSync(helpDir)
  .filter((f) => f.endsWith(".md"))
  .map((f) => ({ file: f, text: readFileSync(join(helpDir, f), "utf8") }));
const messages = readFileSync(join(root, "src/i18n/messages/en.json"), "utf8");
const siteConfig = readFileSync(join(root, "src/site.ts"), "utf8");

// Labels the app removed or renamed: the button is "Sync with live site", and the entry
// preview toggle replaced "Open preview".
// Sites need no orso code and no Astro: the preview and Content tab run from orso.yml alone (#417).
const removed = [
  /\bGet latest\b/i,
  /\bOpen preview\b/i,
  /\borso\(/, // "add orso() to astro.config", "orso({ collections })"
  /\borsoGlob\b/, // "load collections with orsoGlob"
  /integrations\/orso\b/, // "copy the integration into integrations/orso/"
  /\b(needs?|requires?|only works with|must use)\b[^.\n]{0,20}\bAstro\b/i, // "Content editing needs Astro", "needs an Astro site"
];

test("help articles don't name removed app labels", () => {
  for (const { file, text } of help) {
    for (const pattern of removed) assert.doesNotMatch(text, pattern, `${file} uses ${pattern}`);
  }
});

test("every help screenshot exists, has alt text and is used", () => {
  const assets = join(root, "src/assets/helpDocs");
  const shots = new Set(readdirSync(assets, { recursive: true }).filter((f) => f.endsWith(".webp")));
  const used = new Set();
  for (const { file, text } of help) {
    for (const [, alt, src] of text.matchAll(/!\[([^\]]*)\]\((?:\.\.\/){3}assets\/helpDocs\/([^)]+)\)/g)) {
      assert.ok(alt.trim(), `${file}: ${src} has no alt text`);
      assert.ok(shots.has(src), `${file}: ${src} is missing`);
      used.add(src);
    }
  }
  assert.deepEqual([...shots].filter((f) => !used.has(f)), [], "screenshots no article shows");
});

test("help, landing copy and site links use the Blaise1030/orso repo", () => {
  for (const { file, text } of help) assert.doesNotMatch(text, /Blaise1030\/cms\b/i, file);
  assert.doesNotMatch(siteConfig, /Blaise1030\/cms\b/i, "src/site.ts");
  assert.doesNotMatch(messages, /Blaise1030\/cms\b/i, "en.json");
});

test("landing copy says writers can use their existing Claude Code subscription", () => {
  assert.match(messages, /existing Claude Code subscription/, "en.json never says to use an existing Claude Code subscription");
});

test("landing copy makes no claims the app contradicts", () => {
  for (const claim of [/Sign in with GitHub, pick the repo/, /roll back in one click/]) {
    assert.doesNotMatch(messages, claim, `en.json still says ${claim}`);
  }
});

const front = (text, key) => text.match(new RegExp(`^${key}:\\s*(.+)$`, "m"))?.[1].trim();

test("help links point at articles that exist", () => {
  const ids = new Set(help.map(({ file }) => file.replace(/\.md$/, "")));
  for (const { file, text } of help) {
    for (const [, id] of text.matchAll(/\(\/help\/([a-z0-9-]+)\/[^)]*\)/g)) {
      if (id === "category") continue;
      assert.ok(ids.has(id), `${file} links to /help/${id}/, which has no article`);
    }
  }
});

test("no two help articles share an order within a category", () => {
  const seen = new Map();
  for (const { file, text } of help) {
    const key = `${front(text, "category")}#${front(text, "order")}`;
    assert.ok(!seen.has(key), `${file} and ${seen.get(key)} share ${key}`);
    seen.set(key, file);
  }
});

// orso downloads its own git on macOS at first start (#291), so no article may
// send Mac users to install git themselves (#323). Each pattern catches a wording like:
const installGit = [
  /xcode-select/i, // "run xcode-select --install"
  /Command Line Tools/i, // "install Apple's Command Line Tools"
  /\binstall(s|ed|ing)?\s+(the\s+)?Git\b(?!Hub)/i, // "Install Git", "installs the Git tools"
  /\bbrew install git\b/i, // "brew install git"
  /\bGit(,| and) the GitHub CLI\b/i, // "You need Git and the GitHub CLI. Install them…"
  /\b(Get|Set up|Download) Git\b(?!Hub)/i, // a step titled "Get Git"
];

test("help articles don't tell Mac users to install git themselves", () => {
  assert.ok(help.length > 0, `no help articles found in ${helpDir}`);
  for (const { file, text } of help) {
    for (const pattern of installGit) assert.doesNotMatch(text, pattern, `${file} still says ${pattern}`);
  }
});

test("Connect GitHub's setup steps say orso downloads git itself", () => {
  const article = help.find(({ file }) => file === "sign-in-with-github.md");
  assert.ok(article, "sign-in-with-github.md is missing");
  const steps = article.text.match(/^## Connect GitHub\n([\s\S]*?)(?=^## |(?![\s\S]))/m)?.[1];
  assert.ok(steps, "sign-in-with-github.md has no Connect GitHub section");
  assert.match(steps, /orso downloads its own Git/, "the Connect GitHub steps don't say orso downloads git itself");
  for (const [, step] of steps.matchAll(/^\s*(?:-|\d+\.)\s+\*\*([^*]+)\*\*/gm)) {
    assert.doesNotMatch(step, /\bGit\b(?!Hub)/, `a Connect GitHub step is about Git: "${step}"`);
  }
});

test("setup-orso tells the agent to write orso.yml content and never to add orso code", () => {
  const skill = readFileSync(join(root, "../skills/setup-orso/SKILL.md"), "utf8");
  assert.match(skill, /\b(write|add)\b[^\n]*`content`/i, "the skill never tells the agent to write content");
  assert.match(skill, /orso\.yml/, "the skill never mentions orso.yml");
  assert.match(skill, /`dev`[^\n]*only when[^\n]*default/i, "the skill doesn't say to set dev only when the defaults don't fit");
  assert.match(skill, /\b(never|don't|do not)\b[^.\n]*\badd\b[^.\n]*orso\(\)[^.\n]*orsoGlob[^.\n]*integrations\/orso/i, "the skill never says not to add orso(), orsoGlob or integrations/orso/");
  // Every other mention must be the prohibition itself, not an instruction to add them.
  for (const line of skill.split("\n").filter((l) => /orso\(|orsoGlob|integrations\/orso/.test(l))) {
    assert.match(line, /\b(never|don't|do not)\b[^.]*\b(add|use)\b/i, `an instruction to add orso code: "${line}"`);
  }
});
