// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import type { RuntimeStatus } from "@/core/types";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { error: vi.fn(), dismiss: vi.fn() } }));

import GitWaiting from "./GitWaiting.vue";
import { useAssistantStore } from "@/modules/assistant";

const git = (patch: Partial<RuntimeStatus>): RuntimeStatus => ({
  phase: "downloading",
  version: null,
  source: null,
  progress: 0,
  message: null,
  ...patch,
});

async function mountWith(status: RuntimeStatus, api: Record<string, unknown> = {}) {
  h.daemon = createFakeDaemon({
    setupStatus: vi.fn(async () => ({ git: false, gh: true, githubSignedIn: true, providers: [], projectsDir: "/p" })),
    setupRuntimes: vi.fn(async () => ({ node: null, git: status, providers: [] })),
    ...api,
  });
  setActivePinia(createPinia());
  await useAssistantStore().load();
  const w = mount(GitWaiting);
  await flushPromises();
  return w;
}

beforeEach(() => {
  vi.clearAllMocks();
});

describe("GitWaiting", () => {
  it("shows the download error with a Retry button when git's download failed (F3.4)", async () => {
    const w = await mountWith(git({ phase: "downloadError", progress: null, message: "checksum mismatch" }));

    expect(w.text()).toContain("We couldn't download Git");
    expect(w.text()).toContain("checksum mismatch");
    expect(w.text()).not.toContain("Downloading Git…");
    expect(w.find("[data-testid='git-retry']").text()).toBe("Retry");
  });

  it("retries git's download from Retry, and goes back to Downloading Git… (F3.4)", async () => {
    let finish: (s: RuntimeStatus) => void = () => {};
    const retryRuntime = vi.fn(() => new Promise<RuntimeStatus>((r) => (finish = r)));
    const w = await mountWith(git({ phase: "downloadError", progress: null, message: "offline" }), { retryRuntime });

    await w.get("[data-testid='git-retry']").trigger("click");
    await flushPromises();

    expect(retryRuntime).toHaveBeenCalledWith("git");
    expect(w.text()).toContain("Downloading Git…");
    expect(w.text()).not.toContain("We couldn't download Git");
    expect(w.find("[data-testid='git-retry']").exists()).toBe(false);
    finish(git({ phase: "ready", version: "2.56.1", source: "managed", progress: null }));
    await flushPromises();
  });
});
