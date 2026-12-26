// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { Project, SettingsDoc } from "@/core/types";
import { parse, stringify } from "yaml";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn(), dismiss: vi.fn() }));
vi.mock("@/lib/toast", () => ({ toast: toastMock }));

// CodeMirror is covered by settingsLint.test.ts; here the editor is a textarea that reports its problems.
vi.mock("./SettingsEditor.vue", async () => {
  const { defineComponent, h: el } = await import("vue");
  return {
    __esModule: true,
    default: defineComponent({
      props: { modelValue: String, file: String, problems: Array, readonly: Boolean },
      emits: ["update:modelValue"],
      setup: (props, { emit }) => () => el("div", [
        el("textarea", {
          "data-testid": "settings-input",
          value: props.modelValue,
          readonly: props.readonly,
          onInput: (e: Event) => emit("update:modelValue", (e.target as HTMLTextAreaElement).value),
        }),
        el("ul", { "data-testid": "settings-daemon-problems" },
          (props.problems as { path: unknown[]; message: string }[]).map(p => el("li", `${p.path.join(".")}: ${p.message}`))),
      ]),
    }),
  };
});

import SettingsPanel from "./SettingsPanel.vue";
import { useSettingsStore } from "./store";
import { useAgentOutboxStore } from "@/modules/chat";
import { useChangesStore } from "@/modules/changes";
import { useProjectsStore } from "@/modules/projects";

const defaults = { root: ".", installDir: ".", install: "npm install --no-audit --no-fund --no-progress", dev: "npm run dev -- --port {port} --host {host} --ignore-lock", mergeMethod: "squash" as const, prLabels: ["orso"] };
const doc = (over: Partial<SettingsDoc> = {}): SettingsDoc => {
  const settings = over.settings ?? { root: "apps/web" };
  return { exists: true, file: "orso.yml", source: stringify(settings), settings, defaults, hash: "h1", branch: "content/a", errors: {}, siteRoot: "apps/web", ...over };
};
const project: Project = { id: "site", name: "Site", port: 4321, devserver: "ready", autoApprove: false, repo: null };

async function setup(api: Record<string, unknown> = {}, opts: { view?: "form" | "code" } = {}) {
  h.daemon = createFakeDaemon({ settings: vi.fn(async () => doc()), saveSettings: vi.fn(async () => doc({ hash: "h2" })), ...api });
  setActivePinia(createPinia());
  useProjectsStore().projects = [project];
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/p/:id/settings", component: SettingsPanel, props: r => ({ projectId: r.params.id as string }) },
      { path: "/other", component: { template: "<p>Other</p>" } },
    ],
  });
  await router.push("/p/site/settings");
  await router.isReady();
  const w = mount(RouterView, { global: { plugins: [router] } });
  await flushPromises();
  // The form opens first; most of these tests are about the text editor behind it.
  const toggle = w.find('[data-testid="settings-mode-code"]');
  if ((opts.view ?? "code") === "code" && toggle.exists()) { await toggle.trigger("click"); await flushPromises(); }
  const fns = h.daemon.api as unknown as Record<"settings" | "saveSettings", ReturnType<typeof vi.fn>>;
  return { w, router, fns };
}
type Wrapper = Awaited<ReturnType<typeof setup>>["w"];
const el = (w: Wrapper, id: string) => w.get(`[data-testid="${id}"]`);
const type = (w: Wrapper, settings: Record<string, unknown> | string) =>
  el(w, "settings-input").setValue(typeof settings === "string" ? settings : stringify(settings));
const shown = (w: Wrapper) => parse((el(w, "settings-input").element as HTMLTextAreaElement).value);

beforeEach(() => { vi.clearAllMocks(); });

