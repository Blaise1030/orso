import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { fileURLToPath } from "node:url";

import { afterEach, describe, expect, it } from "vitest";

import { startFakeGit } from "./fakeGit";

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
});
