// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createMemoryHistory, createRouter } from "vue-router";
import { ApiError } from "@/core/api";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { Project, Template } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() } }));

import NewProjectDialog from "./NewProjectDialog.vue";

const ASTRO: Template = { id: "astro-starter", name: "Astro", description: "A blog-ready Astro site.", framework: "astro" };
const created: Project = { id: "offline-site", name: "Offline Site", port: 4000, devserver: "starting", autoApprove: false, repo: null };
const DOWNLOAD_FAILED = "Couldn't download the astro-starter template. Check your connection and try again.";

let w: VueWrapper | undefined;
afterEach(() => {
  w?.unmount();
  w = undefined;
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
