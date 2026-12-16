// The Go Mac app's update check links the new release's DMG for this Mac's chip (issue #362,
// spec F2). The page loads through the Go app's own shell handler (wails/daemon.go, the app run
// `--headless`: no window), so the script it injects is the one that ships. GitHub's releases feed
// is stubbed with a newer version.
import { execFileSync, spawn, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { expect, test } from "@playwright/test";

import { repoRoot } from "../../fixtures/daemon";

// The Go Mac app is macOS only (Cocoa); a Linux run has no such app to test.
test.skip(process.platform !== "darwin", "the Go Mac app builds only on macOS");

let tmp: string;
let app: ChildProcess | undefined;
let readyUrl: string;

test.beforeAll(async () => {
  tmp = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), "orso-go-app-"));
  const bin = path.join(tmp, "orso-app");
  // The app embeds web/dist (built by the e2e gate) through a copy that `go generate` refreshes.
  const wails = path.join(repoRoot(), "wails");
  execFileSync("go", ["generate", "./static"], { cwd: wails, stdio: "inherit" });
  // A release version: an unset one ("dev") is never older than the feed's, so no prompt shows.
  const ldflags = "-X github.com/Blaise1030/orso/wails/platform.Version=1.0.0";
  execFileSync("go", ["build", "-ldflags", ldflags, "-o", bin, "."], { cwd: wails, stdio: "inherit" });
  fs.mkdirSync(path.join(tmp, "projects"));
  app = spawn(bin, ["--headless", "--addr", "127.0.0.1:0", "--projects-dir", path.join(tmp, "projects")], {
    // No managed-git download from the internet: this spec needs no git.
    env: { ...process.env, HOME: tmp, ORSO_RUNTIME_BASE: "http://127.0.0.1:9" },
    stdio: ["ignore", "pipe", "inherit"],
  });
  readyUrl = await new Promise<string>((resolve, reject) => {
    let out = "";
    app!.stdout!.on("data", (chunk: Buffer) => {
      out += chunk.toString();
      const m = /orso ready: (\S+)/.exec(out);
      if (m) resolve(m[1]);
    });
    app!.on("exit", (code) => reject(new Error(`the app exited (${code}) before it was ready:\n${out}`)));
  });
});

test.afterAll(async () => {
  if (app && app.exitCode === null) {
    const exited = new Promise((done) => app!.once("exit", done));
    app.kill("SIGTERM");
    await exited;
  }
  if (tmp) fs.rmSync(tmp, { recursive: true, force: true });
});

test("the update prompt links the DMG for this Mac's chip", async ({ page }) => {
  // Judged by the hardware, as the app is: 1 on Apple silicon, missing on an Intel Mac.
  let arm64 = false;
  try {
    arm64 = execFileSync("/usr/sbin/sysctl", ["-n", "hw.optional.arm64"], { encoding: "utf8" }).trim() === "1";
  } catch {}
  const chip = arm64 ? "aarch64" : "x86_64";

  await page.route("https://api.github.com/repos/Blaise1030/orso/releases/latest", (route) =>
    route.fulfill({ json: { tag_name: "v99.0.0" } }),
  );
  await page.context().route("https://github.com/**", (route) => route.fulfill({ body: "dmg" }));
  // The first-run setup screen would cover the app, and the notice with it.
  await page.addInitScript(() => localStorage.setItem("cms:setup-dismissed", "1"));

  // What the Mac app's window opens: /desktop?t=<token>, which marks the shell.
  const { origin, searchParams } = new URL(readyUrl);
  await page.goto(`${origin}/desktop?t=${searchParams.get("t")}`);

  await expect(page.locator("html")).toHaveAttribute("data-desktop-arch", chip);
  await expect(page.getByTestId("update-notice")).toContainText("orso v99.0.0");
  const popup = page.waitForEvent("popup");
  await page.getByTestId("update-download").click();
  expect((await popup).url()).toBe(
    `https://github.com/Blaise1030/orso/releases/latest/download/orso-${chip}-apple-darwin.dmg`,
  );
});
