import { describe, expect, it } from "vitest";
import type { PrStatus } from "@/core/types";
import { mergeState, prStatusLabel } from "./prStatus";

const base: PrStatus = {
  number: 1,
  url: "https://github.com/acme/site/pull/1",
  state: "draft",
  checks: "pending",
  previewUrl: null,
  mergeable: null,
  mergeableState: "draft",
  upToDate: false,
};

describe("prStatusLabel", () => {
  it("joins PR state and checks", () => {
    expect(prStatusLabel(base)).toBe("Preview shared · Checks pending");
    expect(prStatusLabel({ ...base, state: "open", checks: "passing" })).toBe(
      "Waiting for review · Checks passing",
    );
    expect(prStatusLabel({ ...base, state: "approved", checks: "failing" })).toBe(
      "Greenlit · Checks failing",
    );
  });

  it("omits checks when there are none, and for merged or closed PRs", () => {
    expect(prStatusLabel({ ...base, state: "open", checks: "none" })).toBe("Waiting for review");
    expect(prStatusLabel({ ...base, state: "merged", checks: "passing" })).toBe("Published");
    expect(prStatusLabel({ ...base, state: "closed", checks: "failing" })).toBe("Closed");
  });
});

describe("mergeState", () => {
  const open: PrStatus = { ...base, state: "open", mergeable: true, mergeableState: "clean" };
  it.each([
    [open, "Ready"],
    // Failing optional checks don't stop GitHub from merging.
    [{ ...open, mergeableState: "unstable" }, "Ready"],
    [{ ...open, mergeable: false, mergeableState: "dirty" }, "Conflicts"],
    [{ ...open, mergeableState: "behind" }, "Behind"],
    [{ ...open, mergeableState: "blocked" }, "Blocked"],
    [{ ...open, state: "draft", mergeable: false, mergeableState: "dirty" }, "Conflicts"],
  ] as [PrStatus, string][])("%o reads %s", (status, label) => {
    expect(mergeState(status)?.label).toBe(label);
  });

  it("says nothing when merging isn't the question", () => {
    expect(mergeState(null)).toBeNull();
    // GitHub is still working it out.
    expect(mergeState({ ...open, mergeable: null, mergeableState: "unknown" })).toBeNull();
    expect(mergeState({ ...open, state: "draft", mergeable: false, mergeableState: "draft" })).toBeNull();
    for (const state of ["changes_requested", "merged", "closed"] as const) expect(mergeState({ ...open, state })).toBeNull();
  });
});
