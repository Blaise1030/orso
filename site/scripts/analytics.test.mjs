// PostHog, including feature-flag requests, stays off astro dev and other local previews.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const analytics = readFileSync(resolve(root, "src/lib/analytics.ts"), "utf8");

test("analytics does not load PostHog until the live site starts it", () => {
  assert.doesNotMatch(analytics, /^import posthog from "posthog-js"/m);
  assert.match(analytics, /import\("posthog-js"\)/);
  assert.match(analytics, /import\.meta\.env\.DEV/);
  assert.match(analytics, /location\.hostname === new URL\(site\.url\)\.hostname/);
});

test("analytics sends events through the proxy on our own domain", () => {
  assert.match(analytics, /api_host: "https:\/\/hello\.projectorso\.cc"/);
  assert.match(analytics, /ui_host: "https:\/\/us\.posthog\.com"/);
});
