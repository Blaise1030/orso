import { describe, expect, it } from "vitest";
import { parseDocument } from "yaml";
import { parseSettings, rangeForPath, schemaProblems, settingsDiagnostics } from "./settingsLint";

describe("orso.json schema", () => {
  it("accepts a full valid file and unknown keys", () => {
    expect(schemaProblems({
      root: "site", dev: "pnpm dev --port {port}", mergeMethod: "merge", prLabels: ["orso"], future: 1,
      components: { seo: { type: "object", fields: [{ name: "title", type: "string" }] } },
      content: [
        { name: "posts", path: "src/content/posts", pattern: "*.md", fields: [{ name: "seo", component: "seo" }, { name: "body", type: "rich-text" }], view: { fields: ["title"] } },
        { name: "home", type: "file", path: "src/home.json" },
      ],
    })).toEqual([]);
  });

  it("reports wrong values, missing paths, and cross-field rules at their paths", () => {
    const problems = schemaProblems({
      dev: "pnpm dev", mergeMethod: "rebase",
      components: { a: { component: "b" }, b: { component: "a" } },
      content: [
        { name: "posts" },
        { name: "posts", path: "x", fields: [{ name: "x", component: "missing" }, { name: "intro", type: "rich-text" }, { name: "y" }] },
        { name: "g", type: "group", path: "nope", content: [] },
      ],
    });
    const at = (path: (string | number)[]) => problems.filter(p => JSON.stringify(p.path) === JSON.stringify(path)).map(p => p.message);
    expect(at(["dev"])).toEqual(["must contain {port}"]);
    expect(at(["mergeMethod"])).toEqual(['use "squash" or "merge"']);
    expect(at(["content", 0])).toEqual(["a collection needs a path"]);
    expect(at(["content", 1, "name"])).toEqual(['duplicate content name "posts"']);
    expect(at(["content", 1, "fields", 0, "component"])).toEqual(['unknown component "missing"']);
    expect(at(["content", 1, "fields", 1, "type"])).toEqual(["rich-text is only allowed on the field named body"]);
    expect(at(["content", 1, "fields", 2])).toEqual(["needs a type or a component"]);
    expect(at(["content", 2, "path"])).toEqual(["a group must not have a path"]);
    expect(at(["components", "a"])).toContain('component "a" refers back to itself');
  });

  it("accepts translated collections and flags bad languages and paths", () => {
    expect(schemaProblems({
      i18n: { default: "en", locales: ["en", "fr", "pt-BR"] },
      content: [
        { name: "pages", path: "content/pages", i18n: { scheme: "files", path: { type: "filename", position: "suffix" } } },
        { name: "docs", path: "content/docs", i18n: { locales: ["en", "de"], path: { type: "folder", position: "custom", template: "i18n/{locale}/docs" } } },
        { name: "news", path: "content/news", i18n: true },
      ],
    })).toEqual([]);
    const problems = schemaProblems({
      i18n: { default: "es", locales: ["en", "en/us"] },
      content: [
        { name: "pages", path: "p", i18n: { path: { type: "zip" } } },
        { name: "docs", path: "d", i18n: { path: { type: "folder", position: "custom" } } },
      ],
    });
    const paths = problems.map(p => JSON.stringify(p.path));
    expect(paths).toContain(JSON.stringify(["i18n", "default"]));
    expect(paths).toContain(JSON.stringify(["i18n", "locales", 1]));
    expect(paths.some(p => p.startsWith(JSON.stringify(["content", 0, "i18n"]).slice(0, -1)))).toBe(true);
    expect(paths.some(p => p.startsWith(JSON.stringify(["content", 1, "i18n"]).slice(0, -1)))).toBe(true);
    expect(schemaProblems({ content: [{ name: "docs", type: "group", i18n: true, items: [{ name: "guides", path: "g", i18n: true }] }] }).map(p => p.message))
      .toEqual(["a group must not have i18n: it is only a sidebar heading"]);
    // As the daemon: translations are per collection, and a separator stays in the file name.
    expect(schemaProblems({ i18n: { locales: ["en"] }, content: [{ name: "about", type: "file", path: "a.md", i18n: true }] }).map(p => [p.path, p.message]))
      .toEqual([[["content", 0, "i18n"], "only a collection can be translated"]]);
    for (const separator of ["/", "a\\b"]) {
      expect(schemaProblems({ i18n: { locales: ["en"] }, content: [{ name: "p", path: "p", i18n: { path: { separator } } }] }).map(p => p.path.join(".")))
        .toEqual(["content.0.i18n.path.separator"]);
    }
    expect(schemaProblems({ i18n: { locales: ["en"] }, content: [{ name: "p", path: "p", i18n: { path: { type: "folder", position: "custom", template: ".git/{locale}" } } }] }).map(p => p.path.join(".")))
      .toEqual(["content.0.i18n.path.template"]);
  });

  it("accepts groups nesting entries under items or content", () => {
    expect(schemaProblems({
      content: [
        { name: "docs", label: "Docs", type: "group", items: [
          { name: "guides", path: "src/content/guides" },
          { name: "api", type: "group", content: [{ name: "endpoints", path: "src/content/endpoints" }] },
        ] },
        { name: "posts", path: "src/content/posts" },
      ],
    })).toEqual([]);
  });

  it("checks entries inside groups, and names across the whole tree", () => {
    const problems = schemaProblems({
      content: [
        { name: "posts", path: "a" },
        { name: "docs", type: "group", items: [{ name: "posts", path: "b" }, { name: "guides" }] },
        { name: "help", type: "group", fields: [], items: [], content: [] },
        { name: "blog", path: "c", items: [] },
      ],
    });
    const at = (path: (string | number)[]) => problems.filter(p => JSON.stringify(p.path) === JSON.stringify(path)).map(p => p.message);
    expect(at(["content", 1, "items", 0, "name"])).toEqual(['duplicate content name "posts"']);
    expect(at(["content", 1, "items", 1])).toEqual(["a collection needs a path"]);
    expect(at(["content", 2, "fields"])).toEqual(["a group must not have fields"]);
    expect(at(["content", 2, "content"])).toEqual(["list the group's entries under items or content, not both"]);
    expect(at(["content", 3, "items"])).toEqual(["only a group can nest entries: set type to group"]);
  });

  it("flags entry settings on a group, and an empty path or null fields", () => {
    const problems = schemaProblems({
      content: [
        { name: "docs", type: "group", kind: "markdown", view: { fields: ["title"] }, icon: "book", items: [] },
        { name: "help", type: "group", path: "", fields: null, items: [] },
      ],
    });
    const at = (path: (string | number)[]) => problems.filter(p => JSON.stringify(p.path) === JSON.stringify(path)).map(p => p.message);
    expect(at(["content", 0, "kind"])).toEqual(["a group must not have kind: it is only a sidebar heading"]);
    expect(at(["content", 0, "view"])).toEqual(["a group must not have view: it is only a sidebar heading"]);
    expect(at(["content", 0, "icon"])).toEqual([]);
    // An empty path and null fields already fail their own types, so the group rules add nothing.
    expect(at(["content", 1, "path"])).toEqual(["must not be empty"]);
    expect(at(["content", 1, "fields"])).not.toEqual([]);
    expect(schemaProblems({ content: [{ name: "a", type: "group", path: "x", fields: [] }] }).map(p => p.message))
      .toEqual(["a group must not have a path", "a group must not have fields"]);
  });

  it("accepts icons on any entry and a create label, and checks their types", () => {
    expect(schemaProblems({
      content: [
        { name: "news", path: "a", icon: "News01", create: { label: "Add a newsletter" } },
        { name: "media", type: "group", icon: "Image01", items: [{ name: "about", type: "file", path: "b.json", icon: "Unknown" }] },
      ],
    })).toEqual([]);
    const problems = schemaProblems({
      content: [
        { name: "news", path: "a", icon: 3, create: { label: "" } },
        { name: "blog", path: "b", icon: "", create: { title: "x" } },
      ],
    });
    const at = (path: (string | number)[]) => problems.filter(p => JSON.stringify(p.path) === JSON.stringify(path)).map(p => p.message);
    expect(at(["content", 0, "icon"])).toHaveLength(1);
    expect(at(["content", 0, "create", "label"])).toEqual(["must not be empty"]);
    expect(at(["content", 1, "icon"])).toEqual(["must not be empty"]);
    expect(problems.some(p => p.path.join(".").startsWith("content.1.create"))).toBe(true);
    expect(schemaProblems({ content: [{ name: "media", type: "group", create: { label: "Add" }, items: [] }] }).map(p => p.message))
      .toEqual(["a group must not have create: it is only a sidebar heading"]);
  });

  it("must be an object", () => {
    expect(schemaProblems([])).toEqual([{ path: [], message: "must be a map of settings" }]);
  });
});

