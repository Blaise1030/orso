// @vitest-environment happy-dom
import { flushPromises } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon, info: vi.fn(), error: vi.fn(), dismiss: vi.fn() }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: h.info, error: h.error, dismiss: h.dismiss } }));

import { usePreviewStore } from "@/modules/preview";
import { draftsUpdated } from "./draftsUpdated";
import { useChangesStore } from "./store";

const A = { branch: "content/a", title: "A", commit: "a2" };
const B = { branch: "content/b", title: "B", commit: "b2" };
const NOTE = "Updated with the latest site changes";

/** The project `site`, open on draft A; `undo` answers Undo. */
async function setup(undo: (project: string, drafts: Record<string, string>) => Promise<{ undone: string[]; kept: string[] }>) {
  const listChanges = vi.fn(async () => ({ changes: [{ branch: "content/a", title: "A", lastEdited: 2 }], defaultBranch: "main", mainProtected: false }));
  const undoDraftUpdate = vi.fn(undo);
  h.daemon = createFakeDaemon({
    activeChange: async () => ({ branch: "content/a", title: "A" }),
    changeStatus: async () => null,
    changeHasEdits: async () => true,
    listChanges,
    undoDraftUpdate,
  });
  setActivePinia(createPinia());
  await useChangesStore().load("site");
  return { listChanges, undoDraftUpdate, reload: vi.spyOn(usePreviewStore(), "reload") };
}

/** Picks Undo on the note. */
function undo() {
  expect(h.info).toHaveBeenCalled();
  const [action] = h.info.mock.calls[0][1].actions;
  expect(action.label).toBe("Undo");
  action.onClick();
}

const allBack = async (_: string, drafts: Record<string, string>) => ({ undone: Object.keys(drafts), kept: [] });

beforeEach(() => vi.clearAllMocks());

describe("drafts updated on opening", () => {
  it("says so once, and shows the new files and list", async () => {
    const { listChanges, reload } = await setup(allBack);
    await draftsUpdated("site", [A, B]);
    expect(h.info.mock.calls.map((c) => c[0])).toEqual([NOTE]);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(listChanges).toHaveBeenCalledWith("site");
  });

  it("leaves the preview alone when only other drafts moved", async () => {
    const { reload } = await setup(allBack);
    await draftsUpdated("site", [B]);
    expect(h.info).toHaveBeenCalledTimes(1);
    expect(reload).not.toHaveBeenCalled();
  });

  it.each([undefined, []])("says nothing when no draft was updated", async (drafts) => {
    const { listChanges } = await setup(allBack);
    await draftsUpdated("site", drafts);
    expect(h.info).not.toHaveBeenCalled();
    expect(listChanges).not.toHaveBeenCalled();
  });

  it("undoes exactly that update, then shows the files as they were", async () => {
    const { undoDraftUpdate, reload, listChanges } = await setup(allBack);
    await draftsUpdated("site", [A, B]);
    reload.mockClear();
    listChanges.mockClear();
    undo();
    await flushPromises();
    expect(undoDraftUpdate).toHaveBeenCalledWith("site", { "content/a": "a2", "content/b": "b2" });
    expect(reload).toHaveBeenCalledTimes(1);
    expect(listChanges).toHaveBeenCalledWith("site");
    expect(h.info).toHaveBeenCalledTimes(1);
  });

  it("says when a draft that changed since was left as it is", async () => {
    const { reload } = await setup(async () => ({ undone: ["content/b"], kept: ["content/a"] }));
    await draftsUpdated("site", [A, B]);
    reload.mockClear();
    undo();
    await flushPromises();
    expect(h.info.mock.calls[1][0]).toBe("Some drafts are in use or have changed since, so they were left as they are");
    expect(reload).not.toHaveBeenCalled();
  });

  it("says so when Undo fails", async () => {
    await setup(async () => {
      throw new Error("offline");
    });
    await draftsUpdated("site", [A]);
    undo();
    await flushPromises();
    expect(h.error).toHaveBeenCalledWith("offline");
  });

  it("names the project when the writer has moved on, and leaves the note of the one they're in", async () => {
    await setup(allBack);
    await draftsUpdated("site", [A]);
    await draftsUpdated("old", [B], "Old site");
    expect(h.info.mock.calls.map((c) => c[1].description)).toEqual([undefined, "In Old site"]);
    expect(h.info.mock.calls[0][1].id).not.toBe(h.info.mock.calls[1][1].id);
  });

  it("undoes in its own project after the writer moved to another, without touching that one's views", async () => {
    const { undoDraftUpdate, reload, listChanges } = await setup(allBack);
    await draftsUpdated("site", [A]);
    await useChangesStore().load("other");
    reload.mockClear();
    listChanges.mockClear();
    undo();
    await flushPromises();
    expect(undoDraftUpdate).toHaveBeenCalledWith("site", { "content/a": "a2" });
    expect(reload).not.toHaveBeenCalled();
    expect(listChanges).not.toHaveBeenCalled();
  });
});