describe("SettingsPanel", () => {
  it("opens on a form generated from the schema, and edits go into the text", async () => {
    const { w } = await setup({}, { view: "form" });
    expect(w.find('[data-testid="settings-form"]').exists()).toBe(true);
    const root = el(w, "setting-root").get("input");
    expect((root.element as HTMLInputElement).value).toBe("apps/web");
    await root.setValue("site");
    await el(w, "setting-add-content").trigger("click");
    await flushPromises();
    const store = useSettingsStore();
    expect(store.text).toContain("root: site");
    expect(store.text).toContain("content: []");
    expect(store.dirty).toBe(true);
  });

  it("mounts a closed card's fields only when it is opened", async () => {
    const settings = { root: "apps/web", content: [{ name: "posts", path: "src/content/posts" }], components: { hero: { type: "object" } } };
    const { w, fns } = await setup({ settings: vi.fn(async () => doc({ settings, source: stringify(settings) })) }, { view: "form" });
    // A real click on the summary, so the browser opens the card and fires its toggle event.
    const open = async (card: ReturnType<typeof el>, to: boolean) => {
      (card.get("summary").element as HTMLElement).click();
      await vi.waitFor(() => expect((card.element as HTMLDetailsElement).open).toBe(to));
      await flushPromises();
    };
    const post = el(w, "setting-content.0");
    expect(post.findAll('[data-testid^="setting-content.0."]')).toHaveLength(0);
    const hero = el(w, "setting-components").get("details");
    expect(hero.findAll('[data-testid^="setting-components.hero"]')).toHaveLength(0);

    await open(post, true);
    await open(hero, true);
    const name = el(w, "setting-content.0.name").get("input");
    expect((name.element as HTMLInputElement).value).toBe("posts");
    expect(hero.find('[data-testid="setting-components.hero.type"]').exists()).toBe(true);
    await name.setValue("blog");
    await el(w, "settings-save").trigger("click");
    await flushPromises();
    expect(fns.saveSettings.mock.calls.at(-1)?.[0].source).toContain("name: blog");

    await open(post, false);
    expect(post.find('[data-testid="setting-content.0.name"]').exists()).toBe(true);
    w.unmount();
  });

  it("links to the orso.yml help article", async () => {
    const { w } = await setup();
    const link = el(w, "settings-help");
    expect(link.attributes("href")).toBe("https://projectorso.cc/help/orso-yml-overview/");
    expect(link.attributes("target")).toBe("_blank");
    w.unmount();
  });

  it("asks the assistant with the unsaved text and its problems, without sending", async () => {
    const { w } = await setup();
    const outbox = useAgentOutboxStore();
    const ask = async () => {
      await el(w, "settings-ask-assistant").trigger("click");
      const [message] = outbox.drain();
      if (message?.kind !== "text") throw new Error("no text message");
      expect(message.submit).toBeFalsy();
      return message.text;
    };
    const clean = await ask();
    expect(clean).toContain("orso.yml");
    expect(clean).toMatch(/What I want: $/);
    expect(clean).not.toContain("unsaved");

    await type(w, "root: 5\n");
    const broken = await ask();
    expect(broken).toContain("root: 5\n");
    expect(broken).toMatch(/Fix these problems:\n- root: /);
    w.unmount();
  });

  it("shows the settings file's text and name", async () => {
    const { w } = await setup();
    expect(shown(w)).toEqual({ root: "apps/web" });
    expect(el(w, "settings-file").text()).toBe("orso.yml");
    expect(el(w, "settings-save").attributes("disabled")).toBeDefined();
    expect(w.find('[data-testid="settings-problem-count"]').exists()).toBe(false);
    w.unmount();
  });

  it("counts problems and disables Save while the JSON is invalid or breaks the schema", async () => {
    const { w } = await setup();
    await type(w, "root: [");
    expect(el(w, "settings-problem-count").text()).toBe("1 problem");
    expect(el(w, "settings-save").attributes("disabled")).toBeDefined();
    await type(w, { root: "apps/web", dev: "pnpm dev", mergeMethod: "rebase" });
    expect(el(w, "settings-problem-count").text()).toBe("2 problems");
    expect(el(w, "settings-save").attributes("disabled")).toBeDefined();
    await type(w, { root: "apps/web", dev: "pnpm dev --port {port}" });
    expect(w.find('[data-testid="settings-problem-count"]').exists()).toBe(false);
    expect(el(w, "settings-save").attributes("disabled")).toBeUndefined();
    w.unmount();
  });

  it("passes the daemon's problems with the saved file to the editor", async () => {
    const { w } = await setup({ settings: vi.fn(async () => doc({ errors: { installDir: "must be a relative path" } })) });
    expect(el(w, "settings-daemon-problems").text()).toBe("installDir: must be a relative path");
    expect(el(w, "settings-problem-count").text()).toBe("1 problem");
    w.unmount();
  });

  it("on the Live site Save lands on a new draft, asking nothing", async () => {
    const { ApiError } = await import("@/core/api");
    const saveSettings = vi.fn()
      .mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "Start a task first", 409))
      .mockResolvedValueOnce(doc({ settings: { root: "site" }, hash: "h2", branch: "content/new" }));
    const { w } = await setup({
      settings: vi.fn(async () => doc({ branch: "main" })), saveSettings,
      createChange: vi.fn(async (_p: string, title: string) => ({ branch: "content/new", title })),
    });
    useChangesStore().projectId = "site";
    await type(w, { root: "site" });
    await el(w, "settings-save").trigger("click");
    await flushPromises();
    expect(document.body.querySelector("[role=dialog]")).toBeNull();
    expect(saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ branch: "content/new", source: stringify({ root: "site" }) }));
    expect(useSettingsStore().dirty).toBe(false);
    // The save landed, so the dev server's restart is shown.
    expect(el(w, "settings-devserver").text()).toContain("starting");
    w.unmount();
  });

  it("doesn't warn that the file changed while a save is moving it to a new draft", async () => {
    const { w } = await setup();
    const store = useSettingsStore();
    Object.assign(store, { changedOnDisk: true, saving: true });
    await flushPromises();
    expect(w.find('[data-testid="settings-changed-on-disk"]').exists()).toBe(false);
    store.saving = false;
    await flushPromises();
    expect(w.find('[data-testid="settings-changed-on-disk"]').exists()).toBe(true);
    w.unmount();
  });

  it("warns when the file on disk has errors", async () => {
    const { w } = await setup({ settings: vi.fn(async () => doc({ errors: { _file: "expected value at line 1 column 1" } })) });
    expect(w.get('[data-testid="settings-file-errors"]').text()).toContain("orso.yml has errors — the dev server won't start until they're fixed.");
    expect(el(w, "settings-file-errors").text()).toContain("expected value at line 1 column 1");
    w.unmount();
  });

  it("enables Save on a broken file with a clean draft so it can be repaired", async () => {
    const { w, fns } = await setup({ settings: vi.fn(async () => doc({ settings: {}, errors: { _file: "invalid JSON" } })) });
    expect(el(w, "settings-save").attributes("disabled")).toBeUndefined();
    await el(w, "settings-save").trigger("click");
    await flushPromises();
    expect(fns.saveSettings).toHaveBeenCalledWith({ project: "site", branch: "content/a", hash: "h1", source: stringify({}) });
    w.unmount();
  });

  it("has no file-errors banner for a valid file", async () => {
    const { w } = await setup();
    expect(w.find('[data-testid="settings-file-errors"]').exists()).toBe(false);
    w.unmount();
  });

  it("Save sends the text as typed, then shows the dev server status", async () => {
    const { w, fns } = await setup();
    expect(w.find('[data-testid="settings-devserver"]').exists()).toBe(false);
    await type(w, { root: "apps/web", install: "pnpm install" });
    await el(w, "settings-save").trigger("click");
    await flushPromises();
    expect(fns.saveSettings).toHaveBeenCalledWith({ project: "site", branch: "content/a", hash: "h1", source: stringify({ root: "apps/web", install: "pnpm install" }) });
    h.daemon.emit({ type: "devserver.status", projectId: "site", state: "starting" });
    await flushPromises();
    expect(el(w, "settings-devserver").text()).toContain("starting");
    h.daemon.emit({ type: "devserver.status", projectId: "site", state: "crashed", message: "orso.json: dev must contain {port}" });
    await flushPromises();
    expect(el(w, "settings-devserver").text()).toContain("crashed");
    expect(el(w, "settings-devserver").text()).toContain("orso.json: dev must contain {port}");
    w.unmount();
  });

  it("after a save shows starting, not the previous crash, until the next status", async () => {
    const { w } = await setup();
    useProjectsStore().projects = [{ ...project, devserver: "crashed" }];
    h.daemon.emit({ type: "devserver.status", projectId: "site", state: "crashed", message: "orso.json: dev must contain {port}" });
    await type(w, { root: "apps/web", install: "pnpm install" });
    await el(w, "settings-save").trigger("click");
    await flushPromises();
    expect(el(w, "settings-devserver").text()).toBe("Dev server: starting");
    h.daemon.emit({ type: "devserver.status", projectId: "site", state: "ready" });
    await flushPromises();
    expect(el(w, "settings-devserver").text()).toBe("Dev server: ready");
    w.unmount();
  });

  it("Discard puts the file's text back", async () => {
    const { w } = await setup();
    await type(w, { root: "site" });
    await el(w, "settings-discard").trigger("click");
    expect(shown(w)).toEqual({ root: "apps/web" });
    w.unmount();
  });

  it("blocks leaving the tab until a dirty draft is discarded", async () => {
    const { w, router } = await setup();
    await type(w, { root: "apps/web", dev: "pnpm dev --port {port}" });
    vi.stubGlobal("confirm", vi.fn(() => false));
    await router.push("/other");
    expect(router.currentRoute.value.path).toBe("/p/site/settings");
    vi.stubGlobal("confirm", vi.fn(() => true));
    await router.push("/other");
    expect(router.currentRoute.value.path).toBe("/other");
    vi.unstubAllGlobals();
    w.unmount();
  });

  describe("a failed save is a toast; a failed load stays in the panel", () => {
    it("a refused save toasts the reason, shows no inline error, and keeps the edit in the form", async () => {
      const { ApiError } = await import("@/core/api");
      const saveSettings = vi.fn()
        .mockRejectedValueOnce(new ApiError("UNKNOWN", "disk full", 500))
        .mockResolvedValueOnce(doc({ settings: { root: "site" }, hash: "h2" }));
      const { w } = await setup({ saveSettings });
      await type(w, { root: "site" });
      await el(w, "settings-save").trigger("click");
      await flushPromises();
      expect(toastMock.error).toHaveBeenCalledWith("Couldn't save settings", { id: "settings-save", description: "disk full" });
      expect(w.find('[data-testid="settings-error"]').exists()).toBe(false);
      expect(shown(w)).toEqual({ root: "site" });
      expect(el(w, "settings-save").attributes("disabled")).toBeUndefined();

      // The retry works from the same draft and closes the failure toast.
      await el(w, "settings-save").trigger("click");
      await flushPromises();
      expect(saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ source: stringify({ root: "site" }) }));
      expect(toastMock.dismiss).toHaveBeenCalledWith("settings-save");
      w.unmount();
    });

    it("a settings file that can't be loaded shows the error in the panel, with no toast", async () => {
      const { ApiError } = await import("@/core/api");
      const { w } = await setup({ settings: vi.fn().mockRejectedValue(new ApiError("UNKNOWN", "cannot read orso.yml", 500)) });
      expect(el(w, "settings-error").text()).toBe("cannot read orso.yml");
      expect(toastMock.error).not.toHaveBeenCalled();
      w.unmount();
    });

    it("a background reload that fails with the form open shows the error beside the form, with no toast", async () => {
      const { ApiError } = await import("@/core/api");
      const settings = vi.fn().mockResolvedValueOnce(doc()).mockRejectedValueOnce(new ApiError("UNKNOWN", "cannot read orso.yml", 500));
      const { w } = await setup({ settings });
      h.daemon.emit({ type: "fs.change", projectId: "site", path: "orso.yml", kind: "modify" });
      await flushPromises();
      expect(el(w, "settings-error").text()).toBe("cannot read orso.yml");
      expect(shown(w)).toEqual({ root: "apps/web" });
      expect(toastMock.error).not.toHaveBeenCalled();
      w.unmount();
    });
  });
});
