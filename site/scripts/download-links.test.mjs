// F1.2: the download button links the DMG the release publishes for each Mac chip.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const read = (path) => readFileSync(resolve(root, path), "utf8");
const latest = "https://github.com/Blaise1030/orso/releases/latest/download";

test("the download button links the Go app's DMG for each Mac chip", () => {
  // The button links the first download; the menu (rendered on open) lists every one from site.ts.
  assert.ok(read("dist/index.html").includes(`${latest}/orso-aarch64-apple-darwin.dmg`), "Apple silicon DMG on the built page"); // npm test builds first
  const targets = [...read("src/site.ts").matchAll(/target: "([^"]+)", ext: "dmg"/g)].map((m) => m[1]);
  assert.deepEqual(targets, ["aarch64-apple-darwin", "x86_64-apple-darwin"], "one DMG per chip, Apple silicon first");
  assert.match(read("src/components/vue/DownloadButton.vue"), /\/releases\/latest\/download\/orso-\$\{d\.target\}\.\$\{d\.ext\}/);
  // desktop-release.yml publishes those names from the Go app (wails/), and nothing from Tauri.
  const dmg = read("../.github/scripts/release-dmg.sh");
  assert.match(dmg, /wails\/scripts\/bundle\.sh/);
  assert.match(dmg, /cp "\$name" "orso-\$t\.dmg"/);
  assert.match(read("../.github/workflows/desktop-release.yml"), /release-dmg\.sh/);
  assert.doesNotMatch(read("../.github/workflows/desktop-release.yml"), /tauri|orso-go-/i);
});

test("the hero, header and closing CTA downloads are one dropdown trigger with a chevron at the end", () => {
  assert.match(read("src/components/sections/Hero.astro"), /<DownloadButton[^>]*\bdropdown\b/);
  assert.match(read("src/layouts/Base.astro"), /<DownloadButton[^>]*\bdropdown\b/);
  assert.match(read("src/components/Footer.astro"), /<DownloadButton[^>]*\bdropdown\b/);
  const button = read("src/components/vue/DownloadButton.vue");
  assert.match(button, /v-if="dropdown"/);
  assert.match(button, /trailing-icon="i-hugeicons-arrow-down-01"/);
});

test("every download button says Download Orso, without a platform name", () => {
  for (const locale of ["en", "zh", "ms"]) {
    const download = JSON.parse(read(`src/i18n/messages/${locale}.json`)).download;
    assert.equal(download.button, download.short, `${locale} download button matches the short label`);
    assert.equal(download.button, download.float, `${locale} download button matches the floating label`);
    assert.match(download.button, /Orso/);
    assert.doesNotMatch(download.button, /macOS|\{platform\}/i, `${locale} download button names no platform`);
  }
  assert.equal(JSON.parse(read("src/i18n/messages/en.json")).download.button, "Download Orso");
  assert.doesNotMatch(read("src/components/vue/DownloadButton.vue"), /labels\.button\.replace\("\{platform\}"/);
});
