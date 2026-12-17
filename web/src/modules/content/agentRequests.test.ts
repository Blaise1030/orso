import { describe, expect, it } from "vitest";
import { SETUP_TOOLKIT_PROMPT } from "./agentRequests";

describe("the set-up request to the agent", () => {
  it("asks for content in orso.yml and never mentions orso() or orsoGlob", () => {
    expect(SETUP_TOOLKIT_PROMPT).toContain("`content`");
    expect(SETUP_TOOLKIT_PROMPT).toContain("orso.yml");
    expect(SETUP_TOOLKIT_PROMPT).not.toMatch(/orso\(\)|orsoGlob/);
  });
});
