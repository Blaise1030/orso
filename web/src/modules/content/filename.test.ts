import { expect, it } from "vitest";
import { filenameId, filenameSpec, previewLink } from "./filename";

it("hides the name when filename is a string template", () => {
  expect(filenameSpec("{primary}.md")).toEqual({ template: "{primary}.md", field: "hidden" });
  expect(filenameSpec({ template: "{primary}.md", field: "create" })?.field).toBe("create");
  expect(filenameSpec({ template: "{primary}.md", field: true })?.field).toBe("always");
});

it("builds an id from the primary field and drops the extension", () => {
  const id = filenameId("{year}-{month}-{day}-{primary}.md", ".md", "title", "untitled", { title: "Hello World" }, new Date(2026, 10, 29, 8, 0, 0));
  expect(id).toBe("2026-11-29-hello-world");
});

it("fills a preview path from the slug and fields", () => {
  expect(previewLink("/blog/{category}/{slug}/", "welcome", "title", { category: "news" })).toBe("/blog/news/welcome/");
  expect(previewLink("/../secret", "a", "title", {})).toBe("");
});
