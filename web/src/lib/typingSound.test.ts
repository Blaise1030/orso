import { describe, expect, it } from "vitest";
import { SOUND_LABELS, SOUND_PACKS, parseSetting } from "./typingSound";

describe("parseSetting", () => {
  it("keeps off and known packs, and defaults the rest to Holy Panda", () => {
    expect(parseSetting("off")).toBe("off");
    expect(parseSetting("topre")).toBe("topre");
    expect(parseSetting(null)).toBe("drop-holy-panda");
    expect(parseSetting("nope")).toBe("drop-holy-panda");
  });

  it("maps pack ids saved before clackety", () => {
    expect(parseSetting("holy-panda")).toBe("drop-holy-panda");
    expect(parseSetting("gateron-black-ink")).toBe("gateron-ink-black");
    expect(parseSetting("mx-black-pbt")).toBe("cherry-mx-black-pbt");
    expect(parseSetting("mx-blue")).toBe("cherry-mx-blue-abs");
  });

  it("labels every pack", () => {
    expect(SOUND_PACKS).toHaveLength(23);
    for (const id of SOUND_PACKS) expect(SOUND_LABELS[id]).toBeTruthy();
  });
});
