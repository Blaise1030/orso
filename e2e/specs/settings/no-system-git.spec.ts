// A new user on a Mac with no developer tools goes from onboarding to an assistant commit, and
// no git but orso's own ever runs (issue #298, spec F1.7). On such a Mac `/usr/bin/git` is
// Apple's stand-in that pops up the developer tools install dialog, so any `git` found on `PATH`
// would show it. A tripwire `git` first on the daemon's `PATH` logs every call that finds git
// there; the managed git (the seam's fake, which logs and then runs the system git) is the only
// git that may run.
//
// What this spec can't see: a call to `/usr/bin/git` by its full path, and Apple's other
// stand-ins (`python3`, which this stub assistant itself runs on, `xcrun`, `make`, `cc`). The
// real clean-Mac run with the `qa-onboarding-sandbox` skill, where those can't start, covers them.
// Nor git that a process the daemon started (the dev server, the assistant) runs after the daemon
// stops; the clean-Mac run covers that too.
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { expect, test } from "@playwright/test";

import { repoRoot, startorso, type orsoEnv } from "../../fixtures/daemon";
import { openTasks } from "../../fixtures/orso";

let orso: orsoEnv;
let stopped = false;
let tripwireDir: string;
let tripwireLog: string;

test.beforeEach(async () => {
  const dir = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), "orso-tripwire-"));
  tripwireDir = dir;
  tripwireLog = path.join(dir, "tripwire-git.log");
  fs.mkdirSync(path.join(dir, "bin"));
  // Logs the call, then runs this machine's git, so the flow carries on and the log shows every
  // call that leaked rather than only the first.
  const systemGit = execFileSync("/usr/bin/which", ["git"], { encoding: "utf8" }).trim();
  fs.writeFileSync(
    path.join(dir, "bin", "git"),
    ["#!/bin/sh", `printf '%s\\t%s\\n' "$(pwd -P)" "$*" >> '${tripwireLog}'`, `exec '${systemGit}' "$@"`, ""].join(
      "\n",
    ),
    { mode: 0o755 },
  );
  stopped = false;
  const acp = path.join(repoRoot(), "e2e/fixtures/fake_acp.py");
  orso = await startorso({
    setup: { gitServeMs: 0, nodeServeMs: 0 },
    // The chat picker lists the assistants it knows; this stub takes Cursor's place, as in the
    // chat spec, so no real assistant on this machine runs.
    agents: { cursor: { command: ["python3", acp, "commit"], acp: ["python3", acp, "commit"] } },
    env: { PATH: `${path.join(dir, "bin")}:${process.env.PATH}` },
  });
});

test.afterEach(async () => {
  if (orso && !stopped) await orso.stop();
  fs.rmSync(tripwireDir, { recursive: true, force: true });
});

const tripwireCalls = () => (fs.existsSync(tripwireLog) ? fs.readFileSync(tripwireLog, "utf8") : "");

test("onboarding, the starter and an assistant commit never run a git from PATH", async ({ page }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);

  // Step 1 is GitHub: sign in with orso's own sign-in (the stub approves on its second poll).
  await expect(page.getByTestId("onboarding-step-github")).toHaveAttribute("data-active", "true");
  await page.getByTestId("onboarding-github-sign-in-button").click();

  // Onboarding step 2: the Site builder downloads Node and orso's git.
  await expect(page.getByTestId("onboarding-step-site")).toHaveAttribute("data-active", "true");
  await page.getByTestId("onboarding-site-primary").click();

  // Once it is ready the form moves on to step 3, the assistant, already set up here; step 4 is
  // skipped for the Projects screen.
  await expect(page.getByTestId("onboarding-step-assistant")).toHaveAttribute("data-active", "true");
  await page.getByTestId("onboarding-next").click();
  await page.getByTestId("onboarding-skip").click();

  // The Projects screen: create the starter site.
  await page.getByRole("button", { name: "New project…" }).click();
  await page.getByTestId("template-astro-starter").click();
  await page.getByPlaceholder("Project name").fill("My first site");
  // Only the starter is under test: no repository on GitHub.
  await page.getByRole("checkbox", { name: "Also create a private GitHub repository" }).uncheck();
  await page.getByRole("button", { name: "Create project" }).click();
  // Creating the starter runs its real `npm install`, which takes a while on a cold cache.
  await expect(page).toHaveURL(/\/p\//, { timeout: 120_000 });
  const projectId = decodeURIComponent(new URL(page.url()).pathname.split("/")[2]!);
  const projectDir = path.join(orso.tmp, "projects", projectId);

  // The starter ships its own orso.yml, so the preview starts with nothing to confirm.
  await expect(page.getByRole("status", { name: "Dev server ready" })).toBeVisible();
  await page.getByRole("button", { name: "Skip tour" }).click();

  // Edits go on a draft: start one, then ask the assistant for a change and a commit.
  await openTasks(page);
  await page.getByTestId("new-change").click();
  await expect(page.getByTestId("active-change")).toHaveText("New draft");
  await page.getByRole("button", { name: "Open assistant" }).click();
  await page.getByTestId("chat-agent").click();
  await page.locator("[data-testid='chat-model-item'][data-provider='cursor']").first().click();
  await expect(page.getByTestId("chat-agent")).toHaveAttribute("data-provider", "cursor");
  // An edit left uncommitted, so the turn ends with a checkpoint to save (its git runs too).
  // The starter used to leave orso's set-up files for this; it now ships them committed.
  fs.writeFileSync(path.join(projectDir, "draft.md"), "A draft the assistant leaves alone.\n");
  await page.getByTestId("chat-input").fill("Add a note and commit it");
  await page.getByTestId("chat-send").click();
  const panel = page.getByTestId("chat-panel");
  await expect(panel).toContainText("git commit exited 0");

  // After the turn the daemon asks the assistant for a checkpoint title, then saves the
  // checkpoint; only then has every git of this turn run.
  await expect(panel.getByText(/^Saved \d+ files?$/)).toBeVisible();
  // The assistant's one commit was made with orso's git.
  const commits = orso.git.calls(projectDir).filter((args) => args === "commit -m Add a note from the assistant");
  expect(commits).toHaveLength(1);
  // A stray `git` from the assistant's PATH would have reached the tripwire.
  await expect(panel).toContainText(path.join(tripwireDir, "bin", "git"));

  // Stop the daemon first, so the work it does after the turn (the checkpoint) is in the log too.
  stopped = true;
  await orso.stop();
  // No git from PATH ran at any point: not in onboarding, not for the starter, not for the
  // assistant, not after its turn.
  expect(tripwireCalls()).toBe("");
});
