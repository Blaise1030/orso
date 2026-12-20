import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const DEFAULT_REPO = "acme/site";

const PACKAGE_JSON =
  JSON.stringify(
    {
      name: "site",
      private: true,
      scripts: {
        // Tiny static server (`serve.mjs`) so the preview frame shows the working tree.
        dev: "node serve.mjs",
      },
    },
    null,
    2,
  ) + "\n";

/**
 * Stand-in dev server: serves files from the working tree at its root (`/` → `index.html`,
 * 404 otherwise), as orso's preview origin expects, and prints the Astro-style ready line.
 * Like orso itself, it puts orso's preview bridge (`orso-bridge.js`, copied from
 * `packages/bridge`) into every HTML page, talking to the app origins the daemon names in
 * `ORSO_APP_ORIGINS`: the preview frame is cross-origin, so the app needs it for the address bar,
 * history, picking and Page details. The supervisor appends `--port N --host 127.0.0.1 --ignore-lock`.
 */
const SERVE_MJS = `import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";

const args = process.argv.slice(2);
const i = args.indexOf("--port");
const port = Number(i >= 0 ? args[i + 1] : process.env.PORT);
const origins = (process.env.ORSO_APP_ORIGINS || "").split(",").filter(Boolean);
const bridge =
  "<script>(() => {\\nconst __orsoAppOrigins = " +
  JSON.stringify(origins) +
  ";\\n" +
  fs.readFileSync(path.join(process.cwd(), "orso-bridge.js"), "utf8") +
  "\\n})();</script>";

http
  .createServer((req, res) => {
    let p = decodeURIComponent(new URL(req.url, "http://x").pathname);
    if (p.endsWith("/")) p += "index.html";
    const file = path.join(process.cwd(), path.normalize(p));
    fs.readFile(file, (err, data) => {
      if (err) {
        // An HTML 404, as a dev server answers, so the bridge still reports the page.
        res.writeHead(404, { "content-type": "text/html; charset=utf-8" });
        res.end(bridge + "Not found");
        return;
      }
      const html = file.endsWith(".html");
      res.writeHead(200, { "content-type": (html ? "text/html" : "text/plain") + "; charset=utf-8" });
      res.end(html ? bridge + data : data);
    });
  })
  .listen(port, "127.0.0.1", () => {
    console.log("  ➜  Local:   http://127.0.0.1:" + port + "/");
  });
`;

/** orso's preview bridge (with self-capture), as an old `orso()` integration injected it. */
function bridgeSource(): string {
  const src = (name: string) =>
    fs.readFileSync(path.join(path.dirname(fileURLToPath(import.meta.url)), "../../packages/bridge", name), "utf8");
  return `${src("capture.js")}\n${src("bridge.js")}\n`;
}

function git(cwd: string, args: string[]) {
  execFileSync("git", args, { cwd, stdio: "pipe" });
}

/**
 * `{root}/acme/site.git` — bare remote with a seeded `main` branch. `seed` writes the first
 * commit's files instead of the stub site (the landing-page demo seeds a real Astro site).
 */
export function createBareRemote(root: string, repo = DEFAULT_REPO, seed?: (dir: string) => void): string {
  const [owner, name] = repo.split("/");
  const src = path.join(root, "src-repo");
  fs.mkdirSync(src, { recursive: true });
  if (seed) seed(src);
  else writeStubSite(src);
  git(src, ["init", "-b", "main"]);
  git(src, ["-c", "user.name=Grace", "-c", "user.email=g@example.com", "add", "-A"]);
  git(src, [
    "-c",
    "user.name=Grace",
    "-c",
    "user.email=g@example.com",
    "commit",
    "-m",
    "init",
  ]);
  fs.mkdirSync(path.join(root, owner), { recursive: true });
  const bare = path.join(root, owner, `${name}.git`);
  git(root, ["clone", "--bare", src, path.join(owner, `${name}.git`)]);
  return bare;
}

