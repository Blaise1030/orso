import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { INSTALL_GUIDES } from "@/modules/assistant";
import { setupIncomplete } from "@/app/setup";
import * as setup from "./setup";

describe("demo first-run setup", () => {
  beforeEach(() => setup.resetSetup());
  afterEach(() => vi.useRealTimers());

  it("starts like a brand-new machine, so the wizard shows", () => {
    const status = setup.setupStatus();
    expect(status.setupDismissed).toBe(false);
    expect(status.providers.every((p) => !p.installed && !p.chatReady)).toBe(true);
    expect(status.node?.phase).toBe("notDownloaded");
    expect(setup.githubStatus()).toMatchObject({ deviceFlow: true, user: null });
    expect(setupIncomplete(status)).toBe(true);
  });

  it("installs, then signs in, an assistant through the terminal", () => {
    setup.terminalScript(INSTALL_GUIDES.opencode!.install)!.done();
    expect(setup.setupStatus().providers.find((p) => p.id === "opencode")).toMatchObject({ installed: true, chatReady: false });
    setup.terminalScript(INSTALL_GUIDES.opencode!.signIn!)!.done();
    expect(setup.setupStatus().providers.find((p) => p.id === "opencode")).toMatchObject({ signedIn: true, chatReady: true });
    expect(setup.chatProviders().map((p) => p.id)).toEqual(["opencode"]);
    expect(setup.terminalScript("rm -rf /")).toBeNull();
  });

  it("'Run in Terminal' refuses anything but an exact setup command, and changes nothing", async () => {
    vi.useFakeTimers();
    const before = setup.setupStatus();
    const install = INSTALL_GUIDES.claude!.install;
    for (const command of ["rm -rf /", `${install}; rm -rf /`, `rm -rf / && ${install}`, ` ${install}`, ""]) {
      expect(setup.runInTerminal(command).status, command).toBe(400);
    }
    await vi.runAllTimersAsync();
    expect(setup.setupStatus()).toEqual(before);
  });

  it("downloads the site builder with progress events", async () => {
    vi.useFakeTimers();
    const events: unknown[] = [];
    setup.bindSetup((e) => events.push(e));
    expect(setup.downloadNode().phase).toBe("downloading");
    await vi.runAllTimersAsync();
    vi.useRealTimers();
    expect(setup.setupStatus().node?.phase).toBe("ready");
    expect(events.at(-1)).toMatchObject({ runtime: "node", phase: "ready" });
    expect(events.length).toBeGreaterThan(2);
  });

  it("signs in to GitHub on the second poll, without a link out of the demo", () => {
    expect(setup.deviceStart().verificationUri.startsWith("https://")).toBe(false);
    expect(setup.devicePoll().status).toBe("pending");
    expect(setup.devicePoll().status).toBe("signedIn");
    expect(setup.githubStatus().user?.login).toBe("you");
  });

  it("skipping setup still leaves the demo project working", () => {
    setup.dismissSetup();
    const status = setup.setupStatus();
    expect(status.setupDismissed).toBe(true);
    expect(setupIncomplete(status)).toBe(false);
    expect(setup.githubStatus().user).not.toBeNull();
  });
});
