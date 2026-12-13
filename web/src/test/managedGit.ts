// Test-only: put orso's own git (macOS) in a phase through the runtime store, the way
// `GET /api/setup/runtimes` and `setup.runtime` events do in the app.
import type { RuntimeStatus } from "@/core/types";
import { useAssistantStore } from "@/modules/assistant";

function setGit(git: RuntimeStatus) {
  const store = useAssistantStore();
  store.snapshot = { node: null, providers: [], ...store.snapshot, git };
}

/** Managed git is downloading, `progress`% in: "Downloading Git…" states show. */
export function gitDownloading(progress = 40) {
  setGit({ phase: "downloading", version: null, source: null, progress, message: null });
}

/** Managed git is installed: controls that need git turn on. */
export function gitInstalled() {
  setGit({ phase: "ready", version: "2.56.1", source: "managed", progress: null, message: null });
}
