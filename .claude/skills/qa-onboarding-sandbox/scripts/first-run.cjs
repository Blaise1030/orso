// Walks the first-run screens of the sandboxed daemon and saves a screenshot of each, printing the
// page text so findings can quote it. Run after `sandbox.sh start`:
//   node first-run.cjs [outDir]          (SB and PORT as in sandbox.sh)
// It never clicks "Run in Terminal" on the Projects screen: that opens the REAL macOS Terminal on
// the host, outside the sandbox. The wizard's own "Run" buttons use a built-in terminal and are safe.
const path = require("node:path");
const fs = require("node:fs");
const { createRequire } = require("node:module");
const repo = path.resolve(__dirname, "../../../..");
const { chromium } = createRequire(path.join(repo, "e2e/package.json"))("@playwright/test");
const SB = process.env.SB || "/tmp/orso-clean", PORT = process.env.PORT || "7813";
const token = fs.readFileSync(path.join(SB, "token.txt"), "utf8").trim();
const out = process.argv[2] || path.join(SB, "shots");
fs.mkdirSync(out, { recursive: true });
const text = async (p, n = 800) => (await p.locator("body").innerText()).slice(0, n).replace(/\n+/g, " | ");

(async () => {
  const b = await chromium.launch();
  const p = await (await b.newContext({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 })).newPage();
  p.setDefaultTimeout(30000);
  await p.goto(`http://orso.localhost:${PORT}/?t=${token}`);
  await p.waitForLoadState("networkidle").catch(() => {});
  await p.waitForTimeout(3000);
  await p.screenshot({ path: path.join(out, "01-first-launch.png") });
  console.log("FIRST LAUNCH:", await text(p));            // expect every assistant "Not installed"
  if (await p.getByText("Skip setup").isVisible().catch(() => false)) await p.getByText("Skip setup").click();
  await p.waitForTimeout(2500);
  await p.screenshot({ path: path.join(out, "02-projects.png") });
  console.log("PROJECTS:", await text(p));                // expect "Install the GitHub tools"
  await p.getByText("Astro starter", { exact: true }).click();
  await p.getByPlaceholder("Project name").fill("My first site");
  await p.screenshot({ path: path.join(out, "03-new-project.png") });
  await p.getByRole("button", { name: "Create project" }).click();
  const t0 = Date.now();
  while (Date.now() - t0 < 120000 && !/\/p\//.test(p.url())) await p.waitForTimeout(3000);
  await p.waitForTimeout(2500);
  await p.screenshot({ path: path.join(out, "04-after-create.png") });
  console.log("AFTER CREATE:", p.url(), "::", await text(p, 400)); // on a Mac with no Node this shows the npm error
  await b.close();
})().catch((e) => { console.error(String(e).slice(0, 500)); process.exit(1); });
