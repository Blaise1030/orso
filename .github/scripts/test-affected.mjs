// Runs locally the tests CI would pick for this checkout (ci-select.mjs), instead of the full
// suite. Includes uncommitted and untracked changes. `just test-affected [base]` calls it.
//
// Usage: node .github/scripts/test-affected.mjs [base=origin/main] [--e2e] [--dry-run]
import { spawnSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { changedFiles, select } from "./ci-select.mjs";

/** The `go build` of the CLI that `just build` runs, stamped with package.json's version. */
function goBuild() {
  const { version } = JSON.parse(readFileSync("package.json", "utf8"));
  const flags = `-X github.com/Blaise1030/orso/wails/platform.Version=${version}`;
  return ["go", "-C", "wails", "build", "-ldflags", flags, "-o", "../target/go/orso", "./cmd/orso"];
}

const args = process.argv.slice(2);
const base = args.find((a) => !a.startsWith("--")) ?? "origin/main";
const withE2e = args.includes("--e2e");
const dryRun = args.includes("--dry-run");
const words = (s) => s.split(" ").filter(Boolean);

const changed = changedFiles(base, "WORKTREE");
const pick = select(changed);
console.log(`Changed since ${base}: ${changed === "ALL" ? "everything" : `${changed.length} files`}`);

const steps = [];
// `go generate ./static` embeds web/dist (plus the template and integration), so build it first.
const embed = [["go", "-C", "wails", "generate", "./static"]];
if (pick.go_test && !existsSync("web/dist/index.html")) steps.push(["pnpm", "-C", "web", "build"]);
// Go's test cache skips the packages this change can't affect, so the whole run is the narrow one.
if (pick.go_test) steps.push(...embed, ["go", "-C", "wails", "test", "./..."]);
if (pick.web_all) steps.push(["pnpm", "-C", "web", "test"]);
else if (pick.web_related) {
  steps.push(["pnpm", "-C", "web", "exec", "vitest", "related", "--run", "--passWithNoTests",
    "src/architecture.test.ts", ...words(pick.web_related)]);
}
const e2e = pick.e2e_all ? ["pnpm", "-C", "e2e", "e2e"] : ["pnpm", "-C", "e2e", "e2e", ...words(pick.e2e_specs)];
// e2e runs the Go daemon `just build` writes (e2e/fixtures/daemon.ts), with the current web/dist
// embedded. Go builds are incremental, so this takes seconds after a small edit.
if (withE2e) steps.push(["pnpm", "-C", "web", "build"], ...embed, goBuild(), e2e);
// ORSO_BIN (e2e/README.md) makes the specs run another build; say so, so it is never a surprise.
if (withE2e && process.env.ORSO_BIN) console.log(`e2e runs ORSO_BIN=${process.env.ORSO_BIN}, not target/go/orso`);

for (const step of steps) {
  console.log(`\n$ ${step.join(" ")}`);
  if (dryRun) continue;
  const { status } = spawnSync(step[0], step.slice(1), { stdio: "inherit" });
  if (status !== 0) process.exit(status ?? 1);
}
if (!withE2e) console.log(`\ne2e for this change (run with --e2e): ${e2e.join(" ")}`);
if (!steps.length) console.log("Nothing to test for these changes.");
