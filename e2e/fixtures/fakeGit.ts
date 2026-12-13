/**
 * A fake managed git for the e2e daemon (docs/plans/2026-12-13-managed-git.md, "Test seam").
 *
 * On a Mac the daemon downloads its own git when it starts. Specs must not fetch the real one
 * from GitHub, so `startorso()` points `ORSO_RUNTIME_LOCK` at a copy of the repo's lock whose
 * `git` entry is this archive, served from a local port. The archive's `bin/git` logs each call
 * (`pwd -P`, then the arguments) and runs the system git, so a spec can check which git ran.
 */
import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import type { AddressInfo } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";

const GIT_VERSION = "2.56.1";
const ARCHIVE = "fake-git.tar.gz";

export type FakeGit = {
  /** Runtime lock for `ORSO_RUNTIME_LOCK`: the repo's lock, with `git` pointing here. */
  lock: string;
  /** Where the fake git logs each call. */
  log: string;
  /** The arguments of each call made with `repo` as the working folder, oldest first. */
  calls: (repo: string) => string[];
  close: () => Promise<void>;
};

function systemGit(): string {
  return execFileSync("/usr/bin/which", ["git"], { encoding: "utf8" }).trim();
}

function quote(value: string): string {
  return `'${value.replaceAll("'", `'\\''`)}'`;
}

/** A dugite-native-shaped archive (`./bin/git`, `./etc/gitconfig`, templates). */
function buildArchive(dir: string, log: string): Buffer {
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
  const archive = path.join(dir, ARCHIVE);
  execFileSync("tar", ["-czf", archive, "-C", tree, "."]);
  return fs.readFileSync(archive);
}

/** Serve a fake git archive and write the lock that pins it, in `dir`. */
export async function startFakeGit(dir: string): Promise<FakeGit> {
  const log = path.join(dir, "fake-git.log");
  const bytes = buildArchive(dir, log);
  const server = http.createServer((_req, res) => {
    res.writeHead(200, { "Content-Length": bytes.length });
    res.end(bytes);
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address() as AddressInfo;

  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
  const lockData = JSON.parse(fs.readFileSync(path.join(root, "agent-runtime.lock.json"), "utf8"));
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
  const lock = path.join(dir, "agent-runtime.lock.json");
  fs.writeFileSync(lock, JSON.stringify(lockData, null, 2) + "\n");

  return {
    lock,
    log,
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
    close: () => new Promise<void>((resolve) => server.close(() => resolve())),
  };
}
