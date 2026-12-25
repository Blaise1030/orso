import { execFileSync, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import {
  blockPushes,
  createBareRemote,
  createEmptyRemote,
  DEFAULT_REPO,
  refusePushes,
  remoteHooksConfig,
  WORKFLOW_REFUSAL,
} from "./bareRemote";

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

describe("refusePushes", () => {
  it("refuses a push with the given reason, as git words GitHub's refusals, until it is lifted", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "bare-remote-"));
    tmpDirs.push(root);
    const bare = createEmptyRemote(root, "ada/site");
    const src = path.join(root, "src");
    fs.mkdirSync(src);
    const env = { ...process.env, LC_ALL: "C", GIT_CONFIG_GLOBAL: remoteHooksConfig(root) };
    // As orso runs git: with hooks off.
    const git = (...args: string[]) =>
      spawnSync("git", ["-c", "user.name=E", "-c", "user.email=e@example.com", "-c", "core.hooksPath=/dev/null", ...args], {
        cwd: src,
        env,
        encoding: "utf8",
      });
    git("init", "-q", "-b", "main");
    git("commit", "-q", "--allow-empty", "-m", "site");
    git("remote", "add", "origin", `file://${bare}`);

    refusePushes(bare, WORKFLOW_REFUSAL);
    const refused = git("push", "-u", "origin", "main");
    expect(refused.status).toBe(1);
    expect(refused.stderr).toContain(
      "\n ! [remote rejected] main -> main (refusing to allow a GitHub App to create or update workflow `.github/workflows/deploy.yml` without `workflows` permission)\n",
    );
    expect(execFileSync("git", ["-C", bare, "for-each-ref"], { encoding: "utf8" })).toBe("");

    refusePushes(bare, null);
    const pushed = git("push", "-u", "origin", "main");
    expect(pushed.status, pushed.stderr).toBe(0);
    expect(execFileSync("git", ["-C", bare, "rev-parse", "main"], { encoding: "utf8" }).trim()).toMatch(/^[0-9a-f]{40}$/);
  });
});
