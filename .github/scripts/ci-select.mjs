// Picks which tests CI runs from the files a change touches (see ci.yml's `changes` job).
//
// A product module lives in the same-named folder everywhere (docs/conventions/architecture.md):
// wails/<m>/, web/src/modules/<m>/, e2e/specs/<m>/. Any daemon change runs `go test ./...` in wails/
// (Go's test cache skips the packages it doesn't affect). A change inside a module also runs the e2e
// specs of that module, of every Go package that `go list -deps` shows depends on it, and of every
// web module that imports its web module (worked out from the code, so the graph never goes stale).
// How to keep it accurate: docs/conventions/testing.md#which-tests-are-picked. Anything shared runs
// every e2e spec: when in doubt, test more.
//
// Usage: node .github/scripts/ci-select.mjs <base-ref|ALL> <head-ref|WORKTREE>
// Locally, `just test-affected` runs what it picks (.github/scripts/test-affected.mjs).
// Writes go_test, web_all, web_related, e2e_all, e2e_specs to $GITHUB_OUTPUT (or prints them).
import { execFileSync } from "node:child_process";
import { appendFileSync, existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

// wails/ folders that are Platform layers, the binaries or the desktop shell, not product modules.
const GO_SHARED_DIRS = new Set(["platform", "server", "static", "cmd", "frontend", "scripts"]);
// Modules that emit a platform event, and the modules that subscribe to it without importing them;
// also modules server wires into another without an import.
// shortcut: kept by hand (no Go source parser, by the spec); add a pair when a module subscribes to an event.
const GO_EVENT_LISTENERS = {
  changes: ["review"], // review cleans assets on platform.ChangeMerged
  preview: ["review"], // review frames deployments through preview's remote origin (Deps.Frame)
};
// Non-Go inputs the daemon tests read or embed, and the modules whose tests read them.
const GO_INPUTS = [
  // The preview bridge is embedded by `go generate ./static`; preview and review serve and screenshot it.
  ["packages/bridge/", ["preview", "review"]],
  ["templates/astro-starter/", ["content", "projects"]],
  ["templates/nextjs-starter/", ["projects"]], // projects' tests check every template
  ["templates/nuxt-starter/", ["projects"]], // projects' tests check every template
  ["templates/eleventy-starter/", ["projects"]], // projects' tests check every template
  ["templates/sveltekit-starter/", ["projects"]], // projects' tests check every template
  ["templates/react-router-starter/", ["projects"]], // projects' tests check every template
  ["templates/tanstack-start-starter/", ["projects"]], // projects' tests check every template
  ["services/plugins-api/test/fixtures/", ["plugins"]],
  ["docs/branch-protection.md", ["changes"]],
  ["agent-runtime.lock.json", ["assistant"]],
  ["schemas/", ["*"]],
  ["skills/vendor/", ["*"]], // embedded by `go generate ./static`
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

/** `go list -deps` of every wails/ package: the text `select` reads the Go graph from. */
function goList(root) {
  return execFileSync("go", ["list", "-e", "-f", '{{.ImportPath}} {{join .Deps " "}}', "./..."], {
    cwd: join(root, "wails"),
    encoding: "utf8",
  });
}

/** Top-level wails/ folders of the packages that are, or depend on, one of `changed` (paths in wails/). */
function goDependents(changed, root, listing) {
  const [, mod] = readFileSync(join(root, "wails/go.mod"), "utf8").match(/^module\s+(\S+)/m);
  const rel = (imp) => (imp === mod ? "." : imp.startsWith(`${mod}/`) ? imp.slice(mod.length + 1) : null);
  const out = new Set([...changed].map((p) => p.split("/")[0])); // also a package go list can't see
  for (const line of listing.split("\n").filter(Boolean)) {
    const [pkg, ...deps] = line.split(" ").map(rel);
    if ([pkg, ...deps].some((p) => changed.has(p))) out.add(pkg.split("/")[0]);
  }
  return out;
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

export function select(changed, root = ".", listGo = () => goList(root)) {
  const out = {
    go_test: false,
    web_all: false,
    web_related: "",
    e2e_all: false,
    e2e_specs: "",
  };
  if (changed === "ALL" || changed.some((f) => ALWAYS_ALL.some((p) => f.startsWith(p)))) {
    return { ...out, go_test: true, web_all: true, e2e_all: true };
  }

  const webModules = dirs(join(root, "web/src/modules"));
  const goChanged = new Set(); // Go package paths inside wails/
  const goModules = new Set(); // modules named by a non-Go input
  const webChanged = new Set();
  const e2eChanged = new Set();
  const webFiles = [];

  for (const f of changed) {
    const [top, second] = f.split("/");
    // Go
    if (top === "wails") {
      out.go_test = true;
      if (second && !GO_SHARED_DIRS.has(second) && f.split("/").length > 2) goChanged.add(dirname(f.slice("wails/".length)));
      else e2eChanged.add("*"); // Shared Go code, the binaries, go.mod: every flow may use it.
    }
    for (const [prefix, mods] of GO_INPUTS) {
      if (!f.startsWith(prefix)) continue;
      out.go_test = true;
      mods.forEach((m) => (m === "*" ? e2eChanged : goModules).add(m));
    }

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

  // Web selection.
  if (!out.web_all) out.web_related = webFiles.sort().join(" ");

  // e2e selection: affected Go and web modules, plus changed spec folders. A daemon module's routes
  // are called by the web module of the same name, so web modules that import that one count too.
  if (e2eChanged.has("*")) out.e2e_all = true;
  else {
    const goAffected = goChanged.size ? goDependents(goChanged, root, listGo()) : new Set();
    for (const m of goModules) goAffected.add(m);
    for (const m of [...goAffected]) (GO_EVENT_LISTENERS[m] ?? []).forEach((l) => goAffected.add(l));
    const webAffected = withDependents(new Set([...webChanged, ...goAffected]), webModules, webImports(root));
    const specDirs = new Set(dirs(join(root, "e2e/specs")));
    const mods = new Set([...goAffected, ...webAffected, ...e2eChanged].filter((m) => specDirs.has(m)));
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
