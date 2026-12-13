// Test-only: orso's own git (macOS) as the runtime store hears about it in the app: the
// `GET /api/setup/runtimes` snapshot first, then `setup.runtime` events.
import type { DaemonEvent } from "@/core/types";
import { useAssistantStore } from "@/modules/assistant";

/** The runtime snapshot says managed git is downloading, `progress`% in. */
export function gitDownloading(progress = 40) {
  const store = useAssistantStore();
  store.snapshot = {
    node: null,
    providers: [],
    ...store.snapshot,
    git: { phase: "downloading", version: null, source: null, progress, message: null },
  };
}

/** The daemon's runtime event: managed git finished installing. */
export function emitGitReady(daemon: { emit(event: DaemonEvent): void }) {
  daemon.emit({
    type: "setup.runtime",
    runtime: "git",
    phase: "ready",
    version: "2.56.1",
    source: "managed",
    progress: null,
  });
}
