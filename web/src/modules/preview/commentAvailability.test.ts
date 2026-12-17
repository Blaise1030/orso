import { describe, expect, it } from "vitest";
import { commentDisabledReason, COMMENT_BRIDGE_VERSION, type FrameHealth } from "./commentAvailability";

const healthy: FrameHealth = { version: 4, buildError: false, silent: false };

/**
 * F1.8: Given a frame's page is not running (build error or no dev server), then the tool is disabled for that frame with a reason. Given the page's bridge is too old to support comments, then the tool is disabled with "Remove the old Orso integration from this site". Neither is silent.
 */
describe("F1.8: why a frame can't take comments", () => {
  it("a healthy frame with a current bridge takes comments", () => {
    expect(commentDisabledReason(healthy)).toBeNull();
  });

  it("a frame still waiting for its bridge to answer is not disabled yet", () => {
    expect(commentDisabledReason({ buildError: false, silent: false })).toBeNull();
  });

  it("a newer bridge than the app expects is fine", () => {
    expect(commentDisabledReason({ ...healthy, version: COMMENT_BRIDGE_VERSION + 1 })).toBeNull();
  });

  it("a page that failed to build says so", () => {
    expect(commentDisabledReason({ ...healthy, buildError: true })).toBe("This page failed to build. Fix the error to comment.");
  });

  it("a page whose bridge never answered (no dev server behind it) says it isn't running", () => {
    expect(commentDisabledReason({ buildError: false, silent: true })).toBe(
      "This page isn't running: it failed to build, or the dev server is stopped.",
    );
  });

  it.each([1, 2, 3])("a bridge reporting version %i says to update the integration", (version) => {
    expect(commentDisabledReason({ ...healthy, version })).toBe("Remove the old Orso integration from this site");
  });

  it("the update message wins over a build error: the page can't take comments even once it builds", () => {
    expect(commentDisabledReason({ version: 3, buildError: true, silent: false })).toBe("Remove the old Orso integration from this site");
  });

  it("the bridge's version is 4 and up for comments", () => {
    expect(COMMENT_BRIDGE_VERSION).toBe(4);
    expect(commentDisabledReason({ ...healthy, version: 4 })).toBeNull();
    expect(commentDisabledReason({ ...healthy, version: 3 })).not.toBeNull();
  });
});
