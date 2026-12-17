// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createMemoryHistory, createRouter } from "vue-router";
import ChatComposer from "./ChatComposer.vue";
import type { PageContext } from "./pageContext";

enableAutoUnmount(afterEach);

/** The pickers are real Nuxt UI dropdowns (teleported to body); in tests the provider flyouts open with the menu. */
const stubs = {};

async function openPicker(w: { find: (s: string) => { trigger: (e: string, o?: object) => Promise<void> } }) {
  await w.find("[data-testid='chat-agent']").trigger("click");
  await flushPromises();
}
const inBody = (selector: string) => [...document.body.querySelectorAll<HTMLElement>(selector)];

function testRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: { template: "<div />" } },
      { path: "/settings", component: { template: "<div />" } },
    ],
  });
}

type ComposerMountProps = {
  modelValue: string;
  provider: string | null;
  model: string | null;
  providers: string[];
  models: Record<string, { id: string; name: string }[]>;
  providerLocked: boolean;
  streaming: boolean;
  blocked: string | null;
  locked?: string | null;
  attachments: { name: string; path: string }[];
  attaching: boolean;
  references: { label: string; full: string }[];
  autoApprove: boolean;
  pageContext?: PageContext | null;
  canResume?: boolean;
};

/** ModelPicker navigates to Settings, so every mount needs a router. */
function mountWithRouter(
  props: ComposerMountProps,
  options: { attachTo?: HTMLElement; router?: ReturnType<typeof testRouter> } = {},
) {
  const router = options.router ?? testRouter();
  return mount(ChatComposer, {
    props,
    global: { stubs, plugins: [router] },
    ...(options.attachTo ? { attachTo: options.attachTo } : {}),
  });
}

function mountComposer(autoApprove: boolean, locked: string | null = null) {
  return mountWithRouter(
    {
      modelValue: "",
      provider: "cursor",
      model: null,
      providers: ["cursor"],
      models: {},
      providerLocked: false,
      streaming: false,
      blocked: null,
      locked,
      attachments: [],
      attaching: false,
      references: [],
      autoApprove,
    },
    { attachTo: document.body },
  );
}

describe("ChatComposer submit keys", () => {
  it("submits on Cmd+Enter and Ctrl+Enter as well as Enter", async () => {
    const w = mountComposer(false);
    await w.setProps({ modelValue: "hi" });
    const input = w.find("[data-testid='chat-input']");
    await input.trigger("keydown", { key: "Enter", metaKey: true });
    expect(w.emitted("submit")).toEqual([["hi"]]);
    await input.trigger("keydown", { key: "Enter", ctrlKey: true });
    expect(w.emitted("submit")).toHaveLength(2);
    await input.trigger("keydown", { key: "Enter", shiftKey: true });
    expect(w.emitted("submit")).toHaveLength(2);
  });
});

describe("ChatComposer page context", () => {
  it("shows a badge for the current page context", () => {
    const w = mountWithRouter({
      modelValue: "",
      provider: "cursor",
      model: null,
      providers: ["cursor"],
      models: {},
      providerLocked: false,
      streaming: false,
      blocked: null,
      attachments: [],
      attaching: false,
      references: [],
      autoApprove: false,
      pageContext: { tab: "preview", fields: { path: "/about" } },
    });
    expect(w.find("[data-testid='chat-page-context']").text()).toContain("Preview · /about");
  });

  it("hides the badge when there is no page context", () => {
    expect(mountComposer(false).find("[data-testid='chat-page-context']").exists()).toBe(false);
  });

  it("offers a dismiss control before the context label", async () => {
    const w = mountWithRouter({
      modelValue: "",
      provider: "cursor",
      model: null,
      providers: ["cursor"],
      models: {},
      providerLocked: false,
      streaming: false,
      blocked: null,
      attachments: [],
      attaching: false,
      references: [],
      autoApprove: false,
      pageContext: { tab: "preview", fields: { path: "/about" } },
    });
    const badge = w.find("[data-testid='chat-page-context']");
    const remove = badge.find("[data-testid='chat-page-context-remove']");
    expect(remove.exists()).toBe(true);
    expect(badge.element.firstElementChild).toBe(remove.element);
    await remove.trigger("click");
    expect(w.emitted("clearPageContext")).toEqual([[]]);
  });
});

