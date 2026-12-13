/**
 * A fake managed git for the e2e daemon (docs/plans/2026-12-13-managed-git.md, "Test seam").
 *
 * On a Mac the daemon downloads its own git when it starts. Specs must not fetch the real one
 * from GitHub, so `startorso()` points `ORSO_RUNTIME_LOCK` at a copy of the repo's lock whose
 * `git` entry is this archive, served from a local port. The archive's `bin/git` logs each call
 * (`pwd -P`, then the arguments) and runs the system git, so a spec can check which git ran.
 *
 * Onboarding specs also pin a fake Node (the site builder) here, and can serve either archive
 * slowly so a download is still running when the page looks at it.
 */
import { createHash, randomBytes } from "node:crypto";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import type { AddressInfo } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";

const GIT_VERSION = "2.56.1";
const ARCHIVE = "fake-git.tar.gz";
const TARGETS = ["darwin-arm64", "darwin-x64"] as const;
type Target = (typeof TARGETS)[number];
const nodeArchive = (target: Target) => `fake-node-${target}.tar.gz`;

/** The managed target onboarding specs force (`ORSO_RUNTIME_TARGET`): this machine's arch. */
export const SETUP_TARGET: Target = process.arch === "x64" ? "darwin-x64" : "darwin-arm64";

export type FakeGitOptions = {
  /** Spread git's archive over this many milliseconds (default: all at once). */
  gitServeMs?: number;
  /** Also pin a fake Node (the site builder), served over this many milliseconds. */
  node?: { serveMs?: number };
};

export type FakeGit = {
  /** Runtime lock for `ORSO_RUNTIME_LOCK`: the repo's lock, with `git` pointing here. */
  lock: string;
  /** Where the fake git logs each call. */
  log: string;
  /** The arguments of each call made with `repo` as the working folder, oldest first. */
  calls: (repo: string) => string[];
  /** Download size of each archive this server pins (`node`: for `SETUP_TARGET`, with the `node` option). */
  sizes: { git: number; node: number | null };
  /** Git downloads started from now send half the archive, then wait for `release()`. */
  hold: () => void;
  /** Send the rest of every held download, and stop holding new ones. */
  release: () => void;
  /** The next git download gets a corrupted archive (the checksum fails); later ones are whole. */
  breakNext: () => void;
  /** How many times git's archive was requested. */
  downloads: () => number;
  close: () => Promise<void>;
};

function systemGit(): string {
  return execFileSync("/usr/bin/which", ["git"], { encoding: "utf8" }).trim();
}

