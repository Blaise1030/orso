import { describe, expect, it } from "vitest";
import { languageForName, languageForPath } from "./codeLanguage";

describe("languageForPath", () => {
  it("maps common extensions to CodeMirror languages", () => {
    expect(languageForPath("x.ts")).not.toBeNull();
    expect(languageForPath("x.tsx")).not.toBeNull();
    expect(languageForPath("x.js")).not.toBeNull();
    expect(languageForPath("x.json")).not.toBeNull();
    expect(languageForPath("x.md")).not.toBeNull();
    expect(languageForPath("x.py")).not.toBeNull();
    expect(languageForPath("x.rs")).not.toBeNull();
    expect(languageForPath("x.yml")).not.toBeNull();
    expect(languageForPath("x.astro")).not.toBeNull();
  });

  it("returns null for unknown extensions", () => {
    expect(languageForPath("x.bin")).toBeNull();
    expect(languageForPath("Dockerfile")).toBeNull();
  });
});

describe("languageForName", () => {
  it("maps language names and their short forms to CodeMirror languages", () => {
    for (const name of ["css", "CSS", "scss", "javascript", "js", "typescript", "ts", "json", "yaml", "html", "markdown", "python", "rust", "xml", "astro", "vue"]) {
      expect(languageForName(name), name).not.toBeNull();
    }
  });

  it("returns null for unknown or missing names", () => {
    expect(languageForName("cobol")).toBeNull();
    expect(languageForName("")).toBeNull();
    expect(languageForName(undefined)).toBeNull();
  });
});
