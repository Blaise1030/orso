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

const at = new Date(2026, 2, 1, 9, 5, 7);

it("fills time parts and any field, as {name} or {fields.name}, slugified", () => {
  const fields = { title: "Hello World", category: "News / Updates" };
  expect(filenameId("{year}{month}{day}-{hour}{minute}{second}-{primary}.md", ".md", "title", "untitled", fields, at)).toBe("20260301-090507-hello-world");
  expect(filenameId("{fields.category}/{category}-{slug}.md", ".md", "title", "untitled", fields, at)).toBe("news-updates/news-updates-hello-world");
});

it("names the entry inside the folder New entry was used from, unless the template starts with /", () => {
  const fields = { title: "Hello" };
  expect(filenameId("{primary}.md", ".md", "title", "untitled", fields, at, "guides/setup")).toBe("guides/setup/hello");
  expect(filenameId("/{year}/{primary}.md", ".md", "title", "untitled", fields, at, "guides")).toBe("2026/hello");
  expect(filenameId("/{year}/{primary}.md", ".md", "title", "untitled", fields, at)).toBe("2026/hello");
});

it("gives no name when a generated segment is empty or not a plain name", () => {
  expect(filenameId("{fields.missing}/{primary}.md", ".md", "title", "untitled", { title: "Hi" }, at)).toBe("");
  expect(filenameId("{primary}/.md", ".md", "title", "untitled", { title: "Hi" }, at)).toBe("");
});

it("takes {primary} from view.primary, else title, name or label", () => {
  expect(filenameId("{primary}.md", ".md", "", "untitled", { name: "Ada Lovelace" }, at)).toBe("ada-lovelace");
  expect(filenameId("{primary}.md", ".md", "", "untitled", { label: "Big Sale", name: "" }, at)).toBe("big-sale");
  expect(filenameId("{primary}.md", ".md", "", "untitled", { title: "T", name: "N" }, at)).toBe("t");
  expect(filenameId("{primary}.md", ".md", "", "untitled", { name: "N", label: "L" }, at)).toBe("n");
  expect(filenameId("{primary}.md", ".md", "sku", "untitled", { title: "T", sku: "AB-1" }, at)).toBe("ab-1");
  expect(filenameId("{primary}.md", ".md", "", "untitled", {}, at)).toBe("untitled");
});
