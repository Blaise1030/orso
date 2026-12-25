// @vitest-environment happy-dom
import { afterEach, describe, expect, it, type Mock, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createMemoryHistory, createRouter } from "vue-router";
import { ApiError } from "@/core/api";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { GithubRepo, GithubUser, Project, Template } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() } }));

import { toast } from "@/lib/toast";
import { useGithubStore } from "@/modules/github";
import NewProjectDialog from "./NewProjectDialog.vue";
import { useProjectsStore } from "./store";

const ASTRO: Template = { id: "astro-starter", name: "Astro", description: "A blog-ready Astro site.", framework: "astro" };
const created: Project = { id: "offline-site", name: "Offline Site", port: 4000, devserver: "starting", autoApprove: false, repo: null };
const DOWNLOAD_FAILED = "Couldn't download the astro-starter template. Check your connection and try again.";

let w: VueWrapper | undefined;
afterEach(() => {
  w?.unmount();
  w = undefined;
  vi.clearAllMocks();
});

const input = () => document.body.querySelector<HTMLInputElement>("input[aria-label='Project name']");
const alertText = () => document.body.querySelector("[role='dialog'] [role='alert']")?.textContent?.trim();

const createButton = () =>
  [...document.body.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.trim() === "Create project");

async function submit() {
  createButton()!.click();
  await flushPromises();
}

describe("NewProjectDialog", () => {
  // F4.3
  it("on a 502 GITHUB_ERR keeps the dialog open with the error and the name, and a retry creates the project", async () => {
    const createProject = vi
      .fn()
      .mockRejectedValueOnce(new ApiError("GITHUB_ERR", DOWNLOAD_FAILED, 502))
      .mockResolvedValueOnce(created);
    h.daemon = createFakeDaemon({ createProject });
    setActivePinia(createPinia());
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: { template: "<div />" } }] });
    w = mount(NewProjectDialog, {
      props: { open: true, template: ASTRO },
      attachTo: document.body,
      global: { plugins: [router] },
    });
    await flushPromises();

    input()!.value = "Offline Site";
    input()!.dispatchEvent(new Event("input"));
    await flushPromises();
    await submit();

    expect(alertText()).toBe(DOWNLOAD_FAILED);
    expect(w.emitted("update:open")).toBeUndefined();
    expect(w.emitted("created")).toBeUndefined();
    expect(input()!.value).toBe("Offline Site");
    expect(createButton()?.disabled).toBe(false);

    await submit();

    expect(createProject).toHaveBeenNthCalledWith(2, "Offline Site", "astro-starter");
    expect(w.emitted("created")).toEqual([[created]]);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });
});

const ADA: GithubUser = { login: "ada", id: 42, name: "Ada", avatarUrl: "a.png" };
const APP_URL = "https://github.com/apps/projectorso/installations/new";
const signedInAs = (user: GithubUser | null, manageAccessUrl?: string) => ({
  configured: true,
  deviceFlow: true,
  source: user ? "oauth" : null,
  user,
  manageAccessUrl,
});
const repo = (fullName: string): GithubRepo => ({ fullName, private: true, defaultBranch: "main", canPush: true, pushedAt: null });
const setup = { git: true, gh: false, providers: [], projectsDir: "/p" };
/** A call that stays unanswered until `resolve` or `reject`. */
function held<T>() {
  let resolve!: (v: T) => void;
  let reject!: (e: unknown) => void;
  const answer = new Promise<T>((res, rej) => ((resolve = res), (reject = rej)));
  return { answer, resolve, reject };
}

