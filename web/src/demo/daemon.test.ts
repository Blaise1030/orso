// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createApi } from "@/core/api";
import { INSTALL_GUIDES } from "@/modules/assistant";
import { installFakeDaemon } from "./daemon";
import { resetSetup } from "./setup";

const guide = INSTALL_GUIDES.claude!;
const claude = async (api: ReturnType<typeof createApi>) => (await api.setupStatus()).providers.find((p) => p.id === "claude");

describe("demo daemon: the setup screen's 'Run in Terminal'", () => {
  let api: ReturnType<typeof createApi>;
  const real = { fetch: window.fetch, WebSocket: window.WebSocket };
  beforeEach(() => {
    resetSetup();
    vi.stubGlobal("EventSource", class {}); // happy-dom has none; the fake daemon proxies the browser's
    installFakeDaemon();
    api = createApi({ origin: location.origin, token: "" });
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    Object.assign(window, real); // installFakeDaemon wraps these; don't stack a wrapper per test
  });

  it("opens the install command, and the assistant shows as installed a moment later", async () => {
    await expect(api.runInTerminal(guide.install)).resolves.toEqual({ opened: true });
    expect(await claude(api)).toMatchObject({ installed: false });
    await vi.runAllTimersAsync();
    expect(await claude(api)).toMatchObject({ installed: true, signedIn: false });
  });

  it("opens the sign-in command, and the assistant shows as signed in a moment later", async () => {
    await api.runInTerminal(guide.install);
    await vi.runAllTimersAsync();
    await expect(api.runInTerminal(guide.signIn!)).resolves.toEqual({ opened: true });
    expect(await claude(api)).toMatchObject({ signedIn: false });
    await vi.runAllTimersAsync();
    expect(await claude(api)).toMatchObject({ signedIn: true, chatReady: true });
  });

  it("refuses a command that is not a setup step with the real daemon's 400", async () => {
    await expect(api.runInTerminal("rm -rf /")).rejects.toMatchObject({
      status: 400,
      code: "BADREQ",
      message: "orso can't run that command for you",
    });
  });
});
