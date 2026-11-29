import { describe, expect, it } from "vitest";
import { reviewInboxSubtitle } from "./inboxSubtitle";

describe("reviewInboxSubtitle", () => {
  it("names the repository and labels it lists", () => {
    expect(reviewInboxSubtitle("acme/site", ["orso", "content"])).toBe(
      "Shared changes on acme/site labelled orso, content",
    );
  });

  it("drops parts it cannot know", () => {
    expect(reviewInboxSubtitle(null, [])).toBeNull();
    expect(reviewInboxSubtitle(null, ["orso"])).toBe("Shared changes labelled orso");
  });
});