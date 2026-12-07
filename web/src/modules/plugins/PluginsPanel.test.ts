// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { PluginCatalogEntry, PluginCatalogView, ProjectPlugins } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
const toastMock = vi.hoisted(() => ({
  error: vi.fn(),
  warning: vi.fn(),
  success: vi.fn(),
  info: vi.fn(),
  loading: vi.fn(),
  dismiss: vi.fn(),
}));
vi.mock("@/lib/toast", () => ({ toast: toastMock }));

import PluginsPanel from "./PluginsPanel.vue";
import { queryPlugin } from "@/test/queryClient";
import { entry, uiGlobal } from "./fixtures";

let mounted: VueWrapper | null = null;
afterEach(() => {
  mounted?.unmount();
  mounted = null;
  document.body.innerHTML = "";
  vi.clearAllMocks();
});

async function setup(
  entries: PluginCatalogEntry[],
  project: ProjectPlugins = { installed: [], skillFolders: [] },
  api: Record<string, unknown> = {},
  stale = false,
) {
  const fns = {
    pluginCatalog: vi.fn(async (): Promise<PluginCatalogView> => ({ source: "remote", stale, entries })),
    projectPlugins: vi.fn(async () => project),
    installPlugin: vi.fn(async (_p: string, id: string) => ({ id, installedAt: 1 })),
    uninstallPlugin: vi.fn(async () => undefined),
    ...api,
  };
  h.daemon = createFakeDaemon(fns);
  mounted = mount(PluginsPanel, {
    props: { projectId: "site" },
    global: uiGlobal([queryPlugin().plugin]),
    attachTo: document.body,
  });
  await flushPromises();
  return { w: mounted, body: new DOMWrapper(document.body), fns };
}
const btn = (root: DOMWrapper<HTMLElement>, text: string) =>
  root.findAll("button").find((b) => b.text().trim() === text);

