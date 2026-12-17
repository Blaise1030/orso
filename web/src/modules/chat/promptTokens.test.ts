import { describe, expect, it } from "vitest";
import {
  expandReferences,
  hasReference,
  promptParts,
  promptPreview,
  referenceBadge,
  referenceToken,
  replaceReferenceToken,
} from "./promptTokens";

const h1 = '[element <h1> "Hi" in src/pages/index.astro]';
const text = `Make ${referenceToken(h1)} bigger`;

describe("promptTokens", () => {
  it("splits text and badges in order", () => {
    expect(promptParts(text)).toEqual([
      { kind: "text", text: "Make " },
      { kind: "reference", full: h1 },
      { kind: "text", text: " bigger" },
    ]);
    expect(promptParts("")).toEqual([]);
  });

  it("sends each badge as its reference text, in place", () => {
    expect(expandReferences(text)).toBe(`Make ${h1} bigger`);
    expect(hasReference(text)).toBe(true);
    expect(hasReference("plain")).toBe(false);
  });

  it("labels badges from their reference text", () => {
    expect(referenceBadge(h1)).toEqual({ label: "h1", icon: "i-hugeicons-cursor-pointer-01" });
    expect(referenceBadge('[selection in content/a.md: "The designer"]').label).toBe("a.md “The designer”");
    expect(promptPreview(text)).toBe("Make h1 bigger");
  });

  it("swaps one badge's reference text and leaves the rest", () => {
    const shot = `${h1} /state/attachments/s.png`;
    const two = `${text} and ${referenceToken("[element <p> at `p`]")}`;
    expect(expandReferences(replaceReferenceToken(two, h1, shot))).toBe(`Make ${shot} bigger and [element <p> at \`p\`]`);
  });

  it("keeps marker characters out of the reference text", () => {
    expect(promptParts(referenceToken("a\uE001b"))).toEqual([{ kind: "reference", full: "ab" }]);
  });
});
