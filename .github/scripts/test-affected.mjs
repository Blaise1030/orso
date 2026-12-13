// Runs locally the tests CI would pick for this checkout (ci-select.mjs), instead of the full
// suite. Includes uncommitted and untracked changes. `just test-affected [base]` calls it.
//
// Usage: node .github/scripts/test-affected.mjs [base=origin/main] [--e2e] [--dry-run]
import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import { changedFiles, select } from "./ci-select.mjs";

const args = process.argv.slice(2);
const base = args.find((a) => !a.startsWith("--")) ?? "origin/main";
const withE2e = args.includes("--e2e");
const dryRun = args.includes("--dry-run");
const words = (s) => s.split(" ").filter(Boolean);

const changed = changedFiles(base, "WORKTREE");
const pick = select(changed);
console.log(`Changed since ${base}: ${changed === "ALL" ? "everything" : `${changed.length} files`}`);

const steps = [];
const rustTests = pick.rust_all || pick.rust_lib_filters || pick.rust_test_targets;
// The daemon embeds web/dist, so cargo needs a web build first.
if (rustTests && !existsSync("web/dist/index.html")) steps.push(["pnpm", "-C", "web", "build"]);
// cargo-nextest runs the test binaries in parallel (about 2x faster here); fall back to cargo test.
const nextest = spawnSync("cargo", ["nextest", "--version"], { stdio: "ignore" }).status === 0;
const cargoTest = nextest ? ["cargo", "nextest", "run"] : ["cargo", "test"];
if (pick.rust_all) steps.push(cargoTest);
else {
  if (pick.rust_lib_filters) {
    // nextest takes name filters directly; cargo test passes them to libtest after `--`.
    // A module with no unit tests matches none: nextest fails that by default, cargo test passes.
    steps.push([...cargoTest, "--lib", ...(nextest ? ["--no-tests=warn"] : ["--"]), ...words(pick.rust_lib_filters)]);
  }
  if (pick.rust_test_targets) {
    steps.push([...cargoTest, ...words(pick.rust_test_targets).flatMap((t) => ["--test", t])]);
  }
}
if (pick.web_all) steps.push(["pnpm", "-C", "web", "test"]);
else if (pick.web_related) {
  steps.push(["pnpm", "-C", "web", "exec", "vitest", "related", "--run", "--passWithNoTests",
    "src/architecture.test.ts", ...words(pick.web_related)]);
}
const e2e = pick.e2e_all ? ["pnpm", "-C", "e2e", "e2e"] : ["pnpm", "-C", "e2e", "e2e", ...words(pick.e2e_specs)];
// e2e runs the debug daemon (e2e/fixtures/daemon.ts) with the current web/dist embedded. A debug
// build is incremental, so it takes seconds after a Rust edit where a release build takes minutes.
// `just e2e` (the full run at release) tests the release build instead.
if (withE2e) steps.push(["pnpm", "-C", "web", "build"], ["cargo", "build"], e2e);
// ORSO_BIN (e2e/README.md) makes the specs run another build; say so, so it is never a surprise.
if (withE2e && process.env.ORSO_BIN) console.log(`e2e runs ORSO_BIN=${process.env.ORSO_BIN}, not target/debug/orso`);

for (const step of steps) {
  console.log(`\n$ ${step.join(" ")}`);
  if (dryRun) continue;
  const { status } = spawnSync(step[0], step.slice(1), { stdio: "inherit" });
  if (status !== 0) process.exit(status ?? 1);
}
if (!withE2e) console.log(`\ne2e for this change (run with --e2e): ${e2e.join(" ")}`);
if (!steps.length) console.log("Nothing to test for these changes.");
