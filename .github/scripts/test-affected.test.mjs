// End-to-end test for test-affected.mjs: a one-line change in wails/github/ on a clean checkout, with a
// `cargo` that fails first on PATH. Run: node --test .github/scripts/test-affected.test.mjs
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { appendFileSync, chmodSync, existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const script = fileURLToPath(new URL("./test-affected.mjs", import.meta.url));

test("a wails/github change plans go test and the settings specs, and never calls cargo", (t) => {
  const tmp = mkdtempSync(join(tmpdir(), "test-affected-"));
  const checkout = join(tmp, "checkout");
  execFileSync("git", ["worktree", "add", "-q", "--detach", checkout, "HEAD"]);
  t.after(() => {
    execFileSync("git", ["worktree", "remove", "--force", checkout]);
    rmSync(tmp, { recursive: true, force: true });
  });
  appendFileSync(join(checkout, "wails/github/cache.go"), "\n// a one-line change\n");
  const trap = join(tmp, "bin");
  const called = join(tmp, "cargo-was-called");
  mkdirSync(trap);
  writeFileSync(join(trap, "cargo"), `#!/bin/sh\ntouch "${called}"\nexit 1\n`);
  chmodSync(join(trap, "cargo"), 0o755);

  const run = spawnSync("node", [script, "HEAD", "--e2e", "--dry-run"], {
    cwd: checkout,
    encoding: "utf8",
    env: { ...process.env, PATH: `${trap}:${process.env.PATH}`, ORSO_BIN: "" },
  });

  assert.equal(run.status, 0, run.stderr);
  assert.equal(existsSync(called), false, "cargo was called");
  assert.match(run.stdout, /^\$ go -C wails test \.\/\.\.\.$/m);
  assert.match(run.stdout, /^\$ go -C wails build .*-o \.\.\/target\/go\/orso \.\/cmd\/orso$/m);
  assert.match(run.stdout, /^\$ pnpm -C e2e e2e .*specs\/settings\//m);
});
