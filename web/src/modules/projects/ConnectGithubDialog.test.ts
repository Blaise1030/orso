// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { GithubRepo, GithubUser, Project } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() } }));

import { ApiError } from "@/core/api";

import ConnectGithubDialog from "./ConnectGithubDialog.vue";

const ADA: GithubUser = { login: "ada", id: 42, name: "Ada", avatarUrl: "a.png" };
// The id is not the name's slug, so a default taken from the name shows.
const SITE: Project = { id: "my-site", name: "Bakery", port: 4000, devserver: "ready", autoApprove: false, repo: null };
const created = (fullName: string, isPrivate: boolean): GithubRepo => ({
  fullName,
  private: isPrivate,
  defaultBranch: "main",
  canPush: true,
  pushedAt: null,
});

let w: VueWrapper | undefined;
afterEach(() => {
  w?.unmount();
  w = undefined;
  document.body.innerHTML = "";
});

function mountDialog(user: GithubUser | null, api: Record<string, unknown> = {}) {
  h.daemon = createFakeDaemon({
    githubStatus: vi.fn(async () => ({ configured: true, deviceFlow: true, source: user ? "oauth" : null, user })),
    setupStatus: vi.fn(async () => ({ git: true, gh: false, githubSignedIn: user !== null, providers: [], projectsDir: "/p" })),
    ...api,
  });
  setActivePinia(createPinia());
  w = mount(ConnectGithubDialog, { props: { open: true, project: SITE }, attachTo: document.body });
  return w;
}

const nameInput = () => document.body.querySelector<HTMLInputElement>("input[aria-label='Repository name']");
const privateBox = () =>
  [...document.body.querySelectorAll<HTMLElement>("[role='checkbox']")].find((b) =>
    b.closest("[data-testid='connect-github-private']"),
  );
const button = (label: string) =>
  [...document.body.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.trim() === label);
const testid = (id: string) => document.body.querySelector(`[data-testid='${id}']`);

describe("ConnectGithubDialog", () => {
  // F1.6
  it("signed out, shows the GitHub sign-in step and not the repo form", async () => {
    mountDialog(null);
    await flushPromises();
    expect(testid("github-guide")).not.toBeNull();
    expect(nameInput()).toBeNull();
  });

  // F1.2
  it("names the repo after the project and makes it private by default", async () => {
    mountDialog(ADA);
    await flushPromises();
    expect(nameInput()?.value).toBe("my-site");
    expect(privateBox()?.getAttribute("aria-checked")).toBe("true");
  });

  // F1.3, F1.4
  it("says where the site goes and that it may go live, creates nothing until Confirm, then connects", async () => {
    const githubCreateRepo = vi.fn(async (name: string, isPrivate: boolean) => created(`ada/${name}`, isPrivate));
    const connectProject = vi.fn(async (id: string, repo: string) => ({ project: { ...SITE, id, repo }, uploaded: true }));
    mountDialog(ADA, { githubCreateRepo, connectProject });
    await flushPromises();

    button("Continue")!.click();
    await flushPromises();
    const confirm = testid("connect-github-confirm")?.textContent ?? "";
    expect(confirm).toContain("will be uploaded to GitHub as ada/my-site");
    expect(confirm).toContain("this also puts your live site online");
    expect(githubCreateRepo).not.toHaveBeenCalled();
    expect(connectProject).not.toHaveBeenCalled();

    button("Confirm")!.click();
    await flushPromises();
    expect(githubCreateRepo).toHaveBeenCalledWith("my-site", true);
    expect(connectProject).toHaveBeenCalledWith("my-site", "ada/my-site");
    expect(testid("connect-github-done")?.textContent).toContain("Your site is on GitHub");
    const link = document.body.querySelector<HTMLAnchorElement>("[data-testid='connect-github-done'] a");
    expect(link?.getAttribute("href")).toBe("https://github.com/ada/my-site");
  });

  // F1.2: the public option.
  it("creates a public repo when Private is unticked", async () => {
    const githubCreateRepo = vi.fn(async (name: string, isPrivate: boolean) => created(`ada/${name}`, isPrivate));
    const connectProject = vi.fn(async (id: string, repo: string) => ({ project: { ...SITE, id, repo }, uploaded: true }));
    mountDialog(ADA, { githubCreateRepo, connectProject });
    await flushPromises();
    privateBox()!.click();
    await flushPromises();
    button("Continue")!.click();
    await flushPromises();
    button("Confirm")!.click();
    await flushPromises();
    expect(githubCreateRepo).toHaveBeenCalledWith("my-site", false);
  });

  // F2.6
  it("says in the dialog that the site is already connected elsewhere when its origin points somewhere else", async () => {
    const githubCreateRepo = vi.fn(async (name: string, isPrivate: boolean) => created(`ada/${name}`, isPrivate));
    const connectProject = vi.fn(async () => {
      throw new ApiError("CONFLICT", "conflict", 409, { reason: "has_origin" });
    });
    mountDialog(ADA, { githubCreateRepo, connectProject });
    await flushPromises();
    button("Continue")!.click();
    await flushPromises();
    button("Confirm")!.click();
    await flushPromises();
    expect(document.body.querySelector("[role='dialog'] [role='alert']")?.textContent ?? "").toContain(
      "already connected somewhere else",
    );
    expect(testid("connect-github-done")).toBeNull();
  });

  // Confirm can't start a second create while one runs.
  it("disables Confirm while connecting", async () => {
    let finish!: (r: GithubRepo) => void;
    const githubCreateRepo = vi.fn(() => new Promise<GithubRepo>((r) => (finish = r)));
    const connectProject = vi.fn(async (id: string, repo: string) => ({ project: { ...SITE, id, repo }, uploaded: true }));
    mountDialog(ADA, { githubCreateRepo, connectProject });
    await flushPromises();
    button("Continue")!.click();
    await flushPromises();
    button("Confirm")!.click();
    await flushPromises();
    expect(button("Confirm")?.disabled).toBe(true);
    button("Confirm")!.click();
    finish(created("ada/my-site", true));
    await flushPromises();
    expect(githubCreateRepo).toHaveBeenCalledTimes(1);
  });
});