function quote(value: string): string {
  return `'${value.replaceAll("'", `'\\''`)}'`;
}

/** A dugite-native-shaped archive (`./bin/git`, `./etc/gitconfig`, templates). */
function buildArchive(dir: string, log: string, pad: number): Buffer {
  const tree = path.join(dir, "fake-git-tree");
  fs.rmSync(tree, { recursive: true, force: true });
  fs.mkdirSync(path.join(tree, "bin"), { recursive: true });
  fs.mkdirSync(path.join(tree, "etc"), { recursive: true });
  fs.mkdirSync(path.join(tree, "share/git-core/templates"), { recursive: true });
  fs.writeFileSync(
    path.join(tree, "bin/git"),
    [
      "#!/bin/sh",
      `if [ "$1" = "--version" ]; then echo "git version ${GIT_VERSION}"; exit 0; fi`,
      `printf '%s\\t%s\\n' "$(pwd -P)" "$*" >> ${quote(log)}`,
      // The launcher points these into this fake tree; the system git needs its own.
      "unset GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM",
      `exec ${quote(systemGit())} "$@"`,
      "",
    ].join("\n"),
    { mode: 0o755 },
  );
  fs.writeFileSync(path.join(tree, "etc/gitconfig"), "[include]\n  path=/etc/gitconfig\n");
  fs.writeFileSync(path.join(tree, "share/git-core/templates/description"), "Unnamed repository\n");
  if (pad > 0) fs.writeFileSync(path.join(tree, "padding.bin"), padding(pad));
  const archive = path.join(dir, ARCHIVE);
  execFileSync("tar", ["-czf", archive, "-C", tree, "."]);
  return fs.readFileSync(archive);
}

/** Random bytes, so gzip can't shrink the archive and its download takes a few chunks. */
function padding(bytes: number): Buffer {
  return randomBytes(bytes);
}

/**
 * A Node-shaped archive for `target`: one `node-v<version>-<target>/` folder, as nodejs.org
 * ships it, whose `bin/node` answers `--version` with the lock's version and runs anything else
 * on the Node running this fixture (and its npm): once it installs, orso puts its `bin` first on
 * the dev server's and `npm install`'s PATH.
 */
function buildNodeArchive(dir: string, version: string, target: Target, pad: Buffer): Buffer {
  const tree = path.join(dir, `fake-node-tree-${target}`);
  const top = `node-v${version}-${target}`;
  fs.rmSync(tree, { recursive: true, force: true });
  fs.mkdirSync(path.join(tree, top, "bin"), { recursive: true });
  fs.writeFileSync(
    path.join(tree, top, "bin/node"),
    [
      "#!/bin/sh",
      `if [ "$1" = "--version" ]; then echo "v${version}"; exit 0; fi`,
      `exec ${quote(process.execPath)} "$@"`,
      "",
    ].join("\n"),
    { mode: 0o755 },
  );
  // orso stages `bin/npm` and `bin/npx` to run these with `bin/node`; they hand over to the npm
  // of the Node running this fixture.
  const realNpmBin = runningNpmBin();
  fs.mkdirSync(path.join(tree, top, "lib/node_modules/npm/bin"), { recursive: true });
  for (const cli of ["npm-cli.js", "npx-cli.js"]) {
    fs.writeFileSync(
      path.join(tree, top, "lib/node_modules/npm/bin", cli),
      `require(${JSON.stringify(path.join(realNpmBin, cli))});\n`,
    );
  }
  fs.writeFileSync(path.join(tree, top, "padding.bin"), pad);
  const archive = path.join(dir, nodeArchive(target));
  // No macOS `._*` resource entries: the daemon wants the one top folder.
  execFileSync("tar", ["-czf", archive, "-C", tree, top], {
    env: { ...process.env, COPYFILE_DISABLE: "1" },
  });
  return fs.readFileSync(archive);
}

/**
 * The `bin` folder holding `npm-cli.js` for the Node running this fixture: beside it, as
 * nodejs.org and Homebrew lay it out, else wherever `npm` on PATH resolves to.
 */
function runningNpmBin(): string {
  const beside = path.resolve(path.dirname(process.execPath), "../lib/node_modules/npm/bin");
  if (fs.existsSync(path.join(beside, "npm-cli.js"))) return beside;
  const onPath = path.dirname(
    fs.realpathSync(execFileSync("/usr/bin/which", ["npm"], { encoding: "utf8" }).trim()),
  );
  if (fs.existsSync(path.join(onPath, "npm-cli.js"))) return onPath;
  throw new Error(`fake Node: no npm-cli.js beside ${process.execPath} or on PATH`);
}

/** Send `bytes` in 20 chunks spread over `ms`; at once when `ms` is 0. */
function send(res: http.ServerResponse, bytes: Buffer, ms: number) {
  res.writeHead(200, { "Content-Length": bytes.length });
  if (ms <= 0) {
    res.end(bytes);
    return;
  }
  const chunks = 20;
  const size = Math.ceil(bytes.length / chunks);
  let sent = 0;
  const tick = () => {
    if (res.destroyed) return;
    const next = bytes.subarray(sent, sent + size);
    sent += next.length;
    if (sent >= bytes.length) res.end(next);
    else {
      res.write(next);
      setTimeout(tick, ms / chunks);
    }
  };
  tick();
}

/** Serve a fake git archive (and, with `node`, a fake Node) and write the lock that pins it, in `dir`. */
export async function startFakeGit(dir: string, opts: FakeGitOptions = {}): Promise<FakeGit> {
  const log = path.join(dir, "fake-git.log");
  // A slow git is a bigger one too, so its progress moves in steps a spec can see.
  const bytes = buildArchive(dir, log, opts.gitServeMs ? 240 * 1024 : 0);
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
  const lockData = JSON.parse(fs.readFileSync(path.join(root, "agent-runtime.lock.json"), "utf8"));
  const nodeVersion: string = lockData.runtimes.node.version;
  const pad = padding(160 * 1024);
  const nodeBytes = new Map<Target, Buffer>(
    opts.node ? TARGETS.map((target) => [target, buildNodeArchive(dir, nodeVersion, target, pad)]) : [],
  );
  let holding = false;
  let broken = false;
  let downloads = 0;
  const held: (() => void)[] = [];
  const server = http.createServer((req, res) => {
    const node = TARGETS.find((target) => req.url === `/${nodeArchive(target)}`);
    if (node && nodeBytes.has(node)) {
      send(res, nodeBytes.get(node)!, opts.node?.serveMs ?? 0);
      return;
    }
    downloads += 1;
    if (broken) {
      broken = false;
      send(res, Buffer.from(bytes.map((b) => b ^ 0xff)), 0);
      return;
    }
    if (!holding) {
      send(res, bytes, opts.gitServeMs ?? 0);
      return;
    }
    const half = Math.floor(bytes.length / 2);
    res.writeHead(200, { "Content-Length": bytes.length });
    res.write(bytes.subarray(0, half));
    held.push(() => {
      if (!res.destroyed) res.end(bytes.subarray(half));
    });
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address() as AddressInfo;

  const artifact = {
    asset: ARCHIVE,
    url: `http://127.0.0.1:${port}/${ARCHIVE}`,
    assetSha256: createHash("sha256").update(bytes).digest("hex"),
    downloadBytes: bytes.length,
    installedBytes: bytes.length * 4,
    executable: "bin/git",
    stripComponents: 0,
    format: "tar.gz",
  };
  lockData.runtimes.git = {
    version: GIT_VERSION,
    artifacts: { "darwin-arm64": artifact, "darwin-x64": artifact },
  };
  if (nodeBytes.size) {
    const node = (target: Target) => {
      const archive = nodeBytes.get(target)!;
      return {
        asset: nodeArchive(target),
        url: `http://127.0.0.1:${port}/${nodeArchive(target)}`,
        assetSha256: createHash("sha256").update(archive).digest("hex"),
        downloadBytes: archive.length,
        installedBytes: archive.length * 4,
        executable: "bin/node",
        root: `node-v${nodeVersion}-${target}`,
        stripComponents: 1,
        format: "tar.gz",
      };
    };
    lockData.runtimes.node = {
      version: nodeVersion,
      artifacts: Object.fromEntries(TARGETS.map((target) => [target, node(target)])),
    };
  }
  const lock = path.join(dir, "agent-runtime.lock.json");
  fs.writeFileSync(lock, JSON.stringify(lockData, null, 2) + "\n");

  return {
    lock,
    log,
    sizes: { git: bytes.length, node: nodeBytes.get(SETUP_TARGET)?.length ?? null },
    calls: (repo) => {
      const folder = fs.realpathSync(repo);
      const text = fs.existsSync(log) ? fs.readFileSync(log, "utf8") : "";
      return text
        .split("\n")
        .filter(Boolean)
        .map((line) => line.split("\t"))
        .filter(([pwd]) => pwd === folder)
        .map(([, args]) => args ?? "");
    },
    hold: () => {
      holding = true;
    },
    release: () => {
      holding = false;
      for (const finish of held.splice(0)) finish();
    },
    breakNext: () => {
      broken = true;
    },
    downloads: () => downloads,
    close: () =>
      new Promise<void>((resolve) => {
        for (const finish of held.splice(0)) finish();
        // A slow download the daemon dropped must not keep the server open.
        server.closeAllConnections();
        server.close(() => resolve());
      }),
  };
}
