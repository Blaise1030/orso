// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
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

  // F1.6: always there, for organisation repositories.
  it("links to GitHub's new-repository form under the list, filled in, and says what to do there", async () => {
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
    const steps = testid("connect-github-create")!;
    expect(testid("repo-list")!.compareDocumentPosition(steps)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(steps.textContent).toContain("choose the organisation as its owner");
    expect(steps.textContent).toContain("without a README");
    expect(steps.textContent).toContain("give orso access");
    expect(steps.textContent).toContain("pick it above");
  });

  // F1.3: without orso's app (a custom OAuth app or gh), the new repo is listed with no access step.
  it("doesn't ask for an access step when there is no app to give access to", async () => {
    mountDialog(ADA);
    await flushPromises();
    const steps = testid("connect-github-create")?.textContent ?? "";
    expect(steps).toContain("pick it above");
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

const nameField = () => document.body.querySelector<HTMLInputElement>("input[name='repo-name']");
const privateBox = () => document.body.querySelector<HTMLButtonElement>("[role='checkbox']");
async function typeName(value: string) {
  expect(nameField(), "a repository name field").not.toBeNull();
  await new DOMWrapper(nameField()!).setValue(value);
}
/** Clicks the button, which has to be there. */
async function press(label: string) {
  expect(button(label), `a ${label} button`).toBeDefined();
  button(label)!.click();
  await flushPromises();
}
/** GitHub's own spelling of what was asked, as the daemon answers. */
const created = () => vi.fn(async (name: string, isPrivate: boolean) => ({ ...repo(`ada/${name}`), private: isPrivate }));
const refusal = (code: "CONFLICT" | "SANDBOX" | "GITHUB_ERR", status: number, message: string, reason?: string) =>
  vi.fn(async () => {
    throw new ApiError(code, message, status, { reason });
  });

/** Clicks Create repository, then Confirm. */
async function createAndConfirm() {
  await flushPromises();
  await press("Create repository");
  await press("Confirm");
}

// docs/specs/2026-12-25-create-github-repo.md, F1
describe("ConnectGithubDialog, Create repository", () => {
  it("F1.1: offers a repository named after the project id, private, above the list of existing ones", async () => {
    mountDialog(ADA);
    await flushPromises();
    expect(nameField()?.value).toBe("my-site");
    expect(privateBox()?.getAttribute("aria-checked")).toBe("true");
    expect(button("Create repository")?.disabled).toBe(false);
    expect(nameField()!.compareDocumentPosition(testid("repo-list")!)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  });

  it.each(["my site", "café", "", "..", "-site", "site.git", "a".repeat(101)])(
    "F1.2: refuses the name %j and says which characters are allowed",
    async (name) => {
      mountDialog(ADA);
      await flushPromises();
      const field = () => testid("connect-github-new")?.textContent ?? "";
      expect(field()).not.toContain("letters, digits");
      await typeName(name);
      expect(button("Create repository")?.disabled).toBe(true);
      expect(field()).toContain("letters, digits");
    },
  );

  it("F1.2: takes every character GitHub does", async () => {
    mountDialog(ADA);
    await flushPromises();
    await typeName("My_site.v2-final");
    expect(button("Create repository")?.disabled).toBe(false);
  });

  it("F1.3: says where the site goes, not that it goes live or has history, and creates nothing until Confirm", async () => {
    const createGithubRepo = created();
    const connectProject = linked(true);
    mountDialog(ADA, { createGithubRepo, connectProject });
    await flushPromises();
    await press("Create repository");
    const confirm = testid("connect-github-confirm")?.textContent ?? "";
    expect(confirm).toContain("uploaded to ada/my-site");
    expect(confirm).toContain("private");
    expect(confirm).not.toMatch(/\blive\b|online/i);
    expect(confirm).not.toContain("history");
    expect(createGithubRepo).not.toHaveBeenCalled();
    expect(connectProject).not.toHaveBeenCalled();
  });

  it("F1.3: says a repository that isn't private can be seen by anyone", async () => {
    mountDialog(ADA);
    await flushPromises();
    expect(privateBox(), "a Private checkbox").not.toBeNull();
    privateBox()!.click();
    await press("Create repository");
    const confirm = testid("connect-github-confirm")?.textContent ?? "";
    expect(confirm).toContain("public repository that anyone can see");
    expect(confirm).not.toContain("private");
  });

  it("F1.4: a second click on Confirm while the repository is being created makes no second one", async () => {
    let finish!: (r: GithubRepo) => void;
    const createGithubRepo = vi.fn(() => new Promise<GithubRepo>((r) => (finish = r)));
    const connectProject = linked(true);
    mountDialog(ADA, { createGithubRepo, connectProject });
    await createAndConfirm();
    expect(button("Confirm")?.disabled).toBe(true);
    button("Confirm")!.click();
    finish(repo("ada/my-site"));
    await flushPromises();
    expect(createGithubRepo).toHaveBeenCalledTimes(1);
    expect(connectProject).toHaveBeenCalledTimes(1);
  });

  it("F1.4: creates the repository as asked, uploads the site to the one GitHub made, and links to it", async () => {
    const createGithubRepo = vi.fn(async () => ({ ...repo("Ada/Shop"), private: false }));
    const connectProject = linked(true);
    mountDialog(ADA, { createGithubRepo, connectProject });
    await flushPromises();
    await typeName("shop");
    privateBox()!.click();
    await createAndConfirm();
    expect(createGithubRepo).toHaveBeenCalledExactlyOnceWith("shop", false);
    expect(connectProject).toHaveBeenCalledExactlyOnceWith("my-site", "Ada/Shop");
    expect(testid("connect-github-done")?.textContent).toContain("Your site is on GitHub");
    expect(document.body.querySelector("[data-testid='connect-github-done'] a")?.getAttribute("href")).toBe(
      "https://github.com/Ada/Shop",
    );
  });

  it("F1.5: a taken name returns to the name field, says so and points to the list; nothing is linked", async () => {
    const connectProject = linked(true);
    mountDialog(ADA, {
      createGithubRepo: refusal("CONFLICT", 409, "taken", "name_taken"),
      connectProject,
    });
    await createAndConfirm();
    const field = testid("connect-github-new")?.textContent ?? "";
    expect(field).toContain("You already have a repository named my-site");
    expect(field).toContain("search for it in the list");
    expect(nameField()?.value).toBe("my-site");
    await vi.waitFor(() => expect(document.activeElement).toBe(nameField()));
    expect(testid("repo-list")).not.toBeNull();
    expect(connectProject).not.toHaveBeenCalled();

    // Another name clears it.
    await typeName("my-site-2");
    expect(testid("connect-github-new")?.textContent).not.toContain("already have");
    expect(button("Create repository")?.disabled).toBe(false);
  });

  const approve = () =>
    [...document.body.querySelectorAll<HTMLAnchorElement>("a")].find((a) => a.textContent?.trim() === "Approve on GitHub");

  it("F1.6: refused for lack of permission, asks for it with Approve on GitHub and Create on GitHub, and Retry creates again", async () => {
    const createGithubRepo = vi
      .fn()
      .mockRejectedValueOnce(new ApiError("SANDBOX", "no", 403, { reason: "create_not_allowed" }))
      .mockImplementationOnce(created());
    const connectProject = linked(true);
    mountDialog(ADA, {
      createGithubRepo,
      connectProject,
      githubStatus: vi.fn(async () => ({
        configured: true,
        deviceFlow: true,
        source: "oauth",
        user: ADA,
        manageAccessUrl: "https://github.com/apps/projectorso/installations/new",
      })),
    });
    await createAndConfirm();
    expect(alertText()).toContain("orso needs your permission to create repositories");
    expect(approve()?.getAttribute("href")).toBe("https://github.com/apps/projectorso/installations/new");
    expect(approve()?.getAttribute("target")).toBe("_blank");
    expect(createLink()?.getAttribute("href")).toBe("https://github.com/new?name=my-site&owner=%40me&visibility=private");
    expect(connectProject).not.toHaveBeenCalled();

    await press("Retry");
    expect(createGithubRepo).toHaveBeenCalledTimes(2);
    expect(testid("connect-github-done")?.textContent).toContain("Your site is on GitHub");
  });

  it("F1.6: with no link to the app's settings, says who to ask and still offers Create on GitHub", async () => {
    mountDialog(ADA, { createGithubRepo: refusal("SANDBOX", 403, "no", "create_not_allowed") });
    await createAndConfirm();
    expect(alertText()).toContain("orso needs your permission to create repositories");
    expect(testid("connect-github-approve")?.textContent).toContain("Ask whoever set up orso's GitHub access");
    expect(approve()).toBeUndefined();
    expect(createLink()).toBeDefined();
  });

  it("F1.6: any other refusal is an ordinary error, with GitHub's words", async () => {
    mountDialog(ADA, { createGithubRepo: refusal("GITHUB_ERR", 502, "API rate limit exceeded") });
    await createAndConfirm();
    expect(alertText()).toContain("Couldn't create ada/my-site");
    expect(testid("connect-github-detail")?.textContent).toContain("API rate limit exceeded");
    expect(alertText()).not.toContain("permission");
    expect(createLink()).toBeUndefined();
  });

  const workflowRefused = () =>
    new ApiError("GIT_ERR", "orso needs your permission to upload this site's deploy workflow.", 500, {
      reason: "workflow_not_allowed",
    });

  it("F4.2: when GitHub refuses the deploy workflow, asks for permission with Approve on GitHub, and Retry uploads the site", async () => {
    const url = "https://github.com/apps/projectorso/installations/new";
    const connectProject = vi.fn().mockRejectedValueOnce(workflowRefused()).mockImplementationOnce(linked(true));
    mountDialog(ADA, {
      connectProject,
      githubStatus: vi.fn(async () => ({ configured: true, deviceFlow: true, source: "oauth", user: ADA, manageAccessUrl: url })),
    });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(alertText()).toBe("orso needs your permission to upload this site's deploy workflow.");
    const approve = [...document.body.querySelectorAll("a")].find((a) => a.textContent?.trim() === "Approve on GitHub");
    expect(approve?.getAttribute("href")).toBe(url);
    expect(approve?.getAttribute("target")).toBe("_blank");
    // The repository is there and linked: nothing to create or to choose again.
    expect(createLink()).toBeUndefined();
    expect(testid("connect-github-approve")!.textContent).not.toContain("create the repository");
    expect(testid("connect-github-approve")!.textContent).toContain("Your site is linked to ada/blog");
    expect(button("Back")).toBeUndefined();

    button("Retry")!.click();
    await flushPromises();
    expect(connectProject).toHaveBeenCalledTimes(2);
    expect(connectProject).toHaveBeenLastCalledWith("my-site", "ada/blog");
    expect(testid("connect-github-done")?.textContent).toContain("Your site is on GitHub");
  });

  it("F4.2: through gh or an OAuth App, shows GitHub's own words and nothing to approve", async () => {
    const said = "GitHub says: refusing to allow an OAuth App to create or update workflow";
    mountDialog(ADA, {
      connectProject: vi.fn().mockRejectedValue(new ApiError("GIT_ERR", said, 500, { reason: "push_failed" })),
      githubStatus: vi.fn(async () => ({ configured: true, deviceFlow: true, source: "oauth", user: ADA, manageAccessUrl: "https://github.com/x" })),
    });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(testid("connect-github-detail")?.textContent).toContain(said);
    expect(document.body.textContent).not.toContain("Approve on GitHub");
    expect(button("Retry"), "a Retry button").toBeDefined();
  });

  it("F4.2: with no link to the app's settings, says who to ask and still offers Retry", async () => {
    mountDialog(ADA, { connectProject: vi.fn().mockRejectedValue(workflowRefused()) });
    await pick("ada/blog");
    button("Confirm")!.click();
    await flushPromises();
    expect(alertText()).toBe("orso needs your permission to upload this site's deploy workflow.");
    expect(testid("connect-github-approve")?.textContent).toContain("Ask whoever set up orso's GitHub access");
    expect(document.body.textContent).not.toContain("Approve on GitHub");
    expect(button("Retry"), "a Retry button").toBeDefined();
  });

  it("F1.7: when linking or uploading failed, Retry connects the repository already made", async () => {
    // GitHub's own spelling, which Retry has to use.
    const createGithubRepo = vi.fn(async () => repo("Ada/My-Site"));
    const connectProject = vi
      .fn()
      .mockRejectedValueOnce(new ApiError("GIT_ERR", "remote rejected", 500, { reason: "push_failed" }))
      .mockImplementationOnce(linked(true));
    mountDialog(ADA, { createGithubRepo, connectProject });
    await createAndConfirm();
    expect(alertText()).toContain("linked to Ada/My-Site, but it wasn't uploaded");
    // The site is linked now, so another name would only leave a stray repository.
    expect(button("Back")).toBeUndefined();
    await press("Retry");
    expect(createGithubRepo).toHaveBeenCalledTimes(1);
    expect(connectProject).toHaveBeenCalledTimes(2);
    expect(connectProject).toHaveBeenLastCalledWith("my-site", "Ada/My-Site");
    expect(testid("connect-github-done")?.textContent).toContain("Your site is on GitHub");
  });

  it("F1.7: a refusal to link the repository just made still offers Retry, and says the repository exists", async () => {
    const createGithubRepo = created();
    const connectProject = vi
      .fn()
      .mockRejectedValueOnce(new ApiError("SANDBOX", "You can't upload to ada/my-site.", 403, { reason: "no_push_access" }))
      .mockImplementationOnce(linked(true));
    mountDialog(ADA, { createGithubRepo, connectProject });
    await createAndConfirm();
    expect(alertText()).toContain("ada/my-site was created");
    expect(button("Back")).toBeUndefined();
    await press("Retry");
    expect(createGithubRepo).toHaveBeenCalledTimes(1);
    expect(testid("connect-github-done")?.textContent).toContain("Your site is on GitHub");
  });

  it("Back from a refusal clears it, and another name creates that repository", async () => {
    const createGithubRepo = vi
      .fn()
      .mockRejectedValueOnce(new ApiError("GITHUB_ERR", "name is reserved", 502))
      .mockImplementationOnce(created());
    const connectProject = linked(true);
    mountDialog(ADA, { createGithubRepo, connectProject });
    await createAndConfirm();
    await press("Back");
    expect(testid("connect-github-new")?.textContent).not.toContain("Couldn't create");
    await typeName("bakery");
    await createAndConfirm();
    expect(createGithubRepo).toHaveBeenLastCalledWith("bakery", true);
    expect(connectProject).toHaveBeenCalledExactlyOnceWith("my-site", "ada/bakery");
  });

  it("says the new repository exists when the site turns out to be connected elsewhere", async () => {
    const connectProject = vi.fn(async () => {
      throw new ApiError("CONFLICT", "conflict", 409, { reason: "has_origin" });
    });
    mountDialog(ADA, { createGithubRepo: created(), connectProject });
    await createAndConfirm();
    expect(alertText()).toContain("ada/my-site was created");
    expect(alertText()).toContain("already connected somewhere else");
    expect(button("Back")).toBeUndefined();
  });

  it("uploads nothing until a second Confirm when GitHub made it under another account", async () => {
    const createGithubRepo = vi.fn(async () => repo("work/my-site"));
    const connectProject = linked(true);
    mountDialog(ADA, { createGithubRepo, connectProject });
    await createAndConfirm();
    expect(connectProject).not.toHaveBeenCalled();
    expect(testid("connect-github-confirm")?.textContent).toContain("work/my-site");
    expect(alertText()).toContain("work/my-site, not ada/my-site");
    await press("Confirm");
    expect(createGithubRepo).toHaveBeenCalledTimes(1);
    expect(connectProject).toHaveBeenCalledExactlyOnceWith("my-site", "work/my-site");
  });

  it("shows the sign-in step when the GitHub session ended meanwhile", async () => {
    const signedIn = { configured: true, deviceFlow: true, source: "oauth", user: ADA };
    const setup = { git: true, gh: false, githubSignedIn: true, providers: [], projectsDir: "/p" };
    const githubStatus = vi.fn(async () => signedIn as Record<string, unknown>);
    const setupStatus = vi.fn(async () => setup);
    mountDialog(ADA, {
      githubStatus,
      setupStatus,
      createGithubRepo: vi.fn(async () => {
        githubStatus.mockResolvedValue({ ...signedIn, source: null, user: null });
        setupStatus.mockResolvedValue({ ...setup, githubSignedIn: false });
        throw new ApiError("UNAUTH", "GitHub sign-in expired. Sign in again.", 401);
      }),
    });
    await createAndConfirm();
    expect(testid("github-guide")).not.toBeNull();
    expect(button("Confirm")).toBeUndefined();
  });
});
