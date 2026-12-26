// Phone visitors can't install the Mac app, so the download button becomes "Send the link to your computer".
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { mailtoLink, sendLink } from "../src/lib/sendLink.ts";

const url = "https://projectorso.cc/";

test("opens the share sheet with the link when the browser has one", async () => {
  const shared = [];
  const result = await sendLink(url, "Orso", "Open on your Mac", { share: async (data) => void shared.push(data) });
  assert.equal(result, "shared");
  assert.deepEqual(shared, [{ title: "Orso", text: "Open on your Mac", url }]);
});

test("does nothing more when the visitor closes the share sheet", async () => {
  const copied = [];
  const result = await sendLink(url, "Orso", "", {
    share: async () => { throw Object.assign(new Error("closed"), { name: "AbortError" }); },
    clipboard: { writeText: async (text) => void copied.push(text) },
  });
  assert.equal(result, "cancelled");
  assert.deepEqual(copied, []);
});

test("copies the link when sharing is missing or fails", async () => {
  const copied = [];
  const clipboard = { writeText: async (text) => void copied.push(text) };
  assert.equal(await sendLink(url, "Orso", "", { clipboard }), "copied");
  const broken = async () => { throw Object.assign(new Error("denied"), { name: "NotAllowedError" }); };
  assert.equal(await sendLink(url, "Orso", "", { share: broken, clipboard }), "copied");
  assert.deepEqual(copied, [url, url]);
});

test("reports failure when it can neither share nor copy, so the button can open an email draft", async () => {
  assert.equal(await sendLink(url, "Orso", "", {}), "failed");
  const denied = { writeText: async () => { throw new Error("denied"); } };
  assert.equal(await sendLink(url, "Orso", "", { clipboard: denied }), "failed");
  assert.equal(mailtoLink(url, "Orso for Mac"), "mailto:?subject=Orso%20for%20Mac&body=https%3A%2F%2Fprojectorso.cc%2F");
});

test("touch-screen visitors see the send-link button instead of the download", () => {
  const button = readFileSync(resolve(import.meta.dirname, "..", "src/components/vue/DownloadButton.vue"), "utf8");
  // The download control hides on a touch-first device; the send-link button shows only there.
  assert.match(button, /pointer-coarse:hidden/);
  assert.match(button, /<UFieldGroup v-else class="[^"]*\bpointer-coarse:hidden\b/);
  const send = button.match(/<UButton[^>]*data-send-link[^>]*>/)?.[0] ?? "";
  assert.match(send, /class="[^"]*\bhidden\b[^"]*\bpointer-coarse:inline-flex\b/);
});
