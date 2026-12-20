// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { GithubRepo, GithubUser, Project } from "@/core/types";
import { createMemoryHistory, createRouter } from "vue-router";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() } }));

import { ApiError } from "@/core/api";

import ConnectGithubDialog from "./ConnectGithubDialog.vue";

const ADA: GithubUser = { login: "ada", id: 42, name: "Ada", avatarUrl: "a.png" };
// The id is not the name's slug, so a default taken from the name shows.
const SITE: Project = { id: "my-site", name: "Bakery", port: 4000, devserver: "ready", autoApprove: false, repo: null };
const repo = (fullName: string, canPush = true): GithubRepo => ({
  fullName,
  private: true,
  defaultBranch: "main",
  canPush,
  pushedAt: null,
});
const REPOS = [repo("ada/blog"), repo("acme/locked", false)];
const linked = (uploaded: boolean) =>
  vi.fn(async (id: string, r: string) => ({ project: { ...SITE, id, repo: r }, uploaded }));

let w: VueWrapper | undefined;
afterEach(() => {
  w?.unmount();
  w = undefined;
  document.body.innerHTML = "";
});

function mountDialog(user: GithubUser | null, api: Record<string, unknown> = {}, props: Record<string, unknown> = {}) {
  h.daemon = createFakeDaemon({
    githubStatus: vi.fn(async () => ({ configured: true, deviceFlow: true, source: user ? "oauth" : null, user })),
    setupStatus: vi.fn(async () => ({ git: true, gh: false, githubSignedIn: user !== null, providers: [], projectsDir: "/p" })),
    githubRepos: vi.fn(async () => REPOS),
    ...api,
  });
  setActivePinia(createPinia());
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: { template: "<div />" } }] });
  w = mount(ConnectGithubDialog, {
    props: { open: true, project: SITE, ...props },
    global: { plugins: [router] },
    attachTo: document.body,
  });
  return w;
}

const button = (label: string) =>
  [...document.body.querySelectorAll<HTMLButtonElement>("button")].find(
    (b) => b.textContent?.trim() === label || b.getAttribute("aria-label") === label,
  );
const testid = (id: string) => document.body.querySelector(`[data-testid='${id}']`);
const createLink = () =>
  [...document.body.querySelectorAll<HTMLAnchorElement>("a")].find((a) => a.textContent?.trim() === "Create on GitHub");
const alertText = () => document.body.querySelector("[role='dialog'] [role='alert']")?.textContent ?? "";

/** Picks `fullName` in the list and lands on the confirm step. */
async function pick(fullName: string) {
  await flushPromises();
  const use = button(`Use ${fullName}`);
  expect(use, `a Use button for ${fullName}`).toBeDefined();
  use!.click();
  await flushPromises();
}