describe("inline lint", () => {
  const yml = "# settings\ndev: pnpm dev\ncontent:\n  - name: posts\n    label: Posts\n";
  const marked = (text: string, d: { from: number; to: number }) => text.slice(d.from, d.to);

  it("points a path at its value, and a missing key at the entry's own key", () => {
    const doc = parseDocument(yml);
    expect(marked(yml, rangeForPath(doc, ["dev"], yml.length))).toBe("pnpm dev");
    expect(marked(yml, rangeForPath(doc, ["content"], yml.length))).toBe("content");
    expect(marked(yml, rangeForPath(doc, ["content", 0, "path"], yml.length))).toBe("n");
    expect(marked(yml, rangeForPath(doc, ["content", 0, "label"], yml.length))).toBe("Posts");
  });

  it("marks schema errors, daemon problems and warnings in YAML", () => {
    const found = settingsDiagnostics(yml, "orso.yml", [{ path: ["content", 0, "name"], message: "folder does not exist" }]);
    expect(found.map(d => [d.severity, d.message, marked(yml, d)])).toEqual([
      ["error", "dev: must contain {port}", "pnpm dev"],
      ["error", "content.0: a collection needs a path", "n"],
      ["error", "content.0.name: folder does not exist", "posts"],
    ]);
    expect(settingsDiagnostics("dev: astro dev --port {port}\n", "orso.yml").map(d => d.severity)).toEqual(["warning"]);
  });

  it("marks positions in a JSON file too", () => {
    const text = '{\n  "dev": "pnpm dev"\n}\n';
    const found = settingsDiagnostics(text, "orso.json");
    expect(found.map(d => marked(text, d))).toEqual(['"pnpm dev"']);
  });

  it("marks only the syntax error when the text doesn't parse", () => {
    const broken = "root: site\ndev: [\n";
    expect(parseSettings(broken, "orso.yml").ok).toBe(false);
    const found = settingsDiagnostics(broken, "orso.yml");
    expect(found).toHaveLength(1);
    expect(found[0]!.message).toMatch(/^invalid YAML/);
    expect(settingsDiagnostics('{ "root": "site", }', "orso.json")[0]!.message).toMatch(/^invalid JSON/);
  });

  it("an empty orso.yml is an empty map; a list is not settings", () => {
    expect(settingsDiagnostics("", "orso.yml")).toEqual([]);
    expect(settingsDiagnostics("- a\n", "orso.yml")[0]!.message).toBe("must be a map of settings");
  });
});
