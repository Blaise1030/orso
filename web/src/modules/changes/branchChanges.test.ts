import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import type { DaemonEvent } from "@/core/types";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import { useBranchChangesStore } from "./branchChanges";

const DIFF = "diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -1 +1 @@\n-old\n+new\n";

describe("branch changes store", () => {
  let branchDiff: ReturnType<typeof vi.fn>;
  beforeEach(async () => {
    vi.useFakeTimers();
    branchDiff = vi.fn(async () => ({ base: "origin/main", branch: "content/x", diff: DIFF }));
    h.daemon = createFakeDaemon({ branchDiff });
    setActivePinia(createPinia());
    await useBranchChangesStore().load("site");
    expect(branchDiff).toHaveBeenCalledTimes(1);
  });
  afterEach(() => vi.useRealTimers());

  // The Changes page stays alive while hidden, so these events are what keep it current.
  it("reloads after an edit on disk", async () => {
    h.daemon.emit({ type: "fs.change", projectId: "site" } as DaemonEvent);
    await vi.advanceTimersByTimeAsync(600);
    expect(branchDiff).toHaveBeenCalledTimes(2);
  });

  it("reloads when the event stream dropped events it may have missed", async () => {
    h.daemon.emit({ type: "events.lagged" } as DaemonEvent);
    await vi.advanceTimersByTimeAsync(600);
    expect(branchDiff).toHaveBeenCalledTimes(2);
  });

  it("ignores edits in another project", async () => {
    h.daemon.emit({ type: "fs.change", projectId: "other" } as DaemonEvent);
    await vi.advanceTimersByTimeAsync(600);
    expect(branchDiff).toHaveBeenCalledTimes(1);
  });
});
