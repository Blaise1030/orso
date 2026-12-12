// Picks which tests CI runs from the files a change touches (see ci.yml's `changes` job).
//
// A product module lives in the same-named folder everywhere (docs/conventions/architecture.md):
// src/<m>/, tests/<m>/, web/src/modules/<m>/, e2e/specs/<m>/. A change inside a module runs that
// module's tests plus those of every module that imports it or listens for an event it emits (worked
// out from the code, so the graph never goes stale). How to keep it accurate:
// docs/conventions/testing.md#which-tests-are-picked. Anything shared, or anything this script does not recognise, runs
// everything: when in doubt, test more.
//
// Usage: node .github/scripts/ci-select.mjs <base-ref|ALL> <head-ref|WORKTREE>
// Locally, `just test-affected` runs what it picks (.github/scripts/test-affected.mjs).
// Writes rust_all, rust_lib_filters, rust_test_targets, web_all, web_related, e2e_all, e2e_specs
// to $GITHUB_OUTPUT (or prints them).
import { execFileSync } from "node:child_process";
import { appendFileSync, existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

// src/ folders that are Platform layers, not product modules.
const RUST_SHARED_DIRS = new Set(["application", "domain", "infrastructure", "interfaces", "http"]);
// Crate-root and `crate::http::` re-exports that point into a module under another name.
const RUST_ALIASES = {
  providers: "assistant",
  runtime: "assistant",
  conflict_preview: "changes",
  devserver: "preview",
  snapshot_build: "preview",
  watch: "preview",
  init: "projects",
  reviews: "review",
  history: "content",
  setup: "settings",
};
// Non-Rust inputs the daemon tests read, and the modules whose tests read them.
const RUST_INPUTS = [
  // The bridge and the fake dev server live here: preview's tests supervise the fake one.
  ["packages/astro/", ["content", "projects", "preview"]],
  ["templates/astro-starter/", ["content", "projects"]],
  ["services/plugins-api/test/fixtures/", ["plugins"]],
  ["docs/branch-protection.md", ["changes"]],
  ["agent-runtime.lock.json", ["assistant"]],
];
// Changes to these run every suite.
const ALWAYS_ALL = [".github/workflows/ci.yml", ".github/scripts/ci-select"];
// Web files that change how every test runs.
const WEB_ALL = [
  "web/package.json",
  "web/pnpm-lock.yaml",
  "web/pnpm-workspace.yaml",
  "web/vite.config.ts",
  "web/pwa.config.ts",
  "web/tsconfig",
  "web/src/test/",
];

const dirs = (path) =>
  existsSync(path) ? readdirSync(path).filter((d) => statSync(join(path, d)).isDirectory()) : [];

function filesUnder(path) {
  if (!existsSync(path)) return [];
  if (statSync(path).isFile()) return [path];
  return readdirSync(path).flatMap((f) => (f === "node_modules" ? [] : filesUnder(join(path, f))));
}

/** Modules plus every module that (transitively) imports one of them. */
function withDependents(changed, modules, imports) {
  const out = new Set(changed);
  let grew = true;
  while (grew) {
    grew = false;
    for (const user of modules) {
      if (out.has(user)) continue;
      if ([...out].some((m) => imports(user, m))) {
        out.add(user);
        grew = true;
      }
    }
  }
  return out;
}

function rustImports(root) {
  const cache = new Map();
  const source = (m) => {
    if (!cache.has(m)) {
      const files = [...filesUnder(join(root, "src", m)), ...filesUnder(join(root, "tests", m))];
      cache.set(m, files.filter((f) => f.endsWith(".rs")).map((f) => readFileSync(f, "utf8")).join("\n"));
    }
    return cache.get(m);
  };
  // Event constants (`events::CHANGE_MERGED`) a module emits, and ones it only listens for.
  const constants = (text) => new Set([...text.matchAll(/events::([A-Z][A-Z0-9_]+)/g)].map((x) => x[1]));
  const emits = (m) => constants([...source(m).matchAll(/\.emit\(\s*(?:crate::)?events::[A-Z0-9_]+/g)].join(" "));
  const listens = (m) => new Set([...constants(source(m))].filter((e) => !emits(m).has(e)));
  return (user, m) => {
    const names = [m, ...Object.keys(RUST_ALIASES).filter((a) => RUST_ALIASES[a] === m)];
    const re = new RegExp(`\\b(crate|orso)::(http::)?(${names.join("|")})\\b`);
    if (re.test(source(user))) return true;
    // A subscriber depends on the module that emits its event, though it imports nothing from it.
    const emitted = emits(m);
    return [...listens(user)].some((e) => emitted.has(e));
  };

}

function webImports(root) {
  const cache = new Map();
  const source = (m) => {
    if (!cache.has(m)) {
      const files = filesUnder(join(root, "web/src/modules", m)).filter((f) => /\.(ts|vue)$/.test(f));
      cache.set(m, files.map((f) => readFileSync(f, "utf8")).join("\n"));
    }
    return cache.get(m);
  };
  return (user, m) => new RegExp(`@/modules/${m}(['"/])`).test(source(user));
}

/** Integration test targets (`[[test]]` names in Cargo.toml) by the tests/ folder they live in. */
function rustTestTargets(root) {
  const toml = readFileSync(join(root, "Cargo.toml"), "utf8");
  const byFolder = new Map();
  const shared = [];
  for (const [, name, path] of toml.matchAll(/\[\[test\]\]\s*\nname\s*=\s*"([^"]+)"\s*\npath\s*=\s*"([^"]+)"/g)) {
    const parts = path.split("/");
    if (parts.length === 2) shared.push(name);
    else byFolder.set(parts[1], [...(byFolder.get(parts[1]) ?? []), name]);
  }
  // Top-level tests/<name>.rs files without a [[test]] entry are auto-discovered targets.
  for (const f of readdirSync(join(root, "tests"))) {
    const name = f.replace(/\.rs$/, "");
    if (f.endsWith(".rs") && !shared.includes(name) && !toml.includes(`path = "tests/${f}"`)) shared.push(name);
  }
  return { byFolder, shared: shared.sort() };
}

export function select(changed, root = ".") {
  const out = {
    rust_all: false,
    rust_lib_filters: "",
    rust_test_targets: "",
    web_all: false,
    web_related: "",
    e2e_all: false,
    e2e_specs: "",
  };
  if (changed === "ALL" || changed.some((f) => ALWAYS_ALL.some((p) => f.startsWith(p)))) {
    return { ...out, rust_all: true, web_all: true, e2e_all: true };
  }

  const rustModules = dirs(join(root, "src")).filter((d) => !RUST_SHARED_DIRS.has(d));
  const webModules = dirs(join(root, "web/src/modules"));
  const rustChanged = new Set();
  const webChanged = new Set();
  const e2eChanged = new Set();
  const webFiles = [];

  for (const f of changed) {
    const [top, second] = f.split("/");
    // Rust
    if (top === "src" || top === "tests") {
      if (rustModules.includes(second) && f.split("/").length > 2) rustChanged.add(second);
      else if (top === "tests" && f.split("/").length === 2) {
        // A shared top-level test file: the shared targets always run.
      } else out.rust_all = true;
    } else if (["Cargo.toml", "Cargo.lock", "build.rs"].includes(f) || top === "schemas") {
      out.rust_all = true;
    }
    for (const [prefix, mods] of RUST_INPUTS) if (f.startsWith(prefix)) mods.forEach((m) => rustChanged.add(m));

    // Web. The shared components (packages/ui) render in every web suite, so any change there runs them all.
    if (f.startsWith("packages/ui/")) out.web_all = true;
    if (top === "web") {
      if (WEB_ALL.some((p) => f.startsWith(p))) out.web_all = true;
      else if (second === "src" || second === "packages") {
        if (existsSync(join(root, f))) webFiles.push(f.slice("web/".length));
        else out.web_all = true; // A deleted file: nothing left for `vitest related` to follow.
        const [, , third, fourth] = f.split("/");
        if (third === "modules" && webModules.includes(fourth)) webChanged.add(fourth);
        else e2eChanged.add("*"); // Shared web code: every flow may use it.
      }
    }

    // e2e
    if (top === "e2e") {
      const [, , m] = f.split("/");
      if (second === "specs" && m && !m.endsWith(".ts")) e2eChanged.add(m);
      else if (!(second === "specs" && m === "smoke.spec.ts")) e2eChanged.add("*");
    } else if (top === "packages" || top === "templates" || top === "services") {
      e2eChanged.add("*"); // Scaffolded sites and plugin fixtures feed most e2e flows.
    }
  }

  // Rust selection.
  const rustAffected = withDependents(rustChanged, rustModules, rustImports(root));
  if (!out.rust_all) {
    const { byFolder, shared } = rustTestTargets(root);
    const targets = [...shared, ...[...rustAffected].flatMap((m) => byFolder.get(m) ?? [])];
    out.rust_test_targets = [...new Set(targets)].sort().join(" ");
    out.rust_lib_filters = [...rustAffected].sort().map((m) => `${m}::`).join(" ");
  }

  // Web selection.
  if (!out.web_all) out.web_related = webFiles.sort().join(" ");

  // e2e selection: affected Rust and web modules, plus changed spec folders.
  const webAffected = withDependents(webChanged, webModules, webImports(root));
  if (out.rust_all || e2eChanged.has("*")) out.e2e_all = true;
  else {
    const specDirs = new Set(dirs(join(root, "e2e/specs")));
    const mods = new Set([...rustAffected, ...webAffected, ...e2eChanged].filter((m) => specDirs.has(m)));
    out.e2e_specs = ["specs/smoke.spec.ts", ...[...mods].sort().map((m) => `specs/${m}/`)].join(" ");
  }
  return out;
}

/**
 * Files changed between `base` and `head`. head "WORKTREE" means the local checkout: committed,
 * staged, unstaged and untracked changes since the branch left `base`.
 */
export function changedFiles(base, head = "HEAD") {
  if (!base || base === "ALL" || /^0+$/.test(base)) return "ALL";
  const git = (...args) => execFileSync("git", args, { encoding: "utf8" }).split("\n").filter(Boolean);
  if (head !== "WORKTREE") return git("diff", "--name-only", `${base}...${head}`);
  const [mergeBase] = git("merge-base", base, "HEAD");
  return [...new Set([...git("diff", "--name-only", mergeBase), ...git("ls-files", "--others", "--exclude-standard")])];
}

function main() {
  const [base, head = "HEAD"] = process.argv.slice(2);
  const result = select(changedFiles(base, head));
  const lines = Object.entries(result).map(([k, v]) => `${k}=${v}`);
  console.log(lines.join("\n"));
  if (process.env.GITHUB_OUTPUT) appendFileSync(process.env.GITHUB_OUTPUT, lines.join("\n") + "\n");
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main();
