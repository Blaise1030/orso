import http from "node:http";
import type { AddressInfo } from "node:net";

import { api, pushPullHead } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

const PR = 3;

// A 1x1 PNG: the fixture's image.
const PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
  "base64",
);

/**
 * A deployed site with no orso bridge, as any framework's build serves it: relative CSS, a
 * root-relative image, a second page. `locked` answers 401 to everything, like a
 * password-protected preview.
 */
async function deployedSite({ locked = false }: { locked?: boolean } = {}) {
  const server = http.createServer((req, res) => {
    const path = new URL(req.url ?? "/", "http://x").pathname;
    const send = (status: number, type: string, body: string | Buffer) => {
      res.writeHead(status, { "Content-Type": type });
      res.end(body);
    };
    if (locked) return send(401, "text/html", "<!doctype html><html><head></head><body><h1>Password required</h1></body></html>");
    if (path === "/") {
      return send(
        200,
        "text/html",
        `<!doctype html><html><head><link rel="stylesheet" href="style.css"></head><body style="margin:0">
<h1>Fixture home</h1><img id="logo" src="/logo.png" width="40" height="40"><a id="next" href="page2.html">Next</a></body></html>`,
      );
    }
    if (path === "/style.css") return send(200, "text/css", "h1{color:rgb(29,78,216);font:700 48px sans-serif}");
    if (path === "/logo.png") return send(200, "image/png", PNG);
    if (path === "/page2.html") return send(200, "text/html", "<!doctype html><html><head></head><body><h1>Second page</h1></body></html>");
    send(404, "text/plain", "not found");
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address() as AddressInfo;
  return { url: `http://127.0.0.1:${port}/`, port, close: () => new Promise((r) => server.close(r)) };
}

/** Counts getDisplayMedia calls; answers with a painted canvas, so a fallback can still capture. */
async function countSharing(page: import("@playwright/test").Page) {
  await page.addInitScript(() => {
    (window as unknown as { __shared: number }).__shared = 0;
    navigator.mediaDevices.getDisplayMedia = async () => {
      (window as unknown as { __shared: number }).__shared++;
      const canvas = document.createElement("canvas");
      canvas.width = window.innerWidth;
      canvas.height = window.innerHeight;
      const ctx = canvas.getContext("2d")!;
      const paint = () => {
        ctx.fillStyle = "#2b6cb0";
        ctx.fillRect(0, 0, canvas.width, canvas.height);
        requestAnimationFrame(paint);
      };
      paint();
      return canvas.captureStream(30);
    };
  });
}
const shared = (page: import("@playwright/test").Page) =>
  page.evaluate(() => (window as unknown as { __shared: number }).__shared);

/** A labelled change whose head has a successful deployment at `deployUrl`, open on its Review page. */
async function openReview(
  page: import("@playwright/test").Page,
  orso: import("../../fixtures/daemon").orsoEnv,
  deployUrl: string,
) {
  const { origin, token, projectId, github } = orso;
  const sha = pushPullHead(orso, PR, "serve.mjs", "// Fix the hero copy\n");
  github.setPrStatus({ deployment: { environment_url: deployUrl } });
  github.addReviewPr({ number: PR, title: "Fix the hero copy", author: "bob", headSha: sha, body: "Tightens the hero copy." });
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/review/${PR}/files`);
  await expect(page.getByTestId("review-preview")).toBeVisible({ timeout: 60_000 });
}

async function pickArea(page: import("@playwright/test").Page) {
  await page.getByTestId("browser-frame-pick-change").click();
  const box = (await page.getByTestId("browser-frame-pick-overlay-change").boundingBox())!;
  await page.mouse.move(box.x + 10, box.y + 10);
  await page.mouse.down();
  await page.mouse.move(box.x + 300, box.y + 120, { steps: 5 });
  await page.mouse.up();
}

test("a pull request preview is framed through orso and screenshots itself without a screen-sharing prompt", async ({ page, orso }) => {
  const site = await deployedSite();
  try {
    await countSharing(page);
    await openReview(page, orso, site.url);
    const iframe = page.locator('iframe[data-testid="browser-frame-iframe-change"]');
    const frame = page.frameLocator('iframe[data-testid="browser-frame-iframe-change"]');

    // The frame is on a preview origin of its own host, not on the deployment or the daemon's host.
    await expect(frame.locator("h1")).toHaveText("Fixture home", { timeout: 30_000 });
    const framed = new URL((await iframe.getAttribute("src"))!);
    expect(framed.hostname).toMatch(/\.localhost$/);
    expect(framed.hostname).not.toBe(new URL(orso.origin).hostname);
    // So its script can't read another local app's cookies on the daemon's host (#425).
    await page.context().addCookies([{ name: "local_app", value: "secret", url: orso.origin }]);
    expect(await frame.locator("h1").evaluate(() => document.cookie)).not.toContain("local_app");
    expect(framed.port).not.toBe(String(site.port));
    expect(framed.port).not.toBe(new URL(orso.origin).port);
    // ...and it is the remote preview origin the daemon opened for this deployment.
    const route = await (await api(orso.origin, orso.token, "GET", `/api/projects/${orso.projectId}/reviews/${PR}/preview`)).json();
    expect(route.deployUrl).toBe(site.url);
    expect(framed.origin).toBe(new URL(route.url).origin);
    // Its relative CSS and root-relative image came through the same origin.
    await expect(frame.locator("h1")).toHaveCSS("color", "rgb(29, 78, 216)");
    await expect(frame.locator("#logo")).toHaveJSProperty("naturalWidth", 1);
    // A second page loads there too.
    await frame.locator("#next").click();
    await expect(frame.locator("h1")).toHaveText("Second page");
    await frame.locator("body").evaluate(() => history.back());
    await expect(frame.locator("h1")).toHaveText("Fixture home");

    await pickArea(page);
    await expect(page.getByTestId("shot-note")).toHaveAttribute("data-source", "preview", { timeout: 15_000 });
    await expect(page.getByTestId("shot-note-image")).toBeVisible();
    await page.getByTestId("shot-note-input").fill("Headline colour");
    await page.getByTestId("shot-note-add").click();
    await expect(page.getByTestId("shot-queue-open")).toHaveText("Queued (1)");
    expect(await shared(page)).toBe(0);
  } finally {
    await site.close();
  }
});

test("a password-protected preview shows the deployment's answer and screenshots fall back to sharing the tab", async ({ page, orso }) => {
  const site = await deployedSite({ locked: true });
  try {
    await countSharing(page);
    await openReview(page, orso, site.url);
    await expect(page.frameLocator('iframe[data-testid="browser-frame-iframe-change"]').locator("h1")).toHaveText(
      "Password required",
      { timeout: 30_000 },
    );

    await pickArea(page);
    await expect(page.getByTestId("shot-note")).toHaveAttribute("data-source", "tab", { timeout: 15_000 });
    expect(await shared(page)).toBeGreaterThan(0);
  } finally {
    await site.close();
  }
});
