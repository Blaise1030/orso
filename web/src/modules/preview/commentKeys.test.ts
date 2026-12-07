// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { commentKeyAction, isEditableTarget, type KeyInput } from "./commentKeys";

const press = (key: string, extra: Partial<KeyInput> = {}): KeyInput => ({
  key,
  editable: false,
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  ...extra,
});

describe("F1.1: shortcuts for the comment tool", () => {
  it("C turns the tool on, in either case; V and Esc turn it off", () => {
    expect(commentKeyAction(press("c"))).toBe("on");
    expect(commentKeyAction(press("C"))).toBe("on");
    expect(commentKeyAction(press("v"))).toBe("off");
    expect(commentKeyAction(press("V"))).toBe("off");
    expect(commentKeyAction(press("Escape"))).toBe("off");
  });

  it("does nothing while typing: in an input, the chat or the page", () => {
    for (const key of ["c", "v", "Escape"]) {
      expect(commentKeyAction(press(key, { editable: true })), key).toBeNull();
    }
  });

  it("does nothing for other keys, or with a modifier held (copy, paste, find)", () => {
    expect(commentKeyAction(press("a"))).toBeNull();
    expect(commentKeyAction(press("Enter"))).toBeNull();
    expect(commentKeyAction(press("c", { metaKey: true }))).toBeNull();
    expect(commentKeyAction(press("c", { ctrlKey: true }))).toBeNull();
    expect(commentKeyAction(press("v", { altKey: true }))).toBeNull();
  });
});

describe("isEditableTarget", () => {
  const el = (html: string) => {
    const host = document.createElement("div");
    host.innerHTML = html;
    return host.firstElementChild as HTMLElement;
  };

  it("is true for fields where typing is typing", () => {
    expect(isEditableTarget(el("<input />"))).toBe(true);
    expect(isEditableTarget(el("<textarea></textarea>"))).toBe(true);
    expect(isEditableTarget(el("<select></select>"))).toBe(true);
    expect(isEditableTarget(el('<div contenteditable="true"></div>'))).toBe(true);
  });

  it("is false for anything else, including no target", () => {
    expect(isEditableTarget(el("<button>go</button>"))).toBe(false);
    expect(isEditableTarget(el("<div>text</div>"))).toBe(false);
    expect(isEditableTarget(null)).toBe(false);
  });
});
