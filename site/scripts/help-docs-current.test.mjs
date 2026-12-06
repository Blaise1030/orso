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

// Labels the app removed or renamed: the button is "Sync with live site", the entry
// preview toggle replaced "Open preview", and GitHub is connected, not signed in to, in-app.
const removed = [/\*\*Get latest\*\*/, /\*\*Open preview\*\*/, /\*\*Sign in with GitHub\*\*/];

test("help articles don't name removed app labels", () => {
  for (const { file, text } of help) {
    for (const pattern of removed) assert.doesNotMatch(text, pattern, `${file} uses ${pattern}`);
  }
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
  for (const claim of [/Sign in with GitHub, pick the repo/, /roll back in one click/, /OpenCode runs free models and needs no account/]) {
    assert.doesNotMatch(messages, claim, `en.json still says ${claim}`);
  }
});
