// One e2e run at a time per machine. Agents in parallel worktrees each run the PR gate
// (`just test-affected --e2e`); several suites at once (each with a release daemon, Chromium,
// fake agents and Astro dev servers) overload the machine, and specs that pass alone then fail
// on timing. A run takes the lock in Playwright's global setup, before any daemon or browser
// starts, and frees it at teardown.
//
// The lock is a directory: mkdir either creates it or fails, so two runs can't both take it.
// Inside, owner.json names the run that holds it. A lock whose owner process is gone (a killed
// run) is taken over.
import { mkdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";

type Owner = { pid: number; cwd: string; started: number };

export type LockOptions = {
  path: string;
  pid?: number;
  cwd?: string;
  isAlive?: (pid: number) => boolean;
  pollMs?: number;
  /** How long a lock with no owner.json yet counts as being written by its creator, rather than left half-made. */
  staleNoOwnerMs?: number;
  /** A lock held longer than this is taken over even if its pid is alive: the run died and its pid was reused. */
  maxAgeMs?: number;
  log?: (message: string) => void;
};

// Machine-wide, not os.tmpdir(): on macOS that is per user session, and agents can run with different TMPDIRs.
const DEFAULT_PATH = "/tmp/orso-e2e.lock";

/** `ORSO_E2E_LOCK=off` (or `0`) turns the lock off; any other value is its path. */
export function lockPathFromEnv(env: Record<string, string | undefined>): string | null {
  const value = env.ORSO_E2E_LOCK?.trim();
  if (!value) return DEFAULT_PATH;
  if (value === "off" || value === "0") return null;
  return value;
}

function processAlive(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    // EPERM: the process exists but belongs to someone else.
    return (error as NodeJS.ErrnoException).code === "EPERM";
  }
}

function readOwner(lock: string): Owner | null {
  try {
    return JSON.parse(readFileSync(path.join(lock, "owner.json"), "utf8")) as Owner;
  } catch {
    return null;
  }
}

function ageMs(lock: string): number {
  try {
    return Date.now() - statSync(lock).mtimeMs;
  } catch {
    return 0;
  }
}

function describeOwner(owner: Owner): string {
  return `pid ${owner.pid} in ${owner.cwd}, since ${new Date(owner.started).toLocaleTimeString()}`;
}

/** Resolves once this run holds the lock, with the function that frees it. */
export async function acquireE2eLock(options: LockOptions): Promise<() => void> {
  const lock = options.path;
  const me: Owner = { pid: options.pid ?? process.pid, cwd: options.cwd ?? process.cwd(), started: Date.now() };
  const isAlive = options.isAlive ?? processAlive;
  const pollMs = options.pollMs ?? 1_000;
  const staleNoOwnerMs = options.staleNoOwnerMs ?? 30_000;
  const maxAgeMs = options.maxAgeMs ?? 3 * 60 * 60 * 1000;
  const log = options.log ?? ((message: string) => console.log(message));
  const guard = `${lock}.takeover`;
  const waitStarted = Date.now();
  let lastNotice = 0;

  const take = (): boolean => {
    try {
      mkdirSync(lock);
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "EEXIST") throw error;
      // Never take over (and delete) something that isn't a lock, e.g. ORSO_E2E_LOCK naming a file.
      // (It may be gone again already: the holder just released it. The next poll takes it.)
      if (statSync(lock, { throwIfNoEntry: false })?.isDirectory() === false) throw new Error(`e2e lock: ${lock} exists and is not a lock folder`);
      return false;
    }
    writeFileSync(path.join(lock, "owner.json"), JSON.stringify(me));
    return true;
  };

  // Why the current lock can be taken over, or null while its holder counts as live.
  const staleReason = (): string | null => {
    const owner = readOwner(lock);
    if (!owner) {
      return ageMs(lock) > staleNoOwnerMs ? `${lock} has no owner and is older than ${staleNoOwnerMs / 1000} s` : null;
    }
    if (!isAlive(owner.pid)) return `the run that held it (pid ${owner.pid}) is no longer running`;
    if (Date.now() - owner.started > maxAgeMs) return `it has been held since ${describeOwner(owner)}, too long to be live`;
    return null;
  };

  // Takes over a stale lock. Two waiting runs can both see it stale, so the removal happens under
  // a second lock, `<lock>.takeover`, and only after checking again that the lock is still the
  // stale one: otherwise the slower run would delete the lock the faster one had just taken.
  const takeOver = (): boolean => {
    try {
      mkdirSync(guard);
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "EEXIST") throw error;
      // A guard is held for microseconds; an old one was left by a run that died holding it.
      if (ageMs(guard) > 10_000) rmSync(guard, { recursive: true, force: true });
      return false;
    }
    try {
      const reason = staleReason();
      if (!reason) return false;
      log(`e2e lock: ${reason}; taking it over.`);
      rmSync(lock, { recursive: true, force: true });
      return take();
    } finally {
      rmSync(guard, { recursive: true, force: true });
    }
  };

  for (;;) {
    if (take() || (staleReason() && takeOver())) {
      if (lastNotice) log(`e2e lock: taken after waiting ${Math.round((Date.now() - waitStarted) / 1000)} s.`);
      break;
    }
    if (Date.now() - lastNotice >= 60_000) {
      const owner = readOwner(lock);
      const who = owner ? describeOwner(owner) : "a run that is starting";
      log(`e2e lock: waiting for another e2e run on this machine (${who}). Set ORSO_E2E_LOCK=off to skip.`);
      lastNotice = Date.now();
    }
    await new Promise((resolve) => setTimeout(resolve, pollMs));
  }

  return () => {
    // Only free a lock this run still holds.
    if (readOwner(lock)?.pid === me.pid) rmSync(lock, { recursive: true, force: true });
  };
}
