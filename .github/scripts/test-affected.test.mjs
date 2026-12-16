// End-to-end test for test-affected.mjs: a one-line change in wails/github/ on a clean checkout. Run: node --test .github/scripts/test-affected.test.mjs
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { appendFileSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const script = fileURLToPath(new URL("./test-affected.mjs", import.meta.url));
const repo = join(dirname(script), "../..");

test("a wails/github change plans go test and the settings specs", (t) => {
  const tmp = mkdtempSync(join(tmpdir(), "test-affected-"));
  const checkout = join(tmp, "checkout");
  execFileSync("git", ["worktree", "add", "-q", "--detach", checkout, "HEAD"], { cwd: repo });
  t.after(() => {
    execFileSync("git", ["worktree", "remove", "--force", checkout], { cwd: repo });
    rmSync(tmp, { recursive: true, force: true });
  });
  appendFileSync(join(checkout, "wails/github/cache.go"), "\n// a one-line change\n");

  const run = spawnSync("node", [script, "HEAD", "--e2e", "--dry-run"], {
    cwd: checkout,
    encoding: "utf8",
    env: { ...process.env, ORSO_BIN: "" },
  });

  assert.equal(run.status, 0, run.stderr);
  assert.match(run.stdout, /^\$ go -C wails test \.\/\.\.\.$/m);
  // `just build` writes target/go/orso, the binary the e2e fixtures start.
  assert.match(run.stdout, /^\$ just build$/m);
  assert.match(run.stdout, /^\$ pnpm -C e2e e2e .*specs\/settings\//m);
});
