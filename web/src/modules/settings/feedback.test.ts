import { describe, expect, it } from "vitest";
import { feedbackUrl } from "./feedback";

describe("feedbackUrl", () => {
  it("opens a new GitHub issue with the version and system filled in", () => {
    const url = new URL(feedbackUrl("1.2.3", "Macintosh; Intel Mac OS X 15_1"));
    expect(url.origin + url.pathname).toBe("https://github.com/Blaise1030/orso/issues/new");
    const body = url.searchParams.get("body") ?? "";
    expect(body).toContain("orso v1.2.3");
    expect(body).toContain("Macintosh; Intel Mac OS X 15_1");
  });

  it("says the version is unknown when the daemon did not report one", () => {
    const body = new URL(feedbackUrl(null, "x")).searchParams.get("body") ?? "";
    expect(body).toContain("orso unknown version");
  });
});