describe("ChatComposer lock", () => {
  it("shows the reason in place of the input", () => {
    const w = mountComposer(false, "Checking the site still works…");
    expect(w.find("[data-testid='chat-locked']").text()).toBe("Checking the site still works…");
    expect(w.find("[data-testid='chat-input']").exists()).toBe(false);
  });

  it("shows the input when nothing is locking it", () => {
    const w = mountComposer(false);
    expect(w.find("[data-testid='chat-input']").exists()).toBe(true);
    expect(w.find("[data-testid='chat-locked']").exists()).toBe(false);
  });
});

describe("ChatComposer approvals menu", () => {
  it("shows the current approval mode on the trigger", () => {
    expect(mountComposer(false).find("[data-testid='chat-auto-approve']").text()).toContain("Ask");
    expect(mountComposer(true).find("[data-testid='chat-auto-approve']").text()).toContain("Auto");
  });

  // The approvals menu is a real Nuxt UI dropdown (teleported to body), so open it first.
  async function openApprovals(autoApprove: boolean) {
    const w = mountWithRouter(
      {
        modelValue: "",
        provider: "cursor",
        model: null,
        providers: ["cursor"],
        models: {},
        providerLocked: false,
        streaming: false,
        blocked: null,
        attachments: [],
        attaching: false,
        references: [],
        autoApprove,
      },
      { attachTo: document.body },
    );
    await w.find("[data-testid='chat-auto-approve']").trigger("keydown", { key: "Enter" });
    await flushPromises();
    const item = (id: string) => document.body.querySelector<HTMLElement>(`[data-testid='${id}']`);
    return { w, item };
  }

  it("offers both modes and emits the picked one", async () => {
    const { w, item } = await openApprovals(false);
    expect(item("chat-approval-ask")?.textContent).toContain("Ask each time");
    expect(item("chat-approval-auto")?.textContent).toContain("Auto-approve");
    item("chat-approval-auto")!.click();
    await flushPromises();
    await w.find("[data-testid='chat-auto-approve']").trigger("keydown", { key: "Enter" });
    await flushPromises();
    item("chat-approval-ask")!.click();
    await flushPromises();
    expect(w.emitted("setAutoApprove")).toEqual([[true], [false]]);
  });

  it("marks the mode in force", async () => {
    const { item } = await openApprovals(true);
    expect(item("chat-approval-auto")?.querySelector("svg")).not.toBeNull();
    expect(item("chat-approval-ask")?.querySelector("svg")).toBeNull();
  });
});

describe("ChatComposer assistant setup", () => {
  it("ends the assistant list with a link to Settings → Assistant", async () => {
    const router = testRouter();
    await router.push("/");
    await router.isReady();
    const w = mountWithRouter(
      {
        modelValue: "",
        provider: "cursor",
        model: null,
        providers: ["cursor"],
        models: {},
        providerLocked: false,
        streaming: false,
        blocked: null,
        locked: null,
        attachments: [],
        attaching: false,
        references: [],
        autoApprove: false,
      },
      { attachTo: document.body, router },
    );
    await openPicker(w);
    const item = inBody("[data-testid='chat-agent-setup']")[0]!;
    expect(item.textContent?.trim()).toBe("Manage assistants…");
    item.click();
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/settings?tab=assistant");
    // Picker must not ask the chat to open the setup dialog (Settings owns setup).
    expect(w.emitted("setup")).toBeUndefined();
    expect(w.find("[data-testid='chat-agent']").attributes("data-provider")).toBe("cursor");
  });

  it("uses assistant wording, never developer jargon", () => {
    const w = mountComposer(false);
    const input = w.find<HTMLTextAreaElement>("[data-testid='chat-input']");
    expect(input.attributes("placeholder")).toBe("Ask your assistant to change your site");
    expect(w.find("[data-testid='chat-agent']").attributes("aria-label")).toBe("Assistant and model");
    const text = w.text().toLowerCase();
    for (const word of ["agent", "cli", "acp", "sdk", "npx", "path"]) {
      expect(text).not.toContain(word);
    }
  });
});

