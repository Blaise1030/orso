// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import ConnectDialog from "./ConnectDialog.vue";
import { entry, uiGlobal } from "./fixtures";
import type { PluginCatalogEntry } from "@/core/types";

let mounted: VueWrapper | null = null;
afterEach(() => {
  mounted?.unmount();
  mounted = null;
  document.body.innerHTML = "";
});

async function open(e: PluginCatalogEntry, extra: Record<string, unknown> = {}) {
  mounted = mount(ConnectDialog, { props: { entry: e, open: true, ...extra }, global: uiGlobal(), attachTo: document.body });
  await flushPromises();
  return { w: mounted, body: new DOMWrapper(document.body) };
}
const btn = (body: DOMWrapper<HTMLElement>, text: string) =>
  body.findAll("button").find((b) => b.text().includes(text));

describe("ConnectDialog", () => {
  it("Sign up opens the referral URL through openUrl", async () => {
    const openUrl = vi.fn();
    const { body } = await open(entry(), { openUrl });
    await btn(body, "Sign up with Resend")!.trigger("click");
    expect(openUrl).toHaveBeenCalledWith("https://resend.com/?ref=orso");
    expect(body.text()).toContain("I already have an account");
    expect(body.text()).toContain("orso earns a referral fee.");
    expect(body.text()).toContain("Adds files to `.agents/skills/resend/`");
  });

  it("hides Sign up without a referral_url", async () => {
    const { body } = await open(entry({ partner: null }));
    expect(btn(body, "Sign up with")).toBeUndefined();
    expect(body.text()).not.toContain("referral fee");
  });

  it("Connect emits confirm", async () => {
    const { w, body } = await open(entry());
    await btn(body, "Connect")!.trigger("click");
    expect(w.emitted("confirm")).toHaveLength(1);
  });

  it("I already have an account hides the signup buttons without confirming", async () => {
    const { w, body } = await open(entry());
    await btn(body, "I already have an account")!.trigger("click");
    expect(w.emitted("confirm")).toBeUndefined();
    expect(btn(body, "Sign up with")).toBeUndefined();
    expect(btn(body, "I already have an account")).toBeUndefined();
    await btn(body, "Connect")!.trigger("click");
    expect(w.emitted("confirm")).toHaveLength(1);
  });

  it("shows the MCP line only for entries with mcp", async () => {
    const line = "Agent tools for this plugin arrive in a later update.";
    const a = await open(entry({ mcp: { transport: "http", url: "https://x", env: [] } }));
    expect(a.body.text()).toContain(line);
    a.w.unmount();
    document.body.innerHTML = "";
    const b = await open(entry());
    expect(b.body.text()).not.toContain(line);
  });

  it("maps error reasons to copy", async () => {
    const err = Object.assign(new Error("raw"), { reason: "unsafe_skill" });
    const { body } = await open(entry(), { error: err });
    expect(body.text()).toContain("The plugin package contains files orso won't install.");
  });
});
