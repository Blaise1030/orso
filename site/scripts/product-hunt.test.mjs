// The footer shows the Product Hunt featured badge under the tagline.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const read = (path) => readFileSync(resolve(root, path), "utf8");

test("the footer links the Product Hunt badge, with a dark image for dark mode", () => {
  const footer = read("src/components/Footer.astro");
  assert.match(footer, /site\.productHunt\.href/);
  assert.match(footer, /site\.productHunt\.badge\.light/);
  assert.match(footer, /site\.productHunt\.badge\.dark/);
  assert.match(footer, /prefers-color-scheme: dark/);
  assert.match(footer, /footer\.productHunt/);
  const site = read("src/site.ts");
  assert.match(site, /producthunt\.com\/products\/orso-2/);
  assert.match(site, /post_id=1383342&theme=light/);
  assert.match(site, /post_id=1383342&theme=dark/);
  assert.equal(JSON.parse(read("src/i18n/messages/en.json")).footer.productHunt, "Orso on Product Hunt");
});
