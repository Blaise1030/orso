import { describe, expect, it, vi } from "vitest";
import type { UiChunk } from "@/core/types";
import { createStreamBatch } from "./streamBatch";

const chunk = (type: string): UiChunk => ({ type }) as UiChunk;

/** A batch wired to manual frame/timer queues so tests drive time by hand. */
function harness(publish = vi.fn(), onError?: (e: unknown) => void) {
  const frames: FrameRequestCallback[] = [];
  const timers: { fn: () => void; ms: number }[] = [];
  const batch = createStreamBatch({
    publish,
    onError,
    raf: (fn) => (frames.push(fn), frames.length),
    caf: () => frames.splice(0),
    setTimer: (fn, ms) => (timers.push({ fn, ms }), timers.length),
    clearTimer: () => timers.splice(0),
  });
  return {
    batch,
    publish,
    timers,
    runFrame: () => frames.splice(0).forEach((fn) => fn(0)),
    runTimers: () => timers.splice(0).forEach((t) => t.fn()),
  };
}

describe("createStreamBatch", () => {
  it("coalesces text deltas into one publish per frame", () => {
    const h = harness();
    h.batch.schedule(chunk("text_delta"));
    h.batch.schedule(chunk("text_delta"));
    h.batch.schedule(chunk("text_delta"));
    expect(h.publish).not.toHaveBeenCalled();
    h.runFrame();
    expect(h.publish).toHaveBeenCalledTimes(1);
    h.runFrame();
    expect(h.publish).toHaveBeenCalledTimes(1);
  });

  it("publishes terminal chunks synchronously", () => {
    const h = harness();
    h.batch.schedule(chunk("text_delta"));
    h.batch.schedule(chunk("turn_end"));
    expect(h.publish).toHaveBeenCalledTimes(1);
    h.batch.schedule(chunk("permission"));
    expect(h.publish).toHaveBeenCalledTimes(2);
  });

  it("falls back to a 50ms timer when no frame fires", () => {
    const h = harness();
    h.batch.schedule(chunk("text_delta"));
    expect(h.timers[0]?.ms).toBe(50);
    h.runTimers();
    expect(h.publish).toHaveBeenCalledTimes(1);
    // The timer flush disarmed the pending frame.
    h.runFrame();
    expect(h.publish).toHaveBeenCalledTimes(1);
  });

  it("reports a throwing publish through onError instead of throwing out of schedule", () => {
    const onError = vi.fn();
    const h = harness(vi.fn(() => { throw new Error("boom"); }), onError);
    expect(() => h.batch.schedule(chunk("turn_end"))).not.toThrow();
    expect(onError).toHaveBeenCalledTimes(1);
    expect((onError.mock.calls[0]?.[0] as Error).message).toBe("boom");
    h.batch.schedule(chunk("text_delta"));
    expect(() => h.runFrame()).not.toThrow();
    expect(onError).toHaveBeenCalledTimes(2);
  });

  it("cancel drops a pending publish and flush is a no-op when empty", () => {
    const h = harness();
    h.batch.flush();
    expect(h.publish).not.toHaveBeenCalled();
    h.batch.schedule(chunk("text_delta"));
    h.batch.cancel();
    h.batch.flush();
    expect(h.publish).not.toHaveBeenCalled();
  });
});
