import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, utimesSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { describe, expect, it } from "vitest";

import { acquireE2eLock, lockPathFromEnv } from "./e2eLock";

function freshPath(): string {
  return path.join(mkdtempSync(path.join(tmpdir(), "orso-lock-test-")), "e2e.lock");
}

function holdAs(lock: string, pid: number): void {
  mkdirSync(lock);
  writeFileSync(path.join(lock, "owner.json"), JSON.stringify({ pid, cwd: "/elsewhere", started: Date.now() }));
}

const ownerPid = (lock: string): number => JSON.parse(readFileSync(path.join(lock, "owner.json"), "utf8")).pid;
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));

describe("e2eLock", () => {
  it("takes a free lock at once, owned by this run, and releases it", async () => {
    const lock = freshPath();
    const release = await acquireE2eLock({ path: lock, pid: 4242, log: () => {} });
    expect(ownerPid(lock)).toBe(4242);
    release();
    expect(existsSync(lock)).toBe(false);
  });

  it("waits while another live run holds the lock, says who, and starts once it is released", async () => {
    const lock = freshPath();
    holdAs(lock, 111);
    const logs: string[] = [];
    let acquired = false;
    const pending = acquireE2eLock({ path: lock, pid: 222, isAlive: () => true, pollMs: 5, log: (m) => logs.push(m) }).then(
      (release) => {
        acquired = true;
        return release;
      },
    );
    await wait(40);
    expect(acquired, "must not start while the other run holds the lock").toBe(false);
    expect(logs.join("\n")).toMatch(/pid 111/);
    expect(logs.join("\n")).toMatch(/\/elsewhere/);

    rmSync(lock, { recursive: true }); // the other run finishes
    const release = await pending;
    expect(ownerPid(lock)).toBe(222);
    release();
  });

  it("takes over a lock left by a run that died", async () => {
    const lock = freshPath();
    holdAs(lock, 999_999);
    const logs: string[] = [];
    const release = await acquireE2eLock({
      path: lock,
      pid: 333,
      isAlive: (pid) => pid !== 999_999,
      pollMs: 5,
      log: (m) => logs.push(m),
    });
    expect(ownerPid(lock)).toBe(333);
    expect(logs.join("\n")).toMatch(/pid 999999\) is no longer running/);
    release();
  });

  it("waits on a lock with no owner yet while it is fresh, and takes it over once old", async () => {
    const lock = freshPath();
    mkdirSync(lock); // another run is between creating the lock and writing its owner
    let acquired = false;
    const pending = acquireE2eLock({ path: lock, pid: 444, pollMs: 5, staleNoOwnerMs: 60_000, log: () => {} }).then(
      (release) => {
        acquired = true;
        return release;
      },
    );
    await wait(30);
    expect(acquired).toBe(false);
    const old = new Date(Date.now() - 120_000);
    utimesSync(lock, old, old);
    const release = await pending;
    expect(ownerPid(lock)).toBe(444);
    release();
  });

  it("leaves a lock on release that another run has since taken", async () => {
    const lock = freshPath();
    const release = await acquireE2eLock({ path: lock, pid: 555, log: () => {} });
    writeFileSync(path.join(lock, "owner.json"), JSON.stringify({ pid: 666, cwd: "/other", started: Date.now() }));
    release();
    expect(existsSync(lock)).toBe(true);
  });

  it("is on by default at one machine-wide path, can move, and can be turned off", () => {
    expect(lockPathFromEnv({})).toBe("/tmp/orso-e2e.lock");
    expect(lockPathFromEnv({ ORSO_E2E_LOCK: "/x/y.lock" })).toBe("/x/y.lock");
    expect(lockPathFromEnv({ ORSO_E2E_LOCK: "off" })).toBeNull();
    expect(lockPathFromEnv({ ORSO_E2E_LOCK: "0" })).toBeNull();
  });

  it("re-checks a dead lock before taking it over, so a run that took it first keeps it", async () => {
    const lock = freshPath();
    holdAs(lock, 999_999);
    let releaseA: (() => void) | undefined;
    let bAcquired = false;
    // B sees the dead owner; at that moment A also finds it dead and takes over first (A's
    // acquire runs synchronously inside B's check, before B reaches its own takeover).
    const pendingB = acquireE2eLock({
      path: lock,
      pid: 2,
      pollMs: 5,
      log: () => {},
      isAlive: (pid) => {
        if (pid === 999_999 && !releaseA) {
          void acquireE2eLock({ path: lock, pid: 1, isAlive: (p) => p !== 999_999, log: () => {} }).then((r) => {
            releaseA = r;
          });
        }
        return pid !== 999_999;
      },
    }).then((release) => {
      bAcquired = true;
      return release;
    });
    await wait(40);
    expect(ownerPid(lock), "A holds the lock").toBe(1);
    expect(bAcquired, "B must wait for A, not delete its fresh lock").toBe(false);
    releaseA?.();
    const releaseB = await pendingB;
    expect(ownerPid(lock)).toBe(2);
    releaseB();
  });

  it("doesn't take over while another run holds the takeover guard, and clears a guard left by a dead run", async () => {
    const lock = freshPath();
    holdAs(lock, 999_999);
    const guard = `${lock}.takeover`;
    mkdirSync(guard); // another waiting run is mid-takeover
    let acquired = false;
    const pending = acquireE2eLock({
      path: lock,
      pid: 3,
      pollMs: 5,
      log: () => {},
      isAlive: (pid) => pid !== 999_999,
    }).then((release) => {
      acquired = true;
      return release;
    });
    await wait(40);
    expect(acquired, "must wait for the run holding the guard").toBe(false);
    expect(ownerPid(lock), "the lock is left to the guard's holder").toBe(999_999);

    const old = new Date(Date.now() - 60_000);
    utimesSync(guard, old, old); // the guard's holder died mid-takeover
    const release = await pending;
    expect(ownerPid(lock)).toBe(3);
    expect(existsSync(guard)).toBe(false);
    release();
  });

  it("refuses a lock path that is a file rather than deleting it", async () => {
    const lock = freshPath();
    writeFileSync(lock, "not a lock");
    await expect(acquireE2eLock({ path: lock, pid: 4, staleNoOwnerMs: 0, log: () => {} })).rejects.toThrow(
      /not a lock folder/,
    );
    expect(readFileSync(lock, "utf8")).toBe("not a lock");
  });

  it("takes over a lock held for hours even if its pid is alive (a reused pid)", async () => {
    const lock = freshPath();
    mkdirSync(lock);
    writeFileSync(
      path.join(lock, "owner.json"),
      JSON.stringify({ pid: 777, cwd: "/old", started: Date.now() - 4 * 60 * 60 * 1000 }),
    );
    const logs: string[] = [];
    const release = await acquireE2eLock({ path: lock, pid: 888, isAlive: () => true, log: (m) => logs.push(m) });
    expect(ownerPid(lock)).toBe(888);
    expect(logs.join("\n")).toMatch(/too long to be live/);
    release();
  });
});
