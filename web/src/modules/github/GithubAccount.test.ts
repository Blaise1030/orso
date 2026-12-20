// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import GithubAccount from "./GithubAccount.vue";

const empty = { render: () => null };
let router: Router;

function mountWith(status: unknown, api: Record<string, unknown> = {}, rail = false) {
  h.daemon = createFakeDaemon({ githubStatus: vi.fn(async () => status), ...api });
  setActivePinia(createPinia());
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: empty },
      { path: "/settings", component: empty },
    ],
  });
  return mount(GithubAccount, { props: { rail }, attachTo: document.body, global: { plugins: [router] } });
}

enableAutoUnmount(afterEach);

describe("GithubAccount", () => {
  it("renders nothing when the daemon has no GitHub status", async () => {
    h.daemon = createFakeDaemon({ githubStatus: vi.fn(async () => { throw new Error("404"); }) });
    setActivePinia(createPinia());
    router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: empty }] });
    const w = mount(GithubAccount, { attachTo: document.body, global: { plugins: [router] } });
    await flushPromises();
    expect(w.find("[data-testid='github-sign-in']").exists()).toBe(false);
  });

  it("signed out, links to Settings → GitHub instead of signing in itself", async () => {
    const start = vi.fn();
    const w = mountWith({ configured: true, deviceFlow: true, source: null, user: null }, { githubDeviceStart: start });
    await flushPromises();
    const connect = w.find("[data-testid='github-sign-in']");
    expect(connect.text()).toContain("Connect GitHub");
    await connect.trigger("click");
    await flushPromises();
    expect(start).not.toHaveBeenCalled();
    expect(router.currentRoute.value.fullPath).toBe("/settings?tab=github");
  });

  it("shows the signed-in account", async () => {
    const w = mountWith({
      configured: true, deviceFlow: true, source: "oauth",
      user: { login: "ada", id: 1, name: "Ada", avatarUrl: "a.png" },
    });
    await flushPromises();
    expect(w.find("[data-testid='github-account']").text()).toContain("Ada");
    await w.find("[data-testid='github-account']").trigger("click");
    await flushPromises();
    expect(document.body.textContent).toContain("Sign out");
  });

  it("in the rail, shows only the avatar, with the name for screen readers and on hover", async () => {
    const w = mountWith(
      {
        configured: true, deviceFlow: true, source: "oauth",
        user: { login: "ada", id: 1, name: "Ada", avatarUrl: "a.png" },
      },
      {},
      true,
    );
    await flushPromises();
    const label = w.get("[data-testid='github-account-label']");
    expect(label.text()).toBe("Ada");
    expect(label.classes()).toContain("sr-only");
    const button = w.get("[data-testid='github-account']");
    expect(button.classes()).toEqual(expect.arrayContaining(["size-7", "rounded-full"]));
    expect(button.attributes("title")).toBe("Ada");
  });

  it("offers Settings in the account menu", async () => {
    const w = mountWith({
      configured: true, deviceFlow: true, source: "oauth",
      user: { login: "ada", id: 1, name: "Ada", avatarUrl: "a.png" },
    });
    await flushPromises();
    await w.find("[data-testid='github-account']").trigger("click");
    await flushPromises();
    const settings = [...document.body.querySelectorAll("[role='menuitem']")].find((m) =>
      m.textContent?.includes("Settings"),
    ) as HTMLElement;
    expect(settings).toBeTruthy();
    settings.click();
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/settings");
  });

  // F1.5
  it("offers Manage repository access in the account menu when the app's page is known", async () => {
    const url = "https://github.com/apps/projectorso/installations/new";
    const w = mountWith({
      configured: true, deviceFlow: true, source: "oauth", manageAccessUrl: url,
      user: { login: "ada", id: 1, name: "Ada", avatarUrl: "a.png" },
    });
    await flushPromises();
    await w.find("[data-testid='github-account']").trigger("click");
    await flushPromises();
    const item = [...document.body.querySelectorAll("[role='menuitem']")].find((m) =>
      m.textContent?.includes("Manage repository access"),
    );
    expect(item?.closest("a")?.getAttribute("href") ?? item?.getAttribute("href")).toBe(url);
  });

  it("has no Manage repository access item without the app's page", async () => {
    const w = mountWith({
      configured: true, deviceFlow: true, source: "oauth",
      user: { login: "ada", id: 1, name: "Ada", avatarUrl: "a.png" },
    });
    await flushPromises();
    await w.find("[data-testid='github-account']").trigger("click");
    await flushPromises();
    expect(document.body.textContent).toContain("Settings");
    expect(document.body.textContent).not.toContain("Manage repository access");
  });

  it("shows the GitHub CLI account without a Sign out item", async () => {
    const w = mountWith({
      configured: true, deviceFlow: false, source: "cli",
      user: { login: "ada", id: 1, name: "Ada", avatarUrl: "a.png" },
    });
    await flushPromises();
    const trigger = w.find("[data-testid='github-account']");
    expect(trigger.text()).toContain("Ada");
    await trigger.trigger("click");
    await flushPromises();
    expect(document.body.textContent).toContain("Signed in with GitHub CLI (gh)");
    expect(document.body.textContent).not.toContain("Sign out");
  });

  it("offers Connect GitHub when only the CLI could sign in and it is logged out", async () => {
    const w = mountWith({ configured: false, deviceFlow: false, source: null, user: null });
    await flushPromises();
    expect(w.find("[data-testid='github-sign-in']").text()).toContain("Connect GitHub");
    expect(w.find("[data-testid='github-account']").exists()).toBe(false);
  });
});
