// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { SetupProvider, SetupStatus } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import { useAssistantStore } from "@/modules/assistant/store";
import { useAgentProvidersStore } from "./providers";

function provider(id: string, over: Partial<SetupProvider> = {}): SetupProvider {
  return {
    id,
    name: id,
    available: true,
    installed: true,
    signedIn: true,
    chatReady: true,
    freeModels: false,
    reason: null,
    runtime: { phase: "ready", version: "1", source: "system", progress: null, message: null },
    ...over,
  };
}

describe("agentProviders ready list", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it("includes a user-added chat-ready assistant outside the built-in four", async () => {
    h.daemon = createFakeDaemon({
      setupStatus: vi.fn(async (): Promise<SetupStatus> => ({
        git: true,
        gh: true,
        githubSignedIn: true,
        providers: [
          provider("opencode", { freeModels: true }),
          provider("dsh", { name: "DSH", source: "local" }),
        ],
        projectsDir: "/tmp",
        assistantOrder: ["dsh", "opencode"],
      })),
      setupRuntimes: vi.fn(async () => ({ providers: [] })),
      chatProviders: vi.fn(async () => [
        { id: "opencode", command: ["opencode"], acp: ["opencode", "acp"] },
        { id: "dsh", command: ["dsh"], acp: ["dsh", "acp"], displayName: "DSH" },
      ]),
    });
    const assistant = useAssistantStore();
    await assistant.load();
    const agents = useAgentProvidersStore();
    await agents.loadProviders();
    expect(agents.ready).toContain("dsh");
    expect(agents.ready[0]).toBe("dsh");
  });
});