describe("NewProjectDialog, on GitHub", () => {
  // The id is not the name's slug, so a repository named after the name shows.
  const SITE: Project = { ...created, id: "bakery-2", name: "Bakery" };
  const linked = { project: { ...SITE, repo: "ada/bakery-2" }, uploaded: true };
  const refusedCreate = new ApiError("SANDBOX", "no", 403, { reason: "create_not_allowed" });
  const pushFailed = new ApiError("GIT_ERR", "remote rejected", 500, { reason: "push_failed" });
  let api: Record<"githubStatus" | "createProject" | "createGithubRepo" | "connectProject", Mock>;

  /** Opens the dialog as the gallery does, bound to its parent. */
  async function open(over: Partial<typeof api> = {}) {
    api = {
      githubStatus: vi.fn(async () => signedInAs(ADA)),
      createProject: vi.fn(async () => SITE),
      createGithubRepo: vi.fn(async (name: string) => repo(`ada/${name}`)),
      connectProject: vi.fn(async () => linked),
      ...over,
    };
    h.daemon = createFakeDaemon({
      ...api,
      // As the daemon does, from the same sign-in as the status.
      setupStatus: vi.fn(async () => ({ ...setup, githubSignedIn: ((await api.githubStatus()) as { user: unknown }).user !== null })),
    });
    setActivePinia(createPinia());
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: { template: "<div />" } }] });
    const wrapper = mount(NewProjectDialog, {
      props: { open: true, template: ASTRO, "onUpdate:open": (v: boolean) => wrapper.setProps({ open: v }) },
      attachTo: document.body,
      global: { plugins: [router] },
    });
    w = wrapper;
    await flushPromises();
    return wrapper;
  }

  const box = () => document.body.querySelector<HTMLButtonElement>("[role='dialog'] [role='checkbox']");
  const dialogText = () => document.body.querySelector("[role='dialog']")?.textContent ?? "";
  const button = (label: string) =>
    [...document.body.querySelectorAll<HTMLButtonElement>("[role='dialog'] button")].find((b) => b.textContent?.trim() === label);
  const approve = () =>
    [...document.body.querySelectorAll<HTMLAnchorElement>("a")].find((a) => a.textContent?.trim() === "Approve on GitHub");
  async function press(label: string) {
    expect(button(label), `button "${label}"`).toBeDefined();
    button(label)!.click();
    await flushPromises();
  }
  async function create(name = "Bakery") {
    input()!.value = name;
    input()!.dispatchEvent(new Event("input"));
    await flushPromises();
    await press("Create project");
  }

  it("F2.1: signed in, offers a private repository, ticked, and says the site is uploaded there", async () => {
    await open();
    expect(dialogText()).toContain("Also create a private GitHub repository");
    expect(box()?.getAttribute("aria-checked")).toBe("true");
    expect(dialogText()).toContain("Your site is uploaded there");
    expect(dialogText()).toContain("ada");
  });

  it.each([
    ["nobody is signed in", async () => signedInAs(null)],
    ["the sign-in can't be confirmed", async () => Promise.reject(new ApiError("UNKNOWN", "offline", 0))],
    ["the sign-in hasn't been confirmed yet", () => new Promise(() => {})],
  ])("F2.2: when %s, shows no checkbox and only creates the site", async (_, githubStatus) => {
    const d = await open({ githubStatus: vi.fn(githubStatus) });
    expect(box()).toBeNull();
    await create();
    expect(api.createProject).toHaveBeenCalledExactlyOnceWith("Bakery", "astro-starter");
    expect(api.createGithubRepo).not.toHaveBeenCalled();
    expect(api.connectProject).not.toHaveBeenCalled();
    expect(d.emitted("created")).toEqual([[SITE]]);
  });

  it("F2.2: hides the checkbox when a sign-in known before can't be confirmed again", async () => {
    const d = await open();
    expect(box()).not.toBeNull();
    await d.setProps({ open: false });
    api.githubStatus.mockRejectedValue(new ApiError("UNKNOWN", "offline", 0));
    await d.setProps({ open: true });
    await flushPromises();
    expect(box()).toBeNull();
    await create();
    expect(api.createGithubRepo).not.toHaveBeenCalled();
  });

  it("F2.3: creates the site, then the repository named after its id, then uploads, says which runs, and opens the site last", async () => {
    const site = held<Project>();
    const made = held<GithubRepo>();
    const upload = held<typeof linked>();
    const d = await open({
      createProject: vi.fn(() => site.answer),
      createGithubRepo: vi.fn(() => made.answer),
      connectProject: vi.fn(() => upload.answer),
    });
    await create();
    expect(button("Creating site…")?.disabled).toBe(true);
    expect(api.createGithubRepo).not.toHaveBeenCalled();

    site.resolve(SITE);
    await flushPromises();
    expect(button("Creating repository…")?.disabled).toBe(true);
    expect(api.createGithubRepo).toHaveBeenCalledExactlyOnceWith("bakery-2", true);
    expect(api.connectProject).not.toHaveBeenCalled();

    // GitHub's own spelling is the one to connect.
    made.resolve(repo("Ada/bakery-2"));
    await flushPromises();
    expect(button("Uploading…")?.disabled).toBe(true);
    expect(api.connectProject).toHaveBeenCalledExactlyOnceWith("bakery-2", "Ada/bakery-2");
    expect(d.emitted("created")).toBeUndefined();

    upload.resolve({ project: { ...SITE, repo: "Ada/bakery-2" }, uploaded: true });
    await flushPromises();
    expect(d.emitted("created")).toEqual([[SITE]]);
    expect(d.props("open")).toBe(false);
    expect(useProjectsStore().projects.find((p) => p.id === "bakery-2")?.repo).toBe("Ada/bakery-2");
  });

  it("F2.4: unticked, only creates the site", async () => {
    const d = await open();
    expect(box(), "the GitHub checkbox").not.toBeNull();
    box()!.click();
    await create();
    expect(api.createGithubRepo).not.toHaveBeenCalled();
    expect(api.connectProject).not.toHaveBeenCalled();
    expect(d.emitted("created")).toEqual([[SITE]]);
    expect(d.props("open")).toBe(false);
  });

  it("F2.5: refused for lack of permission, says the site was created, and Retry creates only the repository again", async () => {
    const createGithubRepo = vi
      .fn()
      .mockRejectedValueOnce(refusedCreate)
      .mockImplementationOnce(async () => repo("ada/bakery-2"));
    const d = await open({ githubStatus: vi.fn(async () => signedInAs(ADA, APP_URL)), createGithubRepo });
    await create();
    expect(dialogText()).toContain("Bakery was created, but it isn't on GitHub.");
    expect(alertText()).toContain("orso needs your permission to create repositories");
    expect(approve()?.getAttribute("href")).toBe(APP_URL);
    expect(button("Open site")).toBeDefined();
    expect(d.emitted("created")).toBeUndefined();
    expect(api.connectProject).not.toHaveBeenCalled();

    await press("Retry");
    expect(api.createProject).toHaveBeenCalledTimes(1);
    expect(createGithubRepo).toHaveBeenCalledTimes(2);
    expect(api.connectProject).toHaveBeenCalledExactlyOnceWith("bakery-2", "ada/bakery-2");
    expect(d.emitted("created")).toEqual([[SITE]]);
    expect(d.props("open")).toBe(false);
  });

  it("F2.5: when the upload failed, says why, and Retry only uploads again", async () => {
    const connectProject = vi.fn().mockRejectedValueOnce(pushFailed).mockResolvedValueOnce(linked);
    // There is a page to approve on, so only the reason keeps it away.
    const d = await open({ githubStatus: vi.fn(async () => signedInAs(ADA, APP_URL)), connectProject });
    await create();
    expect(dialogText()).toContain("Bakery was created, but it isn't on GitHub.");
    expect(alertText()).toContain("linked to ada/bakery-2, but it wasn't uploaded");
    expect(dialogText()).toContain("remote rejected");
    expect(approve()).toBeUndefined();

    await press("Retry");
    expect(api.createProject).toHaveBeenCalledTimes(1);
    expect(api.createGithubRepo).toHaveBeenCalledTimes(1);
    expect(connectProject).toHaveBeenCalledTimes(2);
    expect(d.emitted("created")).toEqual([[SITE]]);
  });

  it("F2.5: when GitHub refuses the deploy workflow, asks for that permission, and Retry only uploads again", async () => {
    const connectProject = vi
      .fn()
      .mockRejectedValueOnce(
        new ApiError("GIT_ERR", "orso needs your permission to upload this site's deploy workflow.", 500, {
          reason: "workflow_not_allowed",
        }),
      )
      .mockResolvedValueOnce(linked);
    await open({ githubStatus: vi.fn(async () => signedInAs(ADA, APP_URL)), connectProject });
    await create();
    expect(alertText()).toBe("orso needs your permission to upload this site's deploy workflow.");
    expect(approve()?.getAttribute("href")).toBe(APP_URL);
    expect(button("Open site")).toBeDefined();
    await press("Retry");
    expect(api.createProject).toHaveBeenCalledTimes(1);
    expect(api.createGithubRepo).toHaveBeenCalledTimes(1);
    expect(connectProject).toHaveBeenCalledTimes(2);
  });

  it("F2.5: when the name is taken on GitHub, connects nothing and says how to go on", async () => {
    const d = await open({
      createGithubRepo: vi.fn().mockRejectedValue(new ApiError("CONFLICT", "taken", 409, { reason: "name_taken" })),
    });
    await create();
    expect(alertText()).toBe("You already have a repository named bakery-2.");
    expect(dialogText()).toContain("Connect to GitHub");
    expect(api.connectProject).not.toHaveBeenCalled();
    await press("Open site");
    expect(d.emitted("created")).toEqual([[SITE]]);
    expect(api.connectProject).not.toHaveBeenCalled();
  });

  it("F2.5: when the GitHub sign-in ended meanwhile, asks for it, and still offers Open site", async () => {
    const d = await open();
    api.createGithubRepo.mockImplementation(async () => {
      api.githubStatus.mockResolvedValue(signedInAs(null));
      throw new ApiError("UNAUTH", "GitHub sign-in expired. Sign in again.", 401);
    });
    await create();
    expect(dialogText()).toContain("Bakery was created, but it isn't on GitHub.");
    expect(document.body.querySelector("[data-testid='github-guide']")).not.toBeNull();
    expect(button("Open site")).toBeDefined();
    // Nothing to retry until then.
    expect(button("Retry")).toBeUndefined();

    api.githubStatus.mockResolvedValue(signedInAs(ADA));
    api.createGithubRepo.mockImplementation(async (name: string) => repo(`ada/${name}`));
    await useGithubStore().load();
    await flushPromises();
    await press("Retry");
    expect(api.createProject).toHaveBeenCalledTimes(1);
    expect(api.connectProject).toHaveBeenCalledExactlyOnceWith("bakery-2", "ada/bakery-2");
    expect(d.emitted("created")).toEqual([[SITE]]);
  });

  it("F2.5: any other refusal is an ordinary error, with GitHub's words and Retry", async () => {
    await open({
      githubStatus: vi.fn(async () => signedInAs(ADA, APP_URL)),
      createGithubRepo: vi.fn().mockRejectedValue(new ApiError("GITHUB_ERR", "API rate limit exceeded", 502)),
    });
    await create();
    expect(alertText()).toBe("Couldn't create ada/bakery-2.");
    expect(dialogText()).toContain("API rate limit exceeded");
    expect(approve()).toBeUndefined();
    expect(button("Retry")).toBeDefined();
    expect(button("Open site")).toBeDefined();
  });

  it("F2.5: a second click on Retry while the repository is being created makes no second one", async () => {
    const made = held<GithubRepo>();
    const createGithubRepo = vi.fn().mockRejectedValueOnce(refusedCreate).mockImplementation(() => made.answer);
    await open({ createGithubRepo });
    await create();
    expect(button("Retry"), "a Retry button").toBeDefined();
    const retry = button("Retry")!;
    retry.click();
    retry.click();
    await flushPromises();
    retry.click();
    made.resolve(repo("ada/bakery-2"));
    await flushPromises();
    expect(createGithubRepo).toHaveBeenCalledTimes(2);
    expect(api.connectProject).toHaveBeenCalledTimes(1);
  });

  it("uploads nothing until Confirm when GitHub made the repository under another account", async () => {
    const d = await open({ createGithubRepo: vi.fn(async () => repo("work/bakery-2")) });
    await create();
    expect(api.connectProject).not.toHaveBeenCalled();
    expect(alertText() ?? "").toContain("work/bakery-2, not ada/bakery-2");
    await press("Confirm");
    expect(api.createGithubRepo).toHaveBeenCalledTimes(1);
    expect(api.connectProject).toHaveBeenCalledExactlyOnceWith("bakery-2", "work/bakery-2");
    expect(d.emitted("created")).toEqual([[SITE]]);
  });

  it("F2.6: when creating the site fails, creates no repository and shows the error", async () => {
    const d = await open({ createProject: vi.fn().mockRejectedValue(new ApiError("GITHUB_ERR", DOWNLOAD_FAILED, 502)) });
    await create();
    expect(alertText()).toBe(DOWNLOAD_FAILED);
    expect(dialogText()).not.toContain("was created");
    expect(box()?.getAttribute("aria-checked")).toBe("true");
    expect(button("Create project")?.disabled).toBe(false);
    expect(api.createGithubRepo).not.toHaveBeenCalled();
    expect(d.emitted("created")).toBeUndefined();
  });

  it.each([
    ["Open site", () => press("Open site")],
    [
      "the dialog's close button",
      () => {
        document.body.querySelector<HTMLButtonElement>("[role='dialog'] button[aria-label='Close']")!.click();
        return flushPromises();
      },
    ],
    [
      "Escape",
      () => {
        document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
        return flushPromises();
      },
    ],
  ])("F2.8: %s after a failed step opens the site, once, and leaves it to Connect to GitHub", async (_, leave) => {
    const d = await open({ createGithubRepo: vi.fn().mockRejectedValue(refusedCreate) });
    await create();
    expect(d.emitted("created")).toBeUndefined();
    await leave();
    expect(d.emitted("created")).toEqual([[SITE]]);
    expect(d.props("open")).toBe(false);
    // The projects list offers Connect to GitHub for a site without a repository.
    expect(useProjectsStore().projects).toEqual([SITE]);
  });

  it("F2.8: after a failed upload, Open site keeps the link, so the upload can be retried later", async () => {
    await open({ connectProject: vi.fn().mockRejectedValue(pushFailed) });
    await create();
    await press("Open site");
    expect(useProjectsStore().projects[0]?.repo).toBe("ada/bakery-2");
  });

  it("closed while the repository is being created, opens the site at once and finishes that site only", async () => {
    const made = held<GithubRepo>();
    const d = await open({ createGithubRepo: vi.fn(() => made.answer) });
    await create();
    await press("Open site");
    expect(d.emitted("created")).toEqual([[SITE]]);

    // Opened again for another site before GitHub answers.
    await d.setProps({ open: true });
    await flushPromises();
    expect(input()?.value).toBe("");
    made.resolve(repo("ada/bakery-2"));
    await flushPromises();
    expect(api.connectProject).toHaveBeenCalledExactlyOnceWith("bakery-2", "ada/bakery-2");
    expect(d.props("open")).toBe(true);
    expect(d.emitted("created")).toHaveLength(1);

    const second: Project = { ...SITE, id: "second", name: "Second" };
    api.createProject.mockResolvedValue(second);
    api.createGithubRepo.mockImplementation(async (name: string) => repo(`ada/${name}`));
    await create("Second");
    expect(api.createGithubRepo).toHaveBeenLastCalledWith("second", true);
    expect(api.connectProject).toHaveBeenLastCalledWith("second", "ada/second");
    expect(d.emitted("created")).toEqual([[SITE], [second]]);
  });

  it("closed while uploading, says so when the upload then fails", async () => {
    const upload = held<typeof linked>();
    await open({ connectProject: vi.fn(() => upload.answer) });
    await create();
    await press("Open site");
    upload.reject(pushFailed);
    await flushPromises();
    expect(toast.error).toHaveBeenCalledExactlyOnceWith(expect.stringContaining("Bakery isn't on GitHub"));
  });

  it("cancelled while the site is being created, opens the site and creates no repository", async () => {
    const site = held<Project>();
    const d = await open({ createProject: vi.fn(() => site.answer) });
    await create();
    await press("Cancel");
    site.resolve(SITE);
    await flushPromises();
    expect(d.emitted("created")).toEqual([[SITE]]);
    expect(api.createGithubRepo).not.toHaveBeenCalled();
  });

  it("cancelled and opened again while the site is being created, leaves the new form alone", async () => {
    const site = held<Project>();
    const d = await open({ createProject: vi.fn(() => site.answer) });
    await create();
    await press("Cancel");
    await d.setProps({ open: true });
    site.resolve(SITE);
    await flushPromises();
    expect(d.emitted("created")).toBeUndefined();
    expect(d.props("open")).toBe(true);
    expect(input()).not.toBeNull();
    expect(api.createGithubRepo).not.toHaveBeenCalled();
    expect(useProjectsStore().projects).toEqual([SITE]);
  });

  it("F2.2: keeps the checkbox away when the sign-in is confirmed only after Create project", async () => {
    const status = held<ReturnType<typeof signedInAs>>();
    const site = held<Project>();
    await open({ githubStatus: vi.fn(() => status.answer), createProject: vi.fn(() => site.answer) });
    await create();
    status.resolve(signedInAs(ADA));
    await flushPromises();
    // Ticked now, it would promise an upload that this creation doesn't make.
    expect(box()).toBeNull();
    // Creating failed: the writer can decide before trying again.
    site.reject(new ApiError("GITHUB_ERR", DOWNLOAD_FAILED, 502));
    await flushPromises();
    expect(box()?.getAttribute("aria-checked")).toBe("true");
  });

  it("uploads nothing until Confirm when the account changed while the site was being created", async () => {
    const site = held<Project>();
    await open({
      createProject: vi.fn(() => site.answer),
      createGithubRepo: vi.fn(async (name: string) => repo(`work/${name}`)),
    });
    await create();
    api.githubStatus.mockResolvedValue(signedInAs({ ...ADA, login: "work" }));
    await useGithubStore().load();
    site.resolve(SITE);
    await flushPromises();
    expect(alertText() ?? "").toContain("work/bakery-2, not ada/bakery-2");
    expect(api.connectProject).not.toHaveBeenCalled();
  });

  it("F2.5: asks for the sign-in again also when orso had read it as signed in before", async () => {
    await open();
    await useGithubStore().loadSetup();
    api.createGithubRepo.mockImplementation(async () => {
      api.githubStatus.mockResolvedValue(signedInAs(null));
      throw new ApiError("UNAUTH", "GitHub sign-in expired. Sign in again.", 401);
    });
    await create();
    expect(document.body.querySelector("[data-testid='github-guide']")).not.toBeNull();
  });

  it("left (the page is gone) while the site is being created, creates no repository", async () => {
    const site = held<Project>();
    const d = await open({ createProject: vi.fn(() => site.answer) });
    await create();
    d.unmount();
    site.resolve(SITE);
    await flushPromises();
    expect(api.createGithubRepo).not.toHaveBeenCalled();
  });

  it("left while uploading, says so when the upload then fails", async () => {
    const upload = held<typeof linked>();
    const d = await open({ connectProject: vi.fn(() => upload.answer) });
    await create();
    d.unmount();
    upload.reject(pushFailed);
    await flushPromises();
    expect(toast.error).toHaveBeenCalledExactlyOnceWith(expect.stringContaining("Bakery isn't on GitHub"));
  });

  it("cancelled and opened again, doesn't say that the new site is being created", async () => {
    const d = await open({ createProject: vi.fn(() => held<Project>().answer) });
    await create();
    await press("Cancel");
    await d.setProps({ open: true });
    await flushPromises();
    expect(button("Creating site…")).toBeUndefined();
    expect(button("Create project")?.disabled).toBe(true);
  });

  it.each([
    ["no repository was linked", "createGithubRepo", "Connect to GitHub", refusedCreate],
    ["only the upload failed", "connectProject", "Share preview", pushFailed],
  ] as const)("closed, then %s: the message names the way on", async (_, step, way, reason) => {
    const answer = held<never>();
    await open({ [step]: vi.fn(() => answer.answer) });
    await create();
    await press("Open site");
    answer.reject(reason);
    await flushPromises();
    expect(toast.error).toHaveBeenCalledExactlyOnceWith(expect.stringContaining(way));
  });
});
