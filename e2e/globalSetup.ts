// Runs once per Playwright run, before any worker starts. Waits for the machine-wide e2e lock
// (fixtures/e2eLock.ts), so only one e2e run uses this machine at a time, and returns the
// teardown that frees it once every spec is done.
import { acquireE2eLock, lockPathFromEnv } from "./fixtures/e2eLock";

export default async function globalSetup(): Promise<() => void> {
  const lockPath = lockPathFromEnv(process.env);
  const release = lockPath ? await acquireE2eLock({ path: lockPath }) : () => {};
  // Teardown doesn't run if the run is cut short; free the lock on any exit too.
  process.on("exit", release);
  return release;
}
