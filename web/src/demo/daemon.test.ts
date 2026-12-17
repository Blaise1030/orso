// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { createApi } from "@/core/api";
import { INSTALL_GUIDES } from "@/modules/assistant";
import { installFakeDaemon } from "./daemon";
import { resetSetup } from "./setup";

describe("demo daemon", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("answers the setup screen's 'Run in Terminal', and the assistant shows as installed", async () => {
    resetSetup();
    vi.stubGlobal("EventSource", class {}); // happy-dom has none; the fake daemon proxies the browser's
    installFakeDaemon();
    const api = createApi({ origin: location.origin, token: "" });
    vi.useFakeTimers();

    await expect(api.runInTerminal(INSTALL_GUIDES.claude!.install)).resolves.toEqual({ opened: true });
    await vi.runAllTimersAsync();

    const status = await api.setupStatus();
    expect(status.providers.find((p) => p.id === "claude")).toMatchObject({ installed: true });
  });
});