describe("ConnectGithubDialog", () => {
  // F1.6
  it("signed out, shows the GitHub sign-in step and not the repo list", async () => {
    mountDialog(null);
    await flushPromises();
    expect(testid("github-guide")).not.toBeNull();
    expect(createLink()).toBeUndefined();
    expect(testid("repo-list")).toBeNull();
  });

  // F1.2, F1.3
  it("links to GitHub's new-repository form, filled in with the project id and private, and says what to do there", async () => {
    mountDialog(ADA, {
      githubStatus: vi.fn(async () => ({
        configured: true,
        deviceFlow: true,
        source: "oauth",
        user: ADA,
        manageAccessUrl: "https://github.com/apps/projectorso/installations/new",
      })),
    });
    await flushPromises();
    const link = createLink();
    expect(link?.getAttribute("href")).toBe("https://github.com/new?name=my-site&owner=%40me&visibility=private");
    expect(link?.getAttribute("target")).toBe("_blank");
    const steps = testid("connect-github-create")?.textContent ?? "";
    expect(steps).toContain("don't add a README");
    expect(steps).toContain("give orso access");
    expect(steps).toContain("pick it below");
  });

  // F1.3: without orso's app (a custom OAuth app or gh), the new repo is listed with no access step.
  it("doesn't ask for an access step when there is no app to give access to", async () => {
    mountDialog(ADA);
    await flushPromises();
    const steps = testid("connect-github-create")?.textContent ?? "";
    expect(steps).toContain("pick it below");
    expect(steps).not.toContain("give orso access");
  });

  // F2.1, F2.2
  it("lists only repos the writer can push to; a pick says where the site goes, links nothing until Confirm, then connects", async () => {
    const connectProject = linked(true);
    mountDialog(ADA, { connectProject });
    await flushPromises();
    expect(button("Use ada/blog")).toBeDefined();
    expect(button("Use acme/locked")).toBeUndefined();
    await pick("ada/blog");

    const confirm = testid("connect-github-confirm")?.textContent ?? "";
    expect(confirm).toContain("will be uploaded to GitHub as ada/blog");
    expect(confirm).toContain("this also puts your live site online");
    expect(confirm).toContain("If ada/blog already holds this site's history, nothing is uploaded or overwritten");
    expect(connectProject).not.toHaveBeenCalled();

    button("Confirm")!.click();
    await flushPromises();
    expect(connectProject).toHaveBeenCalledWith("my-site", "ada/blog");
    expect(testid("connect-github-done")?.textContent).toContain("Your site is on GitHub");
    const link = document.body.querySelector<HTMLAnchorElement>("[data-testid='connect-github-done'] a");
    expect(link?.getAttribute("href")).toBe("https://github.com/ada/blog");
  });

  // F2.3
  it("says the site is linked and nothing was uploaded when the repo already had its history", async () => {
    mountDialog(ADA, { connectProject: linked(false) });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    const done = testid("connect-github-done")?.textContent ?? "";
    expect(done).toContain("linked to");
    expect(done).toContain("Nothing was uploaded or overwritten");
    expect(done).not.toContain("Your site is on GitHub");
  });

  // F2.4
  it("says a repo with other files can't be used, and Back returns to the list to create one instead", async () => {
    const connectProject = vi.fn(async () => {
      throw new ApiError("CONFLICT", "ada/blog already has other files. Create a new repository on GitHub instead.", 409, {
        reason: "unrelated_history",
      });
    });
    mountDialog(ADA, { connectProject });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(alertText()).toContain("ada/blog already has other files");
    expect(testid("connect-github-done")).toBeNull();

    button("Back")!.click();
    await flushPromises();
    expect(createLink()).toBeDefined();
    expect(button("Use ada/blog")).toBeDefined();
    expect(alertText()).toBe("");
  });

  // F2.6
  it("says in the dialog that the site is already connected elsewhere when its origin points somewhere else", async () => {
    const connectProject = vi.fn(async () => {
      throw new ApiError("CONFLICT", "conflict", 409, { reason: "has_origin" });
    });
    mountDialog(ADA, { connectProject });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(alertText()).toContain("already connected somewhere else");
    expect(testid("connect-github-done")).toBeNull();
  });

  // F3.2, F3.3
  it("says the site is linked but wasn't uploaded, and Retry connects the same repo again", async () => {
    const connectProject = vi
      .fn()
      .mockRejectedValueOnce(
        new ApiError("GIT_ERR", "git push failed (exit status 1): remote rejected", 500, { reason: "push_failed" }),
      )
      .mockImplementationOnce(linked(true));
    mountDialog(ADA, { connectProject });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(alertText()).toContain("linked to ada/blog, but it wasn't uploaded");
    // Plain words lead; git's own output is only the detail underneath.
    expect(alertText()).not.toContain("exit status");
    expect(testid("connect-github-detail")?.textContent).toContain("remote rejected");
    expect(button("Confirm")).toBeUndefined();

    button("Retry")!.click();
    await flushPromises();
    expect(connectProject).toHaveBeenCalledTimes(2);
    expect(connectProject).toHaveBeenLastCalledWith("my-site", "ada/blog");
    expect(testid("connect-github-done")?.textContent).toContain("Your site is on GitHub");
  });

  // Spec § Terms: any failed connect names the repo and offers Retry (here: GitHub unreachable).
  it("names the repo and offers Retry when connecting fails for another reason", async () => {
    const connectProject = vi.fn(async () => {
      throw new ApiError("GIT_ERR", "git fetch failed: could not resolve host", 500);
    });
    mountDialog(ADA, { connectProject });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(alertText()).toContain("ada/blog");
    expect(alertText()).not.toContain("git fetch failed");
    expect(testid("connect-github-detail")?.textContent).toContain("could not resolve host");
    expect(button("Retry"), "a Retry button").toBeDefined();
    button("Retry")!.click();
    await flushPromises();
    expect(connectProject).toHaveBeenCalledTimes(2);
    expect(connectProject).toHaveBeenLastCalledWith("my-site", "ada/blog");
  });

  // F2.4 and other answers the request itself caused: trying again can't change them, so there
  // is no Retry; the daemon's own words are the error, and Back is the way on.
  it.each([
    ["the repo was refused", new ApiError("CONFLICT", "ada/blog already has other files.", 409, { reason: "unrelated_history" })],
    ["the site has no main to compare", new ApiError("BADREQ", "This site has no main branch to compare with ada/blog.", 400)],
  ])("offers no Retry when %s", async (_, err) => {
    const connectProject = vi.fn(async () => {
      throw err;
    });
    mountDialog(ADA, { connectProject });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(alertText()).toContain(err.message);
    expect(button("Retry")).toBeUndefined();
    expect(button("Back")).toBeDefined();
  });

  // Retry can't start a second connect while one runs.
  it("disables Retry while connecting", async () => {
    let finish!: (r: { project: Project; uploaded: boolean }) => void;
    const connectProject = vi
      .fn()
      .mockRejectedValueOnce(new ApiError("GIT_ERR", "push failed", 500, { reason: "push_failed" }))
      .mockImplementationOnce(() => new Promise((r) => (finish = r)));
    mountDialog(ADA, { connectProject });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(button("Retry"), "a Retry button").toBeDefined();
    button("Retry")!.click();
    await flushPromises();
    expect(button("Retry")?.disabled).toBe(true);
    button("Retry")!.click();
    finish({ project: { ...SITE, repo: "ada/blog" }, uploaded: true });
    await flushPromises();
    expect(connectProject).toHaveBeenCalledTimes(2);
  });

  // F4.2: opened from Share or Publish on a linked site that was never uploaded.
  it("with retryRepo, opens at the connect step for that repo, with the confirm wording and Retry", async () => {
    const connectProject = linked(true);
    mountDialog(ADA, { connectProject }, { project: { ...SITE, repo: "ada/blog" }, retryRepo: "ada/blog" });
    await flushPromises();
    expect(testid("repo-list")).toBeNull();
    expect(testid("connect-github-confirm")?.textContent).toContain("will be uploaded to GitHub as ada/blog");
    // Why it opened here instead of sharing: the same words as a failed upload.
    expect(alertText()).toContain("linked to ada/blog, but it wasn't uploaded");
    expect(button("Confirm")).toBeUndefined();
    expect(button("Retry"), "a Retry button").toBeDefined();
    // The site stays linked to ada/blog, so another repo would only be refused.
    expect(button("Back")).toBeUndefined();

    button("Retry")!.click();
    await flushPromises();
    expect(connectProject).toHaveBeenCalledWith("my-site", "ada/blog");
    expect(testid("connect-github-done")?.textContent).toContain("Your site is on GitHub");
  });

  // Confirm can't start a second connect while one runs.
  it("disables Confirm while connecting", async () => {
    let finish!: (r: { project: Project; uploaded: boolean }) => void;
    const connectProject = vi.fn(() => new Promise((r) => (finish = r)));
    mountDialog(ADA, { connectProject });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(button("Confirm")?.disabled).toBe(true);
    button("Confirm")!.click();
    finish({ project: { ...SITE, repo: "ada/blog" }, uploaded: true });
    await flushPromises();
    expect(connectProject).toHaveBeenCalledTimes(1);
  });
});
