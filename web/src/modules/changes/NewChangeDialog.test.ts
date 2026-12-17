// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: vi.fn(), error: vi.fn(), success: vi.fn(), dismiss: vi.fn() } }));

import { createApi } from "@/core/api";
import { toast } from "@/lib/toast";
import NewChangeDialog from "./NewChangeDialog.vue";
import { useAgentOutboxStore } from "@/modules/chat";
import { emitGitReady, gitDownloading } from "@/test/managedGit";

describe("NewChangeDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
  });

  it("creates the change through the API instead of asking the agent", async () => {
    const createChange = vi.fn(async (_p: string, title: string) => ({
      branch: "content/launch-week",
      title,
    }));
    h.daemon = createFakeDaemon({
      createChange,
      listChanges: async () => ({ changes: [], defaultBranch: "main" }),
      activeChange: async () => null,
      tree: async () => ({ entries: [] }),
    });
    const w = mount(NewChangeDialog, {
      props: { projectId: "site", open: true },
      attachTo: document.body,
    });
    await flushPromises();

    const input = document.querySelector<HTMLInputElement>("[aria-label='Task title']")!;
    input.value = "Launch week";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    await flushPromises();
    document.querySelector<HTMLFormElement>("[role='dialog'] form")!.requestSubmit();
    await flushPromises();

    expect(createChange).toHaveBeenCalledWith("site", "Launch week");
    expect(useAgentOutboxStore().messages).toEqual([]);
    expect(w.emitted("created")?.[0]?.[0]).toMatchObject({
      branch: "content/launch-week",
      title: "Launch week",
    });
    w.unmount();
  });

  it("disables Create task with Downloading Git… while git downloads, and creates nothing (F3.2)", async () => {
    const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/x", title }));
    h.daemon = createFakeDaemon({ createChange, listChanges: async () => ({ changes: [], defaultBranch: "main" }), activeChange: async () => null });
    gitDownloading();
    const w = mount(NewChangeDialog, { props: { projectId: "site", open: true }, attachTo: document.body });
    await flushPromises();
    const input = document.querySelector<HTMLInputElement>("[aria-label='Task title']")!;
    input.value = "Launch week";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    await flushPromises();

    const submit = () => document.querySelector<HTMLButtonElement>("[data-testid='new-change-submit']")!;
    expect(submit().textContent).toContain("Downloading Git…");
    expect(submit().disabled).toBe(true);
    document.querySelector<HTMLFormElement>("[role='dialog'] form")!.requestSubmit();
    await flushPromises();
    expect(createChange).not.toHaveBeenCalled();

    emitGitReady(h.daemon);
    await flushPromises();
    expect(submit().textContent).toContain("Create task");
    expect(submit().disabled).toBe(false);
    w.unmount();
  });

  it("says Downloading Git…, not a generic error, when creating races git's download (F3.3)", async () => {
    const api = createApi({ origin: "http://127.0.0.1:7800" }, async () =>
      new Response(JSON.stringify({ error: { code: "git_not_ready", message: "git is not ready" } }), {
        status: 503,
        headers: { "Content-Type": "application/json" },
      }),
    );
    h.daemon = createFakeDaemon({ createChange: api.createChange, listChanges: async () => ({ changes: [], defaultBranch: "main" }), activeChange: async () => null });
    const w = mount(NewChangeDialog, { props: { projectId: "site", open: true }, attachTo: document.body });
    await flushPromises();
    const input = document.querySelector<HTMLInputElement>("[aria-label='Task title']")!;
    input.value = "Launch week";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    await flushPromises();
    document.querySelector<HTMLFormElement>("[role='dialog'] form")!.requestSubmit();
    await flushPromises();

    expect(toast.error).toHaveBeenCalledWith("Downloading Git…");
    w.unmount();
  });

  it("creates from the footer's Create task button", async () => {
    const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/launch-week", title }));
    h.daemon = createFakeDaemon({
      createChange,
      listChanges: async () => ({ changes: [], defaultBranch: "main" }),
      activeChange: async () => null,
      tree: async () => ({ entries: [] }),
    });
    const w = mount(NewChangeDialog, { props: { projectId: "site", open: true }, attachTo: document.body });
    await flushPromises();

    const input = document.querySelector<HTMLInputElement>("[aria-label='Task title']")!;
    input.value = "Launch week";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    await flushPromises();
    const button = document.querySelector<HTMLButtonElement>("[data-testid='new-change-submit']")!;
    // The button sits in the sheet footer, outside the form, and is tied to it by id.
    expect(button.closest("form")).toBeNull();
    expect(button.getAttribute("form")).toBe("new-change-form");
    button.click();
    await flushPromises();

    expect(createChange).toHaveBeenCalledWith("site", "Launch week");
    w.unmount();
  });

  it("sends the description along with the title", async () => {
    const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/launch-week", title }));
    h.daemon = createFakeDaemon({
      createChange,
      listChanges: async () => ({ changes: [], defaultBranch: "main" }),
      activeChange: async () => null,
      tree: async () => ({ entries: [] }),
    });
    const w = mount(NewChangeDialog, { props: { projectId: "site", open: true }, attachTo: document.body });
    await flushPromises();

    expect(document.querySelector("[role='dialog']")!.textContent).toContain("Description");
    const fill = (label: string, value: string) => {
      const el = document.querySelector<HTMLInputElement | HTMLTextAreaElement>(`[aria-label='${label}']`)!;
      el.value = value;
      el.dispatchEvent(new Event("input", { bubbles: true }));
    };
    fill("Task title", "Launch week");
    fill("Task description", "New hero copy and a launch-week banner.");
    await flushPromises();
    document.querySelector<HTMLFormElement>("[role='dialog'] form")!.requestSubmit();
    await flushPromises();

    expect(createChange).toHaveBeenCalledWith("site", "Launch week", "New hero copy and a launch-week banner.");
    w.unmount();
  });
});