/** The tiny stand-in site most e2e specs run against: a static server with orso's bridge. */
export function writeStubSite(src: string): void {
  fs.writeFileSync(path.join(src, "package.json"), PACKAGE_JSON);
  fs.writeFileSync(path.join(src, "serve.mjs"), SERVE_MJS);
  fs.writeFileSync(path.join(src, "orso-bridge.js"), bridgeSource());
  // Without a settings file the preview waits for setup instead of starting.
  fs.writeFileSync(path.join(src, "orso.yml"), "{}\n");
  // So `npm install` / the stubbing `dev` script leave the tree clean for change create.
  fs.writeFileSync(
    path.join(src, ".gitignore"),
    ["node_modules/", "package-lock.json", "dist/", ".astro/", ".DS_Store", ""].join("\n"),
  );
}

/**
 * `{root}/Blaise1030/orso.git`: a bare stand-in for orso's GitHub repo, which new projects
 * download their template from. It holds this checkout's `templates/` (tracked and new files)
 * on `main` and on the release tag a built daemon asks for (`v` + package.json's version). It
 * allows `--filter`, as GitHub does; the daemon reaches it through the `file://` URL, where git
 * honours the filter (it ignores it for a plain path).
 */
export function createTemplateRemote(root: string): string {
  const checkout = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
  const src = path.join(root, "src-orso");
  const files = execFileSync("git", ["ls-files", "-co", "--exclude-standard", "-z", "--", "templates"], {
    cwd: checkout,
    encoding: "utf8",
  });
  for (const rel of files.split("\0").filter(Boolean)) {
    const from = path.join(checkout, rel);
    if (!fs.existsSync(from) && !isSymlink(from)) continue; // deleted in the working tree, still tracked
    fs.mkdirSync(path.dirname(path.join(src, rel)), { recursive: true });
    fs.cpSync(from, path.join(src, rel), { verbatimSymlinks: true });
  }
  const { version } = JSON.parse(fs.readFileSync(path.join(checkout, "package.json"), "utf8")) as { version: string };
  // No background repack after the commit: it races the --bare clone below, which then fails.
  const id = ["-c", "user.name=orso", "-c", "user.email=orso@localhost", "-c", "commit.gpgsign=false", "-c", "tag.gpgSign=false",
    "-c", "gc.auto=0", "-c", "maintenance.auto=false"];
  git(src, ["init", "-b", "main"]);
  git(src, [...id, "add", "-A"]);
  git(src, [...id, "commit", "-m", "templates"]);
  git(src, [...id, "tag", `v${version}`]);
  const bare = path.join(root, "Blaise1030", "orso.git");
  git(root, ["clone", "--bare", src, bare]);
  git(bare, ["config", "uploadpack.allowFilter", "true"]);
  return bare;
}

function isSymlink(p: string): boolean {
  try {
    return fs.lstatSync(p).isSymbolicLink();
  } catch {
    return false;
  }
}

/** `file://` URL base pointing at `root` (no trailing slash). */
export function fileGitUrl(root: string): string {
  return `file://${root}`;
}

/** `{root}/{repo}.git`: an empty bare repo, as GitHub makes one (HEAD on main, whatever git's own default is). */
export function createEmptyRemote(root: string, repo: string): string {
  const bare = path.join(root, `${repo}.git`);
  fs.mkdirSync(bare, { recursive: true });
  git(bare, ["init", "-q", "--bare", "--initial-branch=main"]);
  return bare;
}

/**
 * Makes pushes to `bare` fail (`blocked`) or work again, by making its `objects/` read-only.
 * A `pre-receive` hook won't do: orso's git passes `-c core.hooksPath=/dev/null`, and a local
 * receive-pack inherits it. Root ignores the mode, so this needs a non-root runner (CI's is).
 */
export function blockPushes(bare: string, blocked: boolean): void {
  const chmod = (dir: string) => {
    fs.chmodSync(dir, blocked ? 0o555 : 0o755);
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) if (e.isDirectory()) chmod(path.join(dir, e.name));
  };
  // Unblock from the top, so the folders below can be listed and opened.
  chmod(path.join(bare, "objects"));
}