describe("ChatComposer model groups", () => {
  it("lists provider tabs; models and search share one panel", async () => {
    const w = mountWithRouter(
      {
        modelValue: "",
        provider: "opencode",
        model: null,
        providers: ["opencode"],
        models: {
          opencode: [
            { id: "deepseek/deepseek-flash", name: "deepseek/deepseek-flash" },
            { id: "opencode-go/beam-free", name: "opencode-go/beam-free" },
          ],
        },
        providerLocked: false,
        streaming: false,
        blocked: null,
        attachments: [],
        attaching: false,
        references: [],
        autoApprove: false,
      },
      { attachTo: document.body },
    );
    await openPicker(w);

    expect(inBody("[data-testid='chat-agent-sub'][data-provider='opencode']")).toHaveLength(1);
    expect(inBody("input[data-testid='chat-model-search']")).toHaveLength(1);

    const subs = inBody("[data-testid='chat-model-sub']").map((el) =>
      el.getAttribute("data-model-provider"),
    );
    expect(subs).toEqual(["deepseek", "opencode-go"]);

    const topLabels = inBody("[data-testid='chat-model-item']").map((el) =>
      el.querySelector("[data-testid='chat-model-label']")?.textContent?.trim(),
    );
    expect(topLabels).toContain("Default");
    expect(topLabels).not.toContain("deepseek-flash");

    const nested = inBody("[data-testid='chat-model-sub-item']").map((el) =>
      el.querySelector("[data-testid='chat-model-label']")?.textContent?.trim(),
    );
    expect(nested).toEqual(["deepseek-flash", "beam-free"]);
  });

  it("shows every assistant as a tab when several are available", async () => {
    const w = mountWithRouter(
      {
        modelValue: "",
        provider: "cursor",
        model: null,
        providers: ["cursor", "claude", "opencode"],
        models: {
          cursor: [{ id: "cursor-smart", name: "Smart" }],
          claude: [{ id: "sonnet", name: "Sonnet" }],
          opencode: [{ id: "deepseek/flash", name: "deepseek/flash" }],
        },
        providerLocked: false,
        streaming: false,
        blocked: null,
        attachments: [],
        attaching: false,
        references: [],
        autoApprove: false,
      },
      { attachTo: document.body },
    );
    await openPicker(w);

    const agents = inBody("[data-testid='chat-agent-sub']").map((el) =>
      el.getAttribute("data-provider"),
    );
    expect(agents).toEqual(["cursor", "claude", "opencode"]);
    expect(inBody("[data-testid='chat-model-item'][data-value='cursor:default']")).toHaveLength(1);
    inBody("[data-testid='chat-agent-sub'][data-provider='opencode']")[0]!.click();
    await flushPromises();
    expect(inBody("[data-testid='chat-model-sub'][data-model-provider='deepseek']")).toHaveLength(1);
  });
});

describe("ChatComposer model favorites", () => {
  beforeEach(() => localStorage.clear());

  it("lists starred models on the favorites tab", async () => {
    const w = mountWithRouter(
      {
        modelValue: "",
        provider: "claude",
        model: "sonnet",
        providers: ["cursor", "claude"],
        models: {
          cursor: [{ id: "cursor-smart", name: "Smart" }],
          claude: [{ id: "sonnet", name: "Sonnet" }],
        },
        providerLocked: false,
        streaming: false,
        blocked: null,
        attachments: [],
        attaching: false,
        references: [],
        autoApprove: false,
      },
      { attachTo: document.body },
    );
    await openPicker(w);
    inBody("[data-testid='chat-agent-sub'][data-provider='cursor']")[0]!.click();
    await flushPromises();
    const star = inBody("[data-testid='chat-model-favorite'][data-value='cursor:cursor-smart']")[0]!;
    star.click();
    await flushPromises();
    inBody("[data-testid='chat-model-tab-favorites']")[0]!.click();
    await flushPromises();
    expect(
      inBody("[data-testid='chat-model-item'], [data-testid='chat-model-sub-item']").map((el) => el.dataset.value),
    ).toEqual(["cursor:cursor-smart"]);
    const search = inBody("input[data-testid='chat-model-search']")[0] as HTMLInputElement;
    expect(search.placeholder).toBe("Search favorites…");
  });
});

