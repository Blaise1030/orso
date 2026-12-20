import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import { blockPushes, createBareRemote, createEmptyRemote, DEFAULT_REPO } from "./bareRemote";

const tmpDirs: string[] = [];

afterEach(() => {
  for (const d of tmpDirs.splice(0)) {
    fs.rmSync(d, { recursive: true, force: true });
  }
});

describe("bareRemote", () => {
  it("creates a bare remote with a seeded main branch", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "bare-remote-"));
    tmpDirs.push(root);
    const bare = createBareRemote(root, DEFAULT_REPO);
    expect(fs.existsSync(bare)).toBe(true);
    const head = execFileSync("git", ["-C", bare, "rev-parse", "main"], { encoding: "utf8" }).trim();
    expect(head).toMatch(/^[0-9a-f]{40}$/);
    const tree = execFileSync("git", ["-C", bare, "ls-tree", "-r", "main", "--name-only"], {
      encoding: "utf8",
    });
    expect(tree).toContain("package.json");
    expect(tree).toContain(".gitignore");
  });
});

describe("blockPushes", () => {
  it("makes a push to an empty remote fail until it is unblocked", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "bare-remote-"));
    tmpDirs.push(root);
    const bare = createEmptyRemote(root, "ada/site");
    const src = path.join(root, "src");
    fs.mkdirSync(src);
    const git = (...args: string[]) =>
      execFileSync("git", ["-c", "user.name=E", "-c", "user.email=e@example.com", "-c", "core.hooksPath=/dev/null", ...args], {
        cwd: src,
        stdio: "pipe",
      });
    git("init", "-q", "-b", "main");
    git("commit", "-q", "--allow-empty", "-m", "site");

    blockPushes(bare, true);
    expect(() => git("push", "-q", bare, "main")).toThrow();
    blockPushes(bare, false);
    git("push", "-q", bare, "main");
    expect(execFileSync("git", ["-C", bare, "rev-parse", "main"], { encoding: "utf8" }).trim()).toMatch(/^[0-9a-f]{40}$/);
  });
});
