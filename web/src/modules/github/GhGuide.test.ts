// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { SetupStatus } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import GhGuide from "./GhGuide.vue";
import { GH_COMMANDS, GH_GUIDE_POLL_MS } from "./guide";

const signedOut = { configured: false, deviceFlow: false, source: null, user: null };

const setup = (over: Partial<SetupStatus> = {}): SetupStatus => ({
  git: true,
  gh: false,
  githubSignedIn: false,
  providers: [],
  projectsDir: "/p",
  ...over,
});

function mountGuide(
  setupStatus: () => Promise<SetupStatus>,
  githubStatus: () => Promise<unknown> = async () => signedOut,
  api: Record<string, unknown> = {},
) {
  const setupSpy = vi.fn(setupStatus);
  h.daemon = createFakeDaemon({ setupStatus: setupSpy, githubStatus: vi.fn(githubStatus), ...api });
  setActivePinia(createPinia());
  return { w: mount(GhGuide, { attachTo: document.body }), setupSpy };
}

enableAutoUnmount(afterEach);
afterEach(() => vi.useRealTimers());

describe("GhGuide", () => {
  it("shows the gh install and sign-in commands when neither is done", async () => {
    const { w } = mountGuide(async () => setup());
    await flushPromises();
    expect(w.find("[data-testid='github-guide-git']").exists()).toBe(false);
    expect(w.get("[data-testid='github-guide-install']").text()).toContain(GH_COMMANDS.install);
    expect(w.get("[data-testid='github-guide-install']").text()).toContain("No Homebrew?");
    expect(w.get("[data-testid='github-guide-sign-in']").text()).toContain(GH_COMMANDS.signIn);
  });

  it("F1.6: has no Git step and no xcode-select command when the Mac has no git", async () => {
    const { w } = mountGuide(async () => setup({ git: false }));
    await flushPromises();
    const steps = w.findAll("li").map((li) => li.attributes("data-testid"));
    expect(steps).toEqual(["github-guide-install", "github-guide-sign-in"]);
    expect(w.text()).not.toContain("xcode-select");
    expect(w.get("[data-testid='github-guide-install']").text()).toContain("Run this in Terminal:");
  });

  it("F1.6: renders nothing once gh and the account are ready, whatever git says", async () => {
    const { w } = mountGuide(async () => setup({ git: false, gh: true, githubSignedIn: true }));
    await flushPromises();
    expect(w.find("[data-testid='github-guide']").exists()).toBe(false);
  });

  it("ticks the install step once gh is found", async () => {
    const { w } = mountGuide(async () => setup({ gh: true }));
    await flushPromises();
    expect(w.get("[data-testid='github-guide-install']").attributes("data-done")).toBe("true");
    expect(w.get("[data-testid='github-guide-install']").text()).toContain("The GitHub tools are installed");
    expect(w.get("[data-testid='github-guide-sign-in']").attributes("data-done")).toBeUndefined();
  });

  it("renders nothing once Git, gh and the account are ready", async () => {
    const { w } = mountGuide(async () => setup({ gh: true, githubSignedIn: true }));
    await flushPromises();
    expect(w.find("[data-testid='github-guide']").exists()).toBe(false);
  });

  it("re-checks every few seconds until signed in, then stops", async () => {
    vi.useFakeTimers();
    let signedIn = false;
    const { setupSpy } = mountGuide(async () => setup({ gh: true, githubSignedIn: signedIn }));
    await vi.advanceTimersByTimeAsync(0);
    const first = setupSpy.mock.calls.length;

    await vi.advanceTimersByTimeAsync(GH_GUIDE_POLL_MS);
    expect(setupSpy.mock.calls.length).toBe(first + 1);

    signedIn = true;
    await vi.advanceTimersByTimeAsync(GH_GUIDE_POLL_MS);
    const done = setupSpy.mock.calls.length;
    await vi.advanceTimersByTimeAsync(GH_GUIDE_POLL_MS * 3);
    expect(setupSpy.mock.calls.length).toBe(done);
  });

  describe("with orso's own GitHub sign-in", () => {
    const deviceFlow = async () => ({ ...signedOut, configured: true, deviceFlow: true });

    it("has no install step, so a Mac without gh can sign in", async () => {
      const { w } = mountGuide(async () => setup(), deviceFlow);
      await flushPromises();
      expect(w.findAll("li").map((li) => li.attributes("data-testid"))).toEqual(["github-guide-sign-in"]);
      expect(w.text()).not.toContain(GH_COMMANDS.install);
      expect(w.text()).not.toContain(GH_COMMANDS.signIn);
      expect(w.find("[data-testid='github-guide-sign-in-button']").exists()).toBe(true);
    });

    it("shows the one-time code and GitHub link, then ticks off once approved", async () => {
      vi.useFakeTimers();
      const githubDevicePoll = vi
        .fn()
        .mockResolvedValueOnce({ status: "pending" })
        .mockResolvedValueOnce({ status: "signedIn", user: { login: "ada", id: 1, name: null, avatarUrl: "" } });
      const writeText = vi.fn(async () => {});
      Object.defineProperty(window.navigator, "clipboard", { configurable: true, value: { writeText } });
      const { w } = mountGuide(async () => setup(), deviceFlow, {
        githubDeviceStart: vi.fn(async () => ({
          userCode: "ABCD-1234",
          verificationUri: "https://github.com/login/device",
          expiresIn: 900,
          interval: 5,
        })),
        githubDevicePoll,
      });
      await vi.advanceTimersByTimeAsync(0);
      await w.get("[data-testid='github-guide-sign-in-button']").trigger("click");
      await vi.advanceTimersByTimeAsync(0);
      expect(w.get("[data-testid='github-guide-code']").text()).toBe("ABCD-1234");
      await w.get("[data-testid='github-guide-code-copy']").trigger("click");
      expect(writeText).toHaveBeenCalledWith("ABCD-1234");
      expect(w.get("[data-testid='github-guide-open']").attributes("href")).toBe("https://github.com/login/device");
      await vi.advanceTimersByTimeAsync(10_000);
      expect(githubDevicePoll).toHaveBeenCalledTimes(2);
      expect(w.find("[data-testid='github-guide']").exists()).toBe(false);
    });

    it("has no Check again footer: the sign-in finishes by itself", async () => {
      const { w } = mountGuide(async () => setup(), deviceFlow);
      await flushPromises();
      expect(w.find("[data-testid='github-guide-recheck']").exists()).toBe(false);
    });

    it("offers no Open GitHub link for an address that isn't https", async () => {
      const { w } = mountGuide(async () => setup(), deviceFlow, {
        githubDeviceStart: vi.fn(async () => ({
          userCode: "ABCD-1234",
          verificationUri: "javascript:alert(1)",
          expiresIn: 900,
          interval: 5,
        })),
        githubDevicePoll: vi.fn(async () => ({ status: "pending" })),
      });
      await flushPromises();
      await w.get("[data-testid='github-guide-sign-in-button']").trigger("click");
      await flushPromises();
      expect(w.get("[data-testid='github-guide-code']").text()).toBe("ABCD-1234");
      expect(w.find("[data-testid='github-guide-open']").exists()).toBe(false);
    });

    it("F3.2: says why the old sign-in was dropped and links to GitHub's app settings", async () => {
      const { w } = mountGuide(async () => setup(), async () => ({ ...(await deviceFlow()), notice: "reauthRepoAccess" }));
      await flushPromises();
      const notice = w.get("[data-testid='github-reauth-notice']");
      expect(notice.text()).toBe(
        "orso now asks GitHub for access to only the repositories you choose. Sign in again to pick them, then remove the old orso app under GitHub → Settings → Applications → Authorized OAuth Apps.",
      );
      expect(notice.get("a").attributes("href")).toBe("https://github.com/settings/applications");
      expect(w.find("[data-testid='github-guide-sign-in-button']").exists()).toBe(true);
    });

    it("F3.2: shows no notice when no old sign-in was dropped", async () => {
      const { w } = mountGuide(async () => setup(), deviceFlow);
      await flushPromises();
      expect(w.find("[data-testid='github-reauth-notice']").exists()).toBe(false);
    });

    it("shows why sign-in failed and offers it again", async () => {
      const { w } = mountGuide(async () => setup(), deviceFlow, {
        githubDeviceStart: vi.fn(async () => {
          throw new Error("GitHub is unreachable");
        }),
      });
      await flushPromises();
      await w.get("[data-testid='github-guide-sign-in-button']").trigger("click");
      await flushPromises();
      expect(w.get("[data-testid='github-guide-sign-in']").text()).toContain("GitHub is unreachable");
      expect(w.find("[data-testid='github-guide-sign-in-button']").exists()).toBe(true);
    });
  });
});