describe("ChatComposer model picker", () => {
  const props = {
    modelValue: "",
    provider: "claude",
    model: "sonnet",
    providers: ["cursor", "claude"],
    models: { cursor: [{ id: "cursor-smart", name: "Smart" }], claude: [{ id: "sonnet", name: "Sonnet" }] },
    providerLocked: false,
    streaming: false,
    blocked: null,
    attachments: [],
    attaching: false,
    references: [],
    autoApprove: false,
  };

  it("checks the selected provider and model, and picks across providers", async () => {
    const w = mountWithRouter(props, { attachTo: document.body });
    await openPicker(w);
    const tab = (p: string) => inBody(`[data-testid='chat-agent-sub'][data-provider='${p}']`)[0]!;
    expect(tab("claude").getAttribute("aria-selected")).toBe("true");
    expect(tab("cursor").getAttribute("aria-selected")).toBe("false");
    const row = (value: string) => inBody(`[data-value='${value}']`)[0]!;
    const checked = (value: string) => row(value).getAttribute("aria-selected") === "true";
    expect(checked("claude:sonnet")).toBe(true);
    expect(checked("claude:default")).toBe(false);
    tab("cursor").click();
    await flushPromises();
    expect(checked("cursor:cursor-smart")).toBe(false);
    tab("claude").click();
    await flushPromises();
    tab("cursor").click();
    await flushPromises();
    row("cursor:cursor-smart").click();
    await flushPromises();
    expect(w.emitted("update:provider")).toEqual([["cursor"]]);
    expect(w.emitted("update:model")).toEqual([["cursor-smart"]]);
  });

  it("filters the active tab's models with the search box", async () => {
    const w = mountWithRouter(
      {
        ...props,
        provider: "opencode",
        model: null,
        providers: ["opencode"],
        models: { opencode: [{ id: "deepseek/flash", name: "deepseek/flash" }, { id: "qwen/coder", name: "qwen/coder" }] },
      },
      { attachTo: document.body },
    );
    await openPicker(w);
    const search = inBody("input[data-testid='chat-model-search']")[0] as HTMLInputElement;
    expect(search.placeholder).toBe("Search OpenCode models…");
    search.value = "qwen";
    search.dispatchEvent(new Event("input"));
    await flushPromises();
    expect(inBody("[data-testid='chat-model-sub-item']").map((e) => e.dataset.value)).toEqual(["opencode:qwen/coder"]);
    expect(inBody("[data-testid='chat-model-sub']")).toHaveLength(0);
  });
});

describe("ChatComposer send and stop", () => {
  const base = {
    modelValue: "hi",
    provider: "cursor",
    model: null,
    providers: ["cursor"],
    models: {},
    providerLocked: false,
    blocked: null,
    attachments: [],
    attaching: false,
    references: [],
    autoApprove: false,
  };

  it("sends with UChatPromptSubmit while idle", async () => {
    const w = mountWithRouter({ ...base, streaming: false });
    const send = w.get("[data-testid='chat-send']");
    expect(send.attributes("aria-label")).toBe("Send");
    expect(w.find("[data-testid='chat-stop']").exists()).toBe(false);
    await send.trigger("click");
    expect(w.emitted("submit")).toEqual([["hi"]]);
  });

  it("queues and stops while a turn runs", async () => {
    const w = mountWithRouter({ ...base, streaming: true });
    expect(w.find("[data-testid='chat-send']").exists()).toBe(false);
    await w.get("[data-testid='chat-queue']").trigger("click");
    expect(w.emitted("submit")).toEqual([["hi"]]);
    const stop = w.get("[data-testid='chat-stop']");
    expect(stop.attributes("aria-label")).toBe("Stop");
    await stop.trigger("click");
    expect(w.emitted("stop")).toHaveLength(1);
  });

  it("offers Resume thread when the queue is held and the draft is empty", async () => {
    const w = mountWithRouter({ ...base, modelValue: "", streaming: false, canResume: true });
    const resume = w.get("[data-testid='chat-resume']");
    expect(resume.attributes("aria-label")).toBe("Resume thread");
    expect(w.find("[data-testid='chat-send']").exists()).toBe(false);
    await resume.trigger("click");
    expect(w.emitted("resume")).toHaveLength(1);
    await w.find("[data-testid='chat-input']").trigger("keydown", { key: "Enter" });
    expect(w.emitted("resume")).toHaveLength(2);
  });

  it("keeps Send when the queue is held but the draft has text", async () => {
    const w = mountWithRouter({ ...base, modelValue: "hi", streaming: false, canResume: true });
    expect(w.find("[data-testid='chat-resume']").exists()).toBe(false);
    expect(w.find("[data-testid='chat-send']").exists()).toBe(true);
  });
});
