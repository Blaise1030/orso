import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { fileURLToPath } from "node:url";

import { afterEach, describe, expect, it } from "vitest";

import { SETUP_TARGET, startFakeGit } from "./fakeGit";

const tmpDirs: string[] = [];

afterEach(() => {
  for (const d of tmpDirs.splice(0)) {
    fs.rmSync(d, { recursive: true, force: true });
  }
});

function tmp(prefix: string): string {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), prefix));
  tmpDirs.push(dir);
  return fs.realpathSync(dir);
}

describe("fakeGit", () => {
  it("serves the archive its lock pins, and the repo's other runtimes stay pinned", async () => {
    const git = await startFakeGit(tmp("fake-git-"));
    try {
      const lock = JSON.parse(fs.readFileSync(git.lock, "utf8"));
      const repoLock = JSON.parse(
        fs.readFileSync(path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../agent-runtime.lock.json"), "utf8"),
      );
      for (const target of ["darwin-arm64", "darwin-x64"]) {
        const artifact = lock.runtimes.git?.artifacts?.[target];
        expect(artifact, `git for ${target}`).toBeDefined();
        const res = await fetch(artifact.url);
        expect(res.status).toBe(200);
        const bytes = Buffer.from(await res.arrayBuffer());
        expect(createHash("sha256").update(bytes).digest("hex")).toBe(artifact.assetSha256);
        expect(bytes.length).toBe(artifact.downloadBytes);
        expect(artifact.executable).toBe("bin/git");
      }
      expect(lock.runtimes.node).toEqual(repoLock.runtimes.node);
      expect(lock.runtimes.opencode).toEqual(repoLock.runtimes.opencode);
    } finally {
      await git.close();
    }
  });

  it("packs a git that logs each call with its folder, then runs the system git", async () => {
    const git = await startFakeGit(tmp("fake-git-"));
    try {
      const lock = JSON.parse(fs.readFileSync(git.lock, "utf8"));
      const artifact = lock.runtimes.git?.artifacts?.["darwin-arm64"];
      expect(artifact, "git for darwin-arm64").toBeDefined();
      const res = await fetch(artifact.url);
      const unpacked = tmp("fake-git-unpacked-");
      const archive = path.join(unpacked, "git.tar.gz");
      fs.writeFileSync(archive, Buffer.from(await res.arrayBuffer()));
      execFileSync("tar", ["-xzf", archive, "-C", unpacked]);
      const repo = tmp("fake-git-repo-");

      execFileSync(path.join(unpacked, "bin/git"), ["init", "-q", "-b", "main"], { cwd: repo });

      expect(fs.existsSync(path.join(repo, ".git/HEAD"))).toBe(true);
      expect(git.calls(repo)).toEqual(["init -q -b main"]);
    } finally {
      await git.close();
    }
  });

  it("with `node`, pins a fake Node whose --version matches the lock and that runs the real Node, and serves it", async () => {
    const git = await startFakeGit(tmp("fake-git-"), { node: {} });
    try {
      const lock = JSON.parse(fs.readFileSync(git.lock, "utf8"));
      const node = lock.runtimes.node;
      const artifact = node.artifacts[SETUP_TARGET];
      const res = await fetch(artifact.url);
      const bytes = Buffer.from(await res.arrayBuffer());
      expect(createHash("sha256").update(bytes).digest("hex")).toBe(artifact.assetSha256);
      expect(bytes.length).toBe(artifact.downloadBytes);
      expect(git.sizes.node).toBe(bytes.length);

      const unpacked = tmp("fake-node-unpacked-");
      const archive = path.join(unpacked, "node.tar.gz");
      fs.writeFileSync(archive, bytes);
      execFileSync("tar", ["-xzf", archive, "-C", unpacked]);
      // One top folder, named as nodejs.org names it, and nothing else.
      expect(fs.readdirSync(unpacked).filter((name) => name !== "node.tar.gz")).toEqual([artifact.root]);
      const version = execFileSync(path.join(unpacked, artifact.root, artifact.executable), ["--version"], {
        encoding: "utf8",
      });
      expect(version.trim()).toBe(`v${node.version}`);
      // Once installed, orso puts this `bin` first on the dev server's and npm's PATH, so
      // anything else runs on this machine's real Node, as `npm install` and `astro dev` need.
      const ran = execFileSync(path.join(unpacked, artifact.root, artifact.executable), ["-e", "console.log(6 * 7)"], {
        encoding: "utf8",
      });
      expect(ran.trim()).toBe("42");
      // orso's `npm` wrapper runs `lib/node_modules/npm/bin/npm-cli.js` with this `node`.
      const npm = execFileSync(
        path.join(unpacked, artifact.root, artifact.executable),
        [path.join(unpacked, artifact.root, "lib/node_modules/npm/bin/npm-cli.js"), "--version"],
        { encoding: "utf8" },
      );
      expect(npm.trim()).toMatch(/^\d+\.\d+\.\d+$/);
    } finally {
      await git.close();
    }
  });

  it("serves git over `gitServeMs`, not all at once", async () => {
    const git = await startFakeGit(tmp("fake-git-"), { gitServeMs: 1_000 });
    try {
      const lock = JSON.parse(fs.readFileSync(git.lock, "utf8"));
      const started = Date.now();
      const res = await fetch(lock.runtimes.git.artifacts[SETUP_TARGET].url);
      const bytes = Buffer.from(await res.arrayBuffer());
      expect(Date.now() - started).toBeGreaterThanOrEqual(800);
      expect(bytes.length).toBe(git.sizes.git);
      expect(git.sizes.node).toBeNull();
    } finally {
      await git.close();
    }
  });

  it("holds a download halfway until released, so a spec can watch git download", async () => {
    const git = await startFakeGit(tmp("fake-git-"));
    try {
      const lock = JSON.parse(fs.readFileSync(git.lock, "utf8"));
      const artifact = lock.runtimes.git.artifacts["darwin-arm64"];
      git.hold();
      const res = await fetch(artifact.url);
      const reader = res.body!.getReader();
      const first = await reader.read();
      expect(first.value!.length).toBeLessThan(artifact.downloadBytes);
      const next = reader.read();
      const stalled = await Promise.race([
        next.then(() => "more"),
        new Promise((r) => setTimeout(() => r("held"), 300)),
      ]);
      expect(stalled).toBe("held");
      git.release();
      let received = first.value!.length;
      for (let chunk = await next; !chunk.done; chunk = await reader.read()) {
        received += chunk.value.length;
      }
      expect(received).toBe(artifact.downloadBytes);
    } finally {
      await git.close();
    }
  });

  it("serves one broken archive after breakNext, then the real one again", async () => {
    const git = await startFakeGit(tmp("fake-git-"));
    try {
      const lock = JSON.parse(fs.readFileSync(git.lock, "utf8"));
      const artifact = lock.runtimes.git.artifacts["darwin-arm64"];
      const sha = async () =>
        createHash("sha256").update(Buffer.from(await (await fetch(artifact.url)).arrayBuffer())).digest("hex");
      git.breakNext();
      expect(await sha()).not.toBe(artifact.assetSha256);
      expect(git.downloads()).toBe(1);
      expect(await sha()).toBe(artifact.assetSha256);
      expect(git.downloads()).toBe(2);
    } finally {
      await git.close();
    }
  });
});
