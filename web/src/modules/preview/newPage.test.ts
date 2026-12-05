import { describe, expect, it } from "vitest";
import { newPagePrompt } from "./newPage";

describe("newPagePrompt", () => {
  it("asks the agent to interview before building", () => {
    const prompt = newPagePrompt("/features/");
    expect(prompt.split("\n")[0]).toBe("I want to create a page.");
    expect(prompt).toContain('"New pages" steps in the working-in-orso skill');
    expect(prompt).toContain("wait for my OK before you build it");
    expect(prompt).toContain("looking at /features/");
  });
});
