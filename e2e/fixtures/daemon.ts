import { execFileSync, spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import readline from "node:readline";
import { fileURLToPath } from "node:url";

import { createBareRemote, createTemplateRemote, DEFAULT_REPO, fileGitUrl } from "./bareRemote";
import { SETUP_TARGET, startFakeGit, type FakeGit } from "./fakeGit";
import { startGithubStub, type GitCommit } from "./githubStub";

export const E2E_TOKEN = "a".repeat(64);
/** The stream-json turn the e2e `cursor` agent replays (after appending to `notes.md`). */
export const CURSOR_TURN_FIXTURE = "e2e/fixtures/chat/cursor-turn.jsonl";

export type orsoEnv = {
  origin: string;
  token: string;
  projectId: string;
  projectDir: string;
  bareRemote: string;
  tmp: string;
  /** The daemon's managed git (a fake that logs each call, then runs the system git). */
  git: Pick<FakeGit, "log" | "calls" | "sizes" | "hold" | "release" | "breakNext" | "downloads">;
  /** GitHub API stub — inspect pulls POSTs / force error statuses. */
  github: {
    pullsPosts: () => import("./githubStub").PullsPost[];
    setPullsStatus: (status: number | null) => void;
    setPrStatus: (patch: import("./githubStub").PrStatusPatch) => void;
    /** Stub base URL (also the daemon's GitHub web URL). */
    baseUrl: string;
    setMainProtected: (isProtected: boolean) => void;
    protectionGets: () => number;
    adminProtectionGets: () => number;
    setMainRulesetRequiresPr: (requiresPr: boolean) => void;
    readyForReviewCalls: () => string[];
    mergeCalls: () => string[];
    /** Refuse every merge with this message, as GitHub would (null = merge). */
    setMergeRefusal: (message: string | null) => void;
    setGraphqlStatus: (status: number | null) => void;
    addReviewPr: (seed: import("./githubStub").ReviewPrSeed) => void;
    /** Close a seeded PR: gone from open listings, `closed` everywhere else. */
    closeReviewPr: (number: number) => void;
    /** Rename a PR the daemon opened, as an edit on GitHub. */
    renamePr: (number: number, title: string) => void;
    reviewPosts: () => import("./githubStub").ReviewPost[];
    commentPosts: () => { path: string; body: { body?: string } }[];
    /** Commits made through the stub's Git Data API (e.g. on `orso-review-assets`). */
    gitCommits: () => GitCommit[];
    branchTip: (branch: string) => string | null;
    /** Serve a deployed site's page from the stub, at `${baseUrl}/sites{path}`. */
    addSitePage: (path: string, html: string) => void;
    /** Replace what `GET /user/repos` lists; repos in `noPush` are listed without push access. */
    setRepos: (fullNames: string[], noPush?: string[]) => void;
  };
  /** Stop the daemon and start it again on the same folders and port. */
  restart: () => Promise<void>;
  stop: () => Promise<void>;
};

export function repoRoot(): string {
  return path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
}

/**
 * The daemon e2e runs: the Go binary `just build` (and `just test-affected --e2e`) writes. Set
 * `ORSO_BIN` (a path from the repo root, or absolute) to run another build.
 */
export function orsoBin(root = repoRoot(), bin = process.env.ORSO_BIN): string {
  return path.resolve(root, bin || "target/go/orso");
}

function fakeAcpPath(root = repoRoot()): string {
  return path.join(root, "e2e/fixtures/fake_acp.py");
}

export async function api(
  origin: string,
  token: string,
  method: string,
  uri: string,
  body?: unknown,
): Promise<Response> {
  return fetch(`${origin}${uri}`, {
    method,
    headers: {
      Authorization: `Bearer ${token}`,
      ...(body ? { "Content-Type": "application/json" } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
}

/** Start a change on the daemon (`POST /api/changes`). */
export async function createChange(
  env: Pick<orsoEnv, "origin" | "token" | "projectId">,
  title: string,
): Promise<void> {
  const res = await api(env.origin, env.token, "POST", "/api/changes", { project: env.projectId, title });
  if (!res.ok) throw new Error(`create change failed: ${res.status} ${await res.text()}`);
}

/**
 * Start a change the way the app's New change dialog does (`POST /api/changes`). Specs call
 * this directly so they do not depend on opening the UI dialog.
 */
export async function startChange(
  env: Pick<orsoEnv, "origin" | "token" | "projectId">,
  title: string,
  description?: string,
): Promise<{ branch: string; title: string }> {
  const res = await api(env.origin, env.token, "POST", "/api/changes", {
    project: env.projectId,
    title,
    ...(description ? { description } : {}),
  });
  if (!res.ok) throw new Error(`start change failed: ${await res.text()}`);
  return (await res.json()) as { branch: string; title: string };
}

export type ChangesUpdate = {
  mainUpdated: boolean;
  updated: { branch: string; title: string }[];
  conflicts: { branch: string; title: string }[];
  skipped?: { branch: string } | null;
};

/**
 * The daemon's Get latest. The app's Sync button hands this to the coding agent instead, so specs
 * call it here and reload the page, which opens any conflict it left.
 */
export async function getLatest(
  env: Pick<orsoEnv, "origin" | "token" | "projectId">,
): Promise<ChangesUpdate> {
  const res = await api(env.origin, env.token, "POST", "/api/changes/update", {
    project: env.projectId,
  });
  if (!res.ok) throw new Error(`get latest failed: ${await res.text()}`);
  return (await res.json()) as ChangesUpdate;
}

/**
 * Drive a fake ACP chat turn: create a chat with the `fake` agent, send `edit …`, wait for the
 * checkpoint the daemon saves when the turn ends.
 */
export async function chatCheckpoint(
  env: Pick<orsoEnv, "origin" | "token" | "projectId">,
  text = "edit the notes",
): Promise<void> {
  const checkpoints = async () => {
    const res = await api(
      env.origin,
      env.token,
      "GET",
      `/api/checkpoints?project=${encodeURIComponent(env.projectId)}`,
    );
    if (!res.ok) throw new Error(`checkpoints list failed: ${await res.text()}`);
    return (await res.json()) as { checkpoints: unknown[] };
  };
  const before = await checkpoints();

  const project = encodeURIComponent(env.projectId);
  const created = await api(env.origin, env.token, "POST", `/api/chat/${project}`, {
    provider: "fake",
  });
  if (!created.ok) throw new Error(`chat create failed: ${await created.text()}`);
  const { id } = (await created.json()) as { id: string };

  const sent = await api(env.origin, env.token, "POST", `/api/chat/${project}/${id}/message`, { text });
  if (!sent.ok) throw new Error(`chat message failed: ${await sent.text()}`);

  const deadline = Date.now() + 30_000;
  while (Date.now() < deadline) {
    const body = await checkpoints();
    if (body.checkpoints.length > before.checkpoints.length) return;
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error("timed out waiting for a checkpoint after the chat turn");
}

/**
 * Push a teammate's change to the bare remote as `refs/pull/<number>/head` (what GitHub keeps for
 * every PR): one commit on `main` that appends to `file`. Returns the commit's SHA.
 */
export function pushPullHead(
  env: Pick<orsoEnv, "bareRemote" | "tmp">,
  number: number,
  file: string,
  text: string,
): string {
  const work = fs.mkdtempSync(path.join(env.tmp, "pr-work-"));
  // Never signs or runs hooks, whatever the machine's git config says.
  const safe = ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"];
  const git = (...args: string[]) =>
    execFileSync(
      "git",
      [...safe, "-c", "user.name=Bob", "-c", "user.email=bob@example.com", ...args],
      { cwd: work, encoding: "utf8" },
    ).trim();
  execFileSync("git", [...safe, "clone", "-q", "--branch", "main", env.bareRemote, work]);
  fs.appendFileSync(path.join(work, file), text);
  git("add", "-A");
  git("commit", "-q", "-m", `Edit ${file}`);
  const sha = git("rev-parse", "HEAD");
  git("push", "-q", "origin", `HEAD:refs/pull/${number}/head`);
  return sha;
}

/**
 * On a Mac the daemon downloads its own git when it starts, and answers `git_not_ready` until it
 * is in. Wait for it (the fake archive is tiny); `git: null` means the daemon runs the system git.
 */
export async function waitForGit(origin: string, token: string): Promise<void> {
  const deadline = Date.now() + 60_000;
  let last: unknown = null;
  while (Date.now() < deadline) {
    const res = await api(origin, token, "GET", "/api/setup/runtimes");
    if (res.ok) {
      const { git } = (await res.json()) as { git?: { phase: string; message?: string | null } | null };
      last = git;
      if (!git || git.phase === "ready" || git.phase === "updateAvailable") return;
      if (git.phase === "downloadError") throw new Error(`managed git failed: ${git.message}`);
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(`timed out waiting for managed git: ${JSON.stringify(last)}`);
}

export async function signInAndClone(origin: string, token: string): Promise<string> {
  const device = await api(origin, token, "POST", "/api/github/device");
  if (!device.ok) throw new Error(`device start failed: ${await device.text()}`);

  let poll = await api(origin, token, "POST", "/api/github/device/poll");
  if (!poll.ok) throw new Error(`device poll failed: ${await poll.text()}`);
  let body = await poll.json();
  if (body.status === "pending") {
    poll = await api(origin, token, "POST", "/api/github/device/poll");
    body = await poll.json();
  }
  if (body.status !== "signedIn") {
    throw new Error(`expected signedIn, got ${JSON.stringify(body)}`);
  }

  const clone = await api(origin, token, "POST", "/api/github/clone", { repo: DEFAULT_REPO });
  if (!clone.ok) throw new Error(`clone failed: ${await clone.text()}`);
  const info = (await clone.json()) as { id: string };
  return info.id;
}

/** Options for the landing-page demo; e2e specs call `startorso()` with none. */
export type StartOptions = {
  /** Writes the repo's first commit instead of the stub site. */
  seed?: (dir: string) => void;
  /** Assistants to offer instead of the fake ones. */
  agents?: Record<string, { command: string[]; acp: string[] }>;
  /** The `orso` binary. Default: `ORSO_BIN`, else `target/go/orso`. */
  bin?: string;
  /** Extra environment for the daemon. */
  env?: Record<string, string>;
  /**
   * Open the project with managed git still downloading: after the clone, restart the daemon
   * with no git installed and don't wait for it. `held` holds the download halfway until
   * `env.git.release()`; `broken` serves one corrupted archive, so the download fails once.
   */
  gitDownload?: "held" | "broken";
  /**
   * First-run setup: managed git and a fake Node (the site builder) both missing, each served
   * over the given milliseconds, on a managed (macOS) target whatever the host. Startup doesn't
   * wait for git and clones no project (`projectId` and `projectDir` are empty), and the GitHub
   * CLI starts signed out.
   */
  setup?: { gitServeMs: number; nodeServeMs: number };
  /**
   * A folder with `projects/` and `prefs/` an earlier daemon wrote: start on a copy of it and
   * clone nothing (`projectId` and `projectDir` are empty).
   */
  data?: string;
};

/** Boot `orso serve` ({@link orsoBin}), stub GitHub, bare remote, fake CLI, and a cloned project. */
export async function startorso(opts: StartOptions = {}): Promise<orsoEnv> {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "orso-e2e-"));
  const projectsDir = path.join(tmp, "projects");
  const gitRoot = path.join(tmp, "git");
  fs.mkdirSync(projectsDir, { recursive: true });
  if (opts.data) {
    fs.cpSync(path.join(opts.data, "projects"), projectsDir, { recursive: true });
    fs.cpSync(path.join(opts.data, "prefs"), path.join(tmp, "prefs"), { recursive: true });
  }
  const bareRemote = createBareRemote(gitRoot, DEFAULT_REPO, opts.seed);
  // New projects download their template from orso's repo under the git URL.
  createTemplateRemote(gitRoot);
  // PRs report the branch's real tip in the bare remote, as GitHub does.
  const stub = await startGithubStub("cid", {
    headSha: (ref) => {
      try {
        return execFileSync("git", ["rev-parse", "--verify", "-q", `refs/heads/${ref}`], {
          cwd: bareRemote,
          encoding: "utf8",
        }).trim();
      } catch {
        return null;
      }
    },
    // A squash merge, as GitHub does by default: one commit with the PR's tree on top of main.
    merge: (ref, title) => {
      const git = (...args: string[]) =>
        execFileSync("git", ["-c", "user.name=GitHub", "-c", "user.email=noreply@github.com", "-c", "commit.gpgsign=false", ...args], {
          cwd: bareRemote,
          encoding: "utf8",
        }).trim();
      const sha = git("commit-tree", `refs/heads/${ref}^{tree}`, "-p", "refs/heads/main", "-m", title);
      git("update-ref", "refs/heads/main", sha);
      return sha;
    },
  });
  const gitUrl = fileGitUrl(gitRoot);
  const fakeGit = await startFakeGit(
    tmp,
    opts.setup && { gitServeMs: opts.setup.gitServeMs, node: { serveMs: opts.setup.nodeServeMs } },
  );

  const root = repoRoot();
  const agents = path.join(tmp, "agents.json");
  const acp = fakeAcpPath(root);
  fs.writeFileSync(
    agents,
    JSON.stringify(opts.agents ?? {
      fake: {
        command: ["python3", acp, "edit"],
        acp: ["python3", acp, "edit"],
      },
      "fake-sync": {
        command: ["python3", acp, "sync"],
        acp: ["python3", acp, "sync"],
      },
      "fake-screenshot": {
        command: ["python3", acp, "screenshot"],
        acp: ["python3", acp, "screenshot"],
      },
      "fake-garbage": {
        command: ["python3", acp, "garbage"],
        acp: ["python3", acp, "garbage"],
      },
      cursor: {
        command: ["python3", acp, "chat", path.join(root, CURSOR_TURN_FIXTURE)],
        acp: ["python3", acp, "chat", path.join(root, CURSOR_TURN_FIXTURE)],
      },
    }) + "\n",
  );

  const launch = (runtimeDir: string, port = "0") => {
    const child = spawn(
      orsoBin(root, opts.bin),
      [
        "serve",
        "--port",
        port,
        "--projects-dir",
        projectsDir,
        "--token",
        E2E_TOKEN,
        "--agents-config",
        agents,
      ],
      {
        cwd: root,
        env: {
          ...process.env,
          ORSO_GITHUB_CLIENT_ID: "cid",
          ORSO_GITHUB_API_URL: stub.baseUrl,
          // The stub changes state behind the daemon's back; skip the 15 s reuse.
          ORSO_GITHUB_CACHE_TTL_MS: "0",
          ORSO_GITHUB_WEB_URL: stub.baseUrl,
          ORSO_GITHUB_GIT_URL: gitUrl,
          // Pull request deployments are fixture servers on loopback, which a real one may not be.
          ORSO_PREVIEW_PRIVATE_DEPLOYMENTS: "1",
          // App-wide preferences (keybindings, rail order) live beside the runtime folder. Keep them
          // in this run's folder, so a spec never writes the machine's real ones or reads them back.
          ORSO_RUNTIME_DIR: runtimeDir,
          // Managed git comes from the local fake archive, never GitHub.
          ORSO_RUNTIME_LOCK: fakeGit.lock,
          // Signed out of the GitHub CLI, whatever this machine's account is: a spec signs in
          // through the stub's device flow, and a lost session must not fall back to real GitHub.
          GH_CONFIG_DIR: path.join(tmp, "gh"),
          // Managed git is macOS-only; force that target so these specs download it on any host.
          ...((opts.setup || opts.gitDownload) && {
            ORSO_RUNTIME_TARGET: SETUP_TARGET,
          }),
          ...opts.env,
        },
        stdio: ["ignore", "pipe", "pipe"],
      },
    );
    const daemon = { child, exited: null as number | null };
    child.on("exit", (code) => {
      daemon.exited = code;
      if (code !== null && code !== 0) {
        process.stderr.write(`orso exited ${code}\n`);
      }
    });

    const ready = new Promise<string>((resolve, reject) => {
      const onLine = (line: string) => {
        const m = line.match(/^orso ready: (https?:\/\/[^\s/]+(?::\d+)?)/);
        if (m) resolve(m[1]);
      };
      const rl = readline.createInterface({ input: child.stdout! });
      rl.on("line", onLine);
      child.stderr?.on("data", (b) => process.stderr.write(b));
      child.on("error", reject);
      child.on("exit", (code) => {
        if (code !== null && code !== 0) reject(new Error(`orso exited ${code}`));
      });
      setTimeout(() => reject(new Error("timed out waiting for orso ready")), 120_000);
    });
    return { daemon, ready };
  };

  /** Stop a daemon: SIGTERM, then SIGKILL after 10 s. `false` when it needed the SIGKILL. */
  const halt = async (daemon: { child: ReturnType<typeof spawn>; exited: number | null }) => {
    const exitedWithin = (ms: number) =>
      daemon.exited !== null
        ? Promise.resolve(true)
        : new Promise<boolean>((resolve) => {
            const timer = setTimeout(() => resolve(false), ms);
            daemon.child.once("exit", () => {
              clearTimeout(timer);
              resolve(true);
            });
          });
    if (daemon.exited !== null) return true;
    daemon.child.kill("SIGTERM");
    if (await exitedWithin(10_000)) return true;
    daemon.child.kill("SIGKILL");
    await exitedWithin(5_000);
    return false;
  };

  let runtimeDir = path.join(tmp, "prefs", "runtimes");
  let { daemon, ready } = launch(runtimeDir);
  let origin = await ready;
  let projectId = "";
  let projectDir = "";
  if (!opts.setup) await waitForGit(origin, E2E_TOKEN);
  if (!opts.setup && !opts.data) {
    projectId = await signInAndClone(origin, E2E_TOKEN);
    projectDir = path.join(projectsDir, projectId);
  }

  if (opts.gitDownload) {
    // The same projects, on a daemon whose runtime folder has no git yet.
    if (!(await halt(daemon))) throw new Error("orso did not exit within 10s of SIGTERM");
    if (opts.gitDownload === "held") fakeGit.hold();
    else fakeGit.breakNext();
    runtimeDir = path.join(tmp, "prefs-git-missing", "runtimes");
    ({ daemon, ready } = launch(runtimeDir));
    origin = await ready;
  }

  const env: orsoEnv = {
    origin,
    token: E2E_TOKEN,
    projectId,
    projectDir,
    bareRemote,
    tmp,
    git: {
      log: fakeGit.log,
      calls: fakeGit.calls,
      sizes: fakeGit.sizes,
      hold: fakeGit.hold,
      release: fakeGit.release,
      breakNext: fakeGit.breakNext,
      downloads: fakeGit.downloads,
    },
    github: {
      pullsPosts: () => stub.pullsPosts(),
      setPullsStatus: (status) => stub.setPullsStatus(status),
      setPrStatus: (patch) => stub.setPrStatus(patch),
      baseUrl: stub.baseUrl,
      setMainProtected: (isProtected) => stub.setMainProtected(isProtected),
      protectionGets: () => stub.protectionGets(),
      adminProtectionGets: () => stub.adminProtectionGets(),
      setMainRulesetRequiresPr: (requiresPr) => stub.setMainRulesetRequiresPr(requiresPr),
      readyForReviewCalls: () => stub.readyForReviewCalls(),
      mergeCalls: () => stub.mergeCalls(),
      setMergeRefusal: (message) => stub.setMergeRefusal(message),
      setGraphqlStatus: (status) => stub.setGraphqlStatus(status),
      addReviewPr: (seed) => stub.addReviewPr(seed),
      closeReviewPr: (number) => stub.closeReviewPr(number),
      renamePr: (number, title) => stub.renamePr(number, title),
      reviewPosts: () => stub.reviewPosts(),
      addSitePage: (path, html) => stub.addSitePage(path, html),
      setRepos: (fullNames, noPush) => stub.setRepos(fullNames, noPush),
      commentPosts: () => stub.commentPosts(),
      gitCommits: () => stub.gitCommits(),
      branchTip: (branch) => stub.branchTip(branch),
    },
    restart: async () => {
      if (!(await halt(daemon))) throw new Error("orso did not exit within 10s of SIGTERM");
      // The same port, as the app has: the page's saved state is per origin.
      ({ daemon, ready } = launch(runtimeDir, new URL(env.origin).port));
      env.origin = await ready;
    },
    stop: async () => {
      const timedOut = !(await halt(daemon));
      await stub.close();
      await fakeGit.close();
      // The daemon now waits for the git that work waiting on git.ready started (#313), which
      // is what used to write here after it had exited.
      fs.rmSync(tmp, { recursive: true, force: true });
      if (timedOut) throw new Error("orso did not exit within 10s of SIGTERM");
    },
  };
  return env;
}
