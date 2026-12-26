// The floating Ask AI bar opens each assistant with the visitor's question and the live pages.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { askAiHref, askAiPrompt, askAiProviders } from "../src/lib/askAi.ts";

const root = resolve(import.meta.dirname, "..");
const read = (path) => readFileSync(resolve(root, path), "utf8");

test("the Ask AI prompt uses the typed question, or What is Orso, plus the live pages", () => {
  const page = "https://projectorso.cc/";
  const sources = "https://projectorso.cc/llms.txt";
  assert.equal(
    askAiPrompt("", "What is Orso?", page, sources),
    "What is Orso?\n\nRead https://projectorso.cc/ and https://projectorso.cc/llms.txt, and answer from those pages.",
  );
  assert.match(askAiPrompt("  Does it need a server?  ", "What is Orso?", page, sources), /^Does it need a server\?/);
});

test("each assistant link carries the encoded prompt", () => {
  const href = askAiHref(askAiProviders[0], "", "What is Orso?", "https://projectorso.cc/", "https://projectorso.cc/llms.txt");
  assert.match(href, /^https:\/\/chatgpt\.com\/\?q=/);
  assert.match(decodeURIComponent(href), /What is Orso\?/);
  assert.deepEqual(
    askAiProviders.map((provider) => provider.id),
    ["chatgpt", "claude", "perplexity", "grok", "mistral"],
  );
});

test("the bar is on every page with a header, and stays off the demo", () => {
  assert.match(read("src/layouts/Base.astro"), /<AskAi[\s\S]*client:load/);
  assert.match(read("src/layouts/Base.astro"), /\{header && \(/);
  const bar = read("src/components/vue/AskAi.vue");
  for (const icon of ["i-simple-icons-openai", "i-simple-icons-claude", "i-simple-icons-perplexity", "i-simple-icons-mistralai"]) {
    assert.match(bar, new RegExp(`name="${icon}"`), `${icon} is a literal so Nuxt UI bundles it`);
  }
  assert.match(bar, /\/logos\/grok-mark-on-dark\.svg/);
  assert.doesNotMatch(bar, /i-hugeicons-grok/);
  assert.match(read("src/pages/[...locale]/try.astro"), /header=\{false\}/);
  assert.equal(JSON.parse(read("src/i18n/messages/en.json")).site.askAi.placeholder, "Ask your AI what Orso is");
  assert.doesNotMatch(read("src/layouts/Base.astro"), /ScrollDownload/);
  assert.doesNotMatch(bar, /bg-claude/);
  assert.match(bar, /sm:w-52/);
  assert.match(bar, /size-8/);
});