describe("PluginsPanel", () => {
  it("shows the empty state for an empty catalog, with no error", async () => {
    const { body } = await setup([]);
    const empty = body.get("[data-testid='plugins-empty']");
    expect(empty.text()).toContain("No plugins yet");
    expect(empty.text()).toContain("Plugins teach your assistant new skills");
    expect(body.find("[role='alert']").exists()).toBe(false);
  });

  it("checks the catalog again from the empty state", async () => {
    const { body, fns } = await setup([]);
    expect(fns.pluginCatalog).toHaveBeenCalledTimes(1);
    const again = body.findAll("[data-testid='plugins-empty'] button").find((b) => b.text().trim() === "Check again");
    await again!.trigger("click");
    await flushPromises();
    expect(fns.pluginCatalog).toHaveBeenCalledTimes(2);
  });

  it("shows a quiet notice when the catalog is stale", async () => {
    const { body } = await setup([entry()], undefined, {}, true);
    expect(body.text()).toContain("Catalog may be out of date");
  });

  it("groups by category in the order email, hosting, analytics, design", async () => {
    const { w } = await setup([
      entry({ id: "figma", name: "Figma", category: "design" }),
      entry({ id: "vercel", name: "Vercel", category: "hosting" }),
      entry({ id: "resend" }),
    ]);
    const ids = w.findAll("[data-testid^='plugin-card-']").map((c) => c.attributes("data-testid"));
    expect(ids).toEqual(["plugin-card-resend", "plugin-card-vercel", "plugin-card-figma"]);
  });

  async function connectCard(w: VueWrapper, body: DOMWrapper<HTMLElement>, id = "resend") {
    await w.get(`[data-testid='plugin-card-${id}']`).findAll("button").find((b) => b.text().trim() === "Connect")!.trigger("click");
    await flushPromises();
    await body.get("[data-testid='connect-confirm']").trigger("click");
    await flushPromises();
  }

  it("connect installs, then shows a success toast and no inline box", async () => {
    const { w, body, fns } = await setup([entry()]);
    await connectCard(w, body);
    expect(fns.installPlugin).toHaveBeenCalledWith("site", "resend");
    expect(toastMock.success).toHaveBeenCalledTimes(1);
    expect(toastMock.success).toHaveBeenCalledWith(
      "Connected — applies to new chats",
      expect.objectContaining({ id: "plugins-connect" }),
    );
    expect(body.find("[data-testid='plugins-connected']").exists()).toBe(false);
    expect(body.text()).not.toContain("Connected — applies");
  });

  it("connecting another plugin reuses the toast id, so the toast is replaced rather than stacked", async () => {
    const { w, body } = await setup([entry(), entry({ id: "vercel", name: "Vercel", category: "hosting" })]);
    await connectCard(w, body, "resend");
    await connectCard(w, body, "vercel");
    expect(toastMock.success).toHaveBeenCalledTimes(2);
    const ids = toastMock.success.mock.calls.map((c) => (c[1] as { id: string }).id);
    expect(ids).toEqual(["plugins-connect", "plugins-connect"]);
  });

  it("dismisses the connected toast when the project changes", async () => {
    const { w, body } = await setup([entry()]);
    await connectCard(w, body);
    expect(toastMock.dismiss).not.toHaveBeenCalled();
    await w.setProps({ projectId: "other" });
    await flushPromises();
    expect(toastMock.dismiss).toHaveBeenCalledWith("plugins-connect");
  });

  it("dismisses the connected toast when a plugin is disconnected", async () => {
    const { w, body, fns } = await setup(
      [entry(), entry({ id: "vercel", name: "Vercel", category: "hosting" })],
      { installed: [{ id: "vercel", installedAt: 5 }], skillFolders: ["vercel"] },
    );
    await connectCard(w, body, "resend");
    const shown = (toastMock.success.mock.calls[0]![1] as { id: string }).id;
    expect(toastMock.dismiss).not.toHaveBeenCalled();
    await w.get("[data-testid='plugin-card-vercel']").findAll("button").find((b) => b.text().trim() === "Disconnect")!.trigger("click");
    await flushPromises();
    await btn(body, "Keep files")!.trigger("click");
    await flushPromises();
    expect(fns.uninstallPlugin).toHaveBeenCalled();
    expect(toastMock.dismiss).toHaveBeenCalledWith(shown);
  });

  it("keeps the connected toast when a disconnect fails", async () => {
    const uninstallPlugin = vi.fn(async () => {
      throw new Error("boom");
    });
    const { w, body } = await setup([entry()], { installed: [{ id: "resend", installedAt: 5 }], skillFolders: ["resend"] }, { uninstallPlugin });
    await btn(w as never, "Disconnect")!.trigger("click");
    await flushPromises();
    await btn(body, "Keep files")!.trigger("click");
    await flushPromises();
    expect(body.text()).toContain("boom");
    expect(toastMock.dismiss).not.toHaveBeenCalled();
  });

  it("shows mapped copy when install fails with skill_hash_mismatch", async () => {
    const installPlugin = vi.fn(async () => {
      throw Object.assign(new Error("raw"), { reason: "skill_hash_mismatch" });
    });
    const { w, body } = await setup([entry()], undefined, { installPlugin });
    await btn(w as never, "Connect")!.trigger("click");
    await flushPromises();
    await body.get("[data-testid='connect-confirm']").trigger("click");
    await flushPromises();
    expect(body.text()).toContain("The plugin download didn't match the catalog.");
    expect(toastMock.success).not.toHaveBeenCalled();
  });

  it("a skill folder without a record reads Connect to enable tools", async () => {
    const { w } = await setup([entry()], { installed: [], skillFolders: ["resend"] });
    expect(w.get("[data-testid='plugin-card-resend']").text()).toContain("Connect to enable tools");
  });

  it.each([
    ["Keep files", false],
    ["Remove files", true],
  ])("disconnect then %s", async (label, remove) => {
    const { w, body, fns } = await setup([entry()], { installed: [{ id: "resend", installedAt: 5 }], skillFolders: ["resend"] });
    await btn(w as never, "Disconnect")!.trigger("click");
    await flushPromises();
    expect(body.text()).toContain("Also remove `.agents/skills/resend/`? It's committed, so teammates may use it.");
    await btn(body, label)!.trigger("click");
    await flushPromises();
    expect(fns.uninstallPlugin).toHaveBeenCalledWith("site", "resend", remove);
  });

  it("lists an installed record that is no longer in the catalog", async () => {
    const { w, fns } = await setup([], { installed: [{ id: "gone", installedAt: 5 }], skillFolders: [] });
    const row = w.get("[data-testid='plugin-orphan-gone']");
    expect(row.text()).toContain("gone");
    expect(row.text()).toContain("No longer offered");
    await btn(row as never, "Disconnect")!.trigger("click");
    await flushPromises();
    expect(fns.uninstallPlugin).not.toHaveBeenCalled(); // asks first
  });
});
