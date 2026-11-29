// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { AcpRegistryAgent, SetupStatus } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import AddAssistantDialog from "./AddAssistantDialog.vue";

enableAutoUnmount(afterEach);
afterEach(() => vi.clearAllMocks());

const q = (sel: string) => document.body.querySelector<HTMLElement>(sel);

const agent = (over: Partial<AcpRegistryAgent> = {}): AcpRegistryAgent => ({
  id: "npx-agent",
  name: "NPX Agent",
  description: "Available everywhere",
  version: "1.2.3",
  license: "MIT",
  licenseUrl: "https://example.com/LICENSE",
  repository: null,
  platforms: ["npx"],
  ...over,
});

function mountDialog(api: Record<string, unknown> = {}) {
  h.daemon = createFakeDaemon({
    setupStatus: vi.fn(async (): Promise<SetupStatus> => ({
      git: true,
      gh: true,
      githubSignedIn: true,
      providers: [],
      projectsDir: "/tmp",
    })),
    setupRuntimes: vi.fn(async () => ({ providers: [] })),
    acpRegistry: vi.fn(async () => [agent()]),
    addLocalAgent: vi.fn(async () => ({ id: "dsh", name: "DSH" })),
    addAcpRegistryAgent: vi.fn(async () => ({ id: "npx-agent", name: "NPX Agent" })),
    ...api,
  });
  setActivePinia(createPinia());
  return mount(AddAssistantDialog, {
    props: { open: true },
    attachTo: document.body,
  });
}

describe("AddAssistantDialog", () => {
  it("opens as a right-side sheet", async () => {
    mountDialog();
    await flushPromises();
    const sheet = q('[data-testid="add-assistant-sheet"]');
    expect(sheet).toBeTruthy();
    expect(q('[data-side="right"]')).toBeTruthy();
    expect(q('[data-testid="add-assistant-sheet-overlay"]')).toBeTruthy();
  });

  it("puts Add in the sheet footer", async () => {
    mountDialog();
    await flushPromises();
    const footer = q('[data-testid="add-assistant-sheet-footer"]');
    expect(footer).toBeTruthy();
    expect(footer!.querySelector('[data-testid="add-assistant-local-submit"]')).toBeTruthy();
    expect(q('[data-testid="add-assistant-local"]')!.querySelector('[data-testid="add-assistant-local-submit"]')).toBeNull();
  });

  it("submits a local assistant", async () => {
    const addLocalAgent = vi.fn(async () => ({ id: "dsh", name: "DSH" }));
    mountDialog({ addLocalAgent });
    await flushPromises();
    const id = q('[data-testid="add-assistant-local-id"]') as HTMLInputElement;
    const name = q('[data-testid="add-assistant-local-name"]') as HTMLInputElement;
    const args = q('[data-testid="add-assistant-local-args"]') as HTMLTextAreaElement;
    id.value = "dsh";
    id.dispatchEvent(new Event("input"));
    name.value = "DSH";
    name.dispatchEvent(new Event("input"));
    args.value = "dsh\nacp";
    args.dispatchEvent(new Event("input"));
    await flushPromises();
    q('[data-testid="add-assistant-local-submit"]')!.click();
    await flushPromises();
    expect(addLocalAgent).toHaveBeenCalledWith({
      id: "dsh",
      displayName: "DSH",
      acp: ["dsh", "acp"],
    });
  });

  it("keeps registry Add disabled until the license is acknowledged", async () => {
    const addAcpRegistryAgent = vi.fn(async () => ({ id: "npx-agent", name: "NPX Agent" }));
    mountDialog({ addAcpRegistryAgent });
    await flushPromises();
    q('[data-testid="add-assistant-tab-registry"]')!.click();
    await flushPromises();
    q('[data-testid="add-assistant-registry-item-npx-agent"]')!.click();
    await flushPromises();
    const submit = q('[data-testid="add-assistant-registry-submit"]') as HTMLButtonElement;
    expect(submit.disabled).toBe(true);
    // Check the license checkbox (Nuxt UI may wrap input).
    const ack = document.body.querySelector<HTMLInputElement>(
      '[data-testid="add-assistant-license-ack"] input',
    )!;
    ack.checked = true;
    ack.dispatchEvent(new Event("change", { bubbles: true }));
    ack.dispatchEvent(new Event("input", { bubbles: true }));
    await flushPromises();
    q('[data-testid="add-assistant-registry-submit"]')!.click();
    await flushPromises();
    expect(addAcpRegistryAgent).toHaveBeenCalledWith("npx-agent", true);
  });
});
