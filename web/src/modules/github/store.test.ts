// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import { ApiError } from "@/core/api";
import { useGithubStore } from "./store";
import { enableFreshSetup, freshHidesGithubUser } from "@/app/freshSetup";

const ada = { login: "ada", id: 42, name: "Ada", avatarUrl: "a.png" };

function setup(api: Record<string, unknown>) {
  h.daemon = createFakeDaemon(api);
  setActivePinia(createPinia());
  return useGithubStore();
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("github store", () => {
  it("loads status", async () => {
    const gh = setup({ githubStatus: vi.fn(async () => ({ configured: true, deviceFlow: false, source: "cli", user: ada })) });
    await gh.load();
    expect(gh.configured).toBe(true);
    expect(gh.deviceFlow).toBe(false);
    expect(gh.source).toBe("cli");
    expect(gh.user).toEqual(ada);
  });

  it("loadSetup caches setup status and github account", async () => {
    const setupStatus = {
      git: true,
      gh: true,
      githubSignedIn: true,
      providers: [],
      projectsDir: "/Users/ada/orso-projects",
    };
    const gh = setup({
      setupStatus: vi.fn(async () => setupStatus),
      githubStatus: vi.fn(async () => ({ configured: true, deviceFlow: true, source: "oauth", user: ada })),
    });
    expect(gh.setup).toBeNull();
    await gh.loadSetup();
    expect(gh.setup).toEqual(setupStatus);
    expect(gh.user).toEqual(ada);
    expect(gh.setupError).toBe(false);
  });

  it("loadSetup records a failure when setup status cannot be fetched", async () => {
    const gh = setup({
      setupStatus: vi.fn(async () => {
        throw new Error("daemon down");
      }),
      githubStatus: vi.fn(async () => ({ configured: false, deviceFlow: false, source: null, user: null })),
    });
    await gh.loadSetup();
    expect(gh.setup).toBeNull();
    expect(gh.setupError).toBe(true);
  });

  it("polls the device flow at the given interval until signed in", async () => {
    const poll = vi
      .fn()
      .mockResolvedValueOnce({ status: "pending" })
      .mockResolvedValueOnce({ status: "slowDown", interval: 10 })
      .mockResolvedValueOnce({ status: "signedIn", user: ada });
    const gh = setup({
      githubDeviceStart: vi.fn(async () => ({
        userCode: "ABCD-1234", verificationUri: "https://github.com/login/device",
        expiresIn: 900, interval: 5,
      })),
      githubDevicePoll: poll,
    });
    await gh.signIn();
    expect(gh.device?.userCode).toBe("ABCD-1234");

    await vi.advanceTimersByTimeAsync(4999);
    expect(poll).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1); // 5s: pending
    expect(poll).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(5000); // 10s: slowDown → next in 10s
    expect(poll).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(9999);
    expect(poll).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(poll).toHaveBeenCalledTimes(3);
    expect(gh.user).toEqual(ada);
    expect(gh.device).toBeNull();
  });

  it("reports an expired code and stops polling", async () => {
    const poll = vi.fn(async () => ({ status: "expired" }));
    const gh = setup({
      githubDeviceStart: vi.fn(async () => ({ userCode: "X", verificationUri: "u", expiresIn: 1, interval: 1 })),
      githubDevicePoll: poll,
    });
    await gh.signIn();
    await vi.advanceTimersByTimeAsync(5000);
    expect(poll).toHaveBeenCalledTimes(1);
    expect(gh.device).toBeNull();
    expect(gh.error).toMatch(/expired/);
  });

  it("cancel stops polling", async () => {
    const poll = vi.fn(async () => ({ status: "pending" }));
    const gh = setup({
      githubDeviceStart: vi.fn(async () => ({ userCode: "X", verificationUri: "u", expiresIn: 900, interval: 1 })),
      githubDevicePoll: poll,
    });
    await gh.signIn();
    gh.cancel();
    await vi.advanceTimersByTimeAsync(5000);
    expect(poll).not.toHaveBeenCalled();
  });

  it("a status check that started before sign-in finished doesn't sign the user back out", async () => {
    let answer!: (s: unknown) => void;
    const gh = setup({
      // Only this first check hangs; the sign-in's own status read answers at once.
      githubStatus: vi
        .fn(async () => ({ configured: true, deviceFlow: true, source: "oauth", user: ada }))
        .mockImplementationOnce(() => new Promise((r) => (answer = r as (s: unknown) => void))),
      githubDeviceStart: vi.fn(async () => ({ userCode: "C", verificationUri: "https://github.com/login/device", expiresIn: 900, interval: 1 })),
      githubDevicePoll: vi.fn(async () => ({ status: "signedIn", user: ada })),
    });
    const stale = gh.load();
    await gh.signIn();
    await vi.advanceTimersByTimeAsync(1000);
    expect(gh.user).toEqual(ada);
    answer({ configured: true, deviceFlow: true, source: null, user: null });
    await stale;
    expect(gh.user).toEqual(ada);
    expect(gh.source).toBe("oauth");
  });

  it("loads where to manage repository access with the status", async () => {
    const url = "https://github.com/apps/projectorso/installations/new";
    const gh = setup({
      githubStatus: vi.fn(async () => ({ configured: true, deviceFlow: true, source: "oauth", user: ada, manageAccessUrl: url })),
    });
    await gh.load();
    expect(gh.manageAccessUrl).toBe(url);
  });

  it("loads where to manage repository access, and an in-app sign-in fetches it", async () => {
    const url = "https://github.com/apps/projectorso/installations/new";
    const githubStatus = vi
      .fn()
      .mockResolvedValue({ configured: true, deviceFlow: true, source: null, user: null })
      .mockResolvedValueOnce({ configured: true, deviceFlow: true, source: null, user: null })
      .mockResolvedValueOnce({ configured: true, deviceFlow: true, source: "oauth", user: ada, manageAccessUrl: url });
    const gh = setup({
      githubStatus,
      githubDeviceStart: vi.fn(async () => ({ userCode: "C", verificationUri: "u", expiresIn: 900, interval: 1 })),
      githubDevicePoll: vi.fn(async () => ({ status: "signedIn", user: ada })),
      githubSignOut: vi.fn(async () => {}),
    });
    await gh.load();
    expect(gh.manageAccessUrl).toBeNull();
    await gh.signIn();
    await vi.advanceTimersByTimeAsync(1000);
    expect(gh.manageAccessUrl).toBe(url);

    await gh.signOut();
    await flushPromises();
    expect(gh.manageAccessUrl).toBeNull();
  });

  it("a sign-out while the post-sign-in status read is in flight keeps the link cleared", async () => {
    const url = "https://github.com/apps/projectorso/installations/new";
    let answer!: (s: unknown) => void;
    const gh = setup({
      githubStatus: vi
        .fn(async () => ({ configured: true, deviceFlow: true, source: null, user: null }))
        .mockImplementationOnce(() => new Promise((r) => (answer = r as (s: unknown) => void))),
      githubDeviceStart: vi.fn(async () => ({ userCode: "C", verificationUri: "u", expiresIn: 900, interval: 1 })),
      githubDevicePoll: vi.fn(async () => ({ status: "signedIn", user: ada })),
      githubSignOut: vi.fn(async () => {}),
    });
    await gh.signIn();
    await vi.advanceTimersByTimeAsync(1000);
    await gh.signOut();
    answer({ configured: true, deviceFlow: true, source: "oauth", user: ada, manageAccessUrl: url });
    await flushPromises();
    expect(gh.manageAccessUrl).toBeNull();
  });

  it("in dev fresh setup, an in-app sign-in counts as the GitHub sign-in step done", async () => {
    enableFreshSetup(true);
    const gh = setup({
      githubDeviceStart: vi.fn(async () => ({ userCode: "C", verificationUri: "u", expiresIn: 900, interval: 1 })),
      githubDevicePoll: vi.fn(async () => ({ status: "signedIn", user: ada })),
    });
    expect(freshHidesGithubUser()).toBe(true);
    await gh.signIn();
    await vi.advanceTimersByTimeAsync(1000);
    expect(freshHidesGithubUser()).toBe(false);
    enableFreshSetup(false);
  });

  it("creates a repo under the account", async () => {
    const repo = { fullName: "ada/site", private: false, defaultBranch: "main", canPush: true, pushedAt: null };
    const githubCreateRepo = vi.fn(async () => repo);
    const gh = setup({ githubCreateRepo });
    expect(await gh.createRepo("site", false)).toEqual(repo);
    expect(githubCreateRepo).toHaveBeenCalledWith("site", false);
  });

  it("signs out", async () => {
    const signOut = vi.fn(async () => ({ signedOut: true }));
    const gh = setup({ githubSignOut: signOut });
    gh.user = ada;
    await gh.signOut();
    expect(signOut).toHaveBeenCalled();
    expect(gh.user).toBeNull();
  });

  it("cancel while the device request is pending never starts polling", async () => {
    let resolve!: (v: unknown) => void;
    const poll = vi.fn(async () => ({ status: "pending" }));
    const gh = setup({
      githubDeviceStart: vi.fn(() => new Promise((r) => (resolve = r))),
      githubDevicePoll: poll,
    });
    const p = gh.signIn();
    gh.cancel();
    resolve({ userCode: "X", verificationUri: "u", expiresIn: 900, interval: 1 });
    await p;
    await vi.advanceTimersByTimeAsync(5000);
    expect(poll).not.toHaveBeenCalled();
    expect(gh.device).toBeNull();
  });

  it("ignores the result of a superseded flow's in-flight poll", async () => {
    let resolveOld!: (v: unknown) => void;
    const poll = vi.fn().mockImplementationOnce(() => new Promise((r) => (resolveOld = r)));
    const start = vi
      .fn()
      .mockResolvedValueOnce({ userCode: "OLD", verificationUri: "u", expiresIn: 900, interval: 1 })
      .mockResolvedValueOnce({ userCode: "NEW", verificationUri: "u", expiresIn: 900, interval: 1000 });
    const gh = setup({ githubDeviceStart: start, githubDevicePoll: poll });
    await gh.signIn();
    await vi.advanceTimersByTimeAsync(1000); // old poll now in flight
    expect(poll).toHaveBeenCalledTimes(1);
    gh.cancel();
    await gh.signIn();
    resolveOld({ status: "expired" });
    await flushPromises();
    expect(gh.device?.userCode).toBe("NEW");
    expect(gh.error).toBeNull();
  });

  it("clears the user when the daemon reports the session expired", async () => {
    const gh = setup({
      githubRepos: vi.fn(async () => {
        throw new ApiError("GITHUB_ERR", "your GitHub session expired — sign in again", 400);
      }),
    });
    gh.user = ada;
    await expect(gh.loadRepos()).rejects.toThrow(/expired/);
    expect(gh.user).toBeNull();
    expect(gh.repos).toEqual([]);
    expect(gh.reposLoading).toBe(false);
  });

  it("keeps the user on other repo-list failures", async () => {
    const gh = setup({
      githubRepos: vi.fn(async () => {
        throw new ApiError("GITHUB_ERR", "GitHub is down", 502);
      }),
    });
    gh.user = ada;
    await expect(gh.loadRepos()).rejects.toThrow(/down/);
    expect(gh.user).toEqual(ada);
  });
});
