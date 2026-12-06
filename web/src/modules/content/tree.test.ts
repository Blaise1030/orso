import { describe, expect, it } from "vitest";
import type { ContentEntrySummary, ContentView } from "@/core/types";
import { buildTree, treeOptions, treeRows, type TreeItem } from "./tree";

const row = (id: string): ContentEntrySummary => ({ collection: "docs", id, path: `docs/${id}.md`, kind: "markdown" });
const ids = (rows: string[]) => rows.map(row);

/** The tree as text: folders as `name/` (with `*` when they have a node), entries by id. */
function outline(items: TreeItem[]): unknown[] {
  return items.map(item => item.type === "entry"
    ? item.entry.id
    : { [`${item.name}/${item.node ? "*" : ""}`]: outline(item.children) });
}

describe("treeOptions", () => {
  it("is null unless the view's layout is tree", () => {
    expect(treeOptions(undefined)).toBeNull();
    expect(treeOptions({ fields: ["title"] })).toBeNull();
    expect(treeOptions({ fields: [], layout: "list" })).toBeNull();
  });

  it("reads node as a file name or as { filename, hideDirs }", () => {
    const short: ContentView = { fields: [], layout: "tree", node: "index.md", foldersFirst: true };
    expect(treeOptions(short)).toEqual({ node: "index", hideDirs: null, foldersFirst: true });
    const long: ContentView = { fields: [], layout: "tree", node: { filename: "_index.md", hideDirs: "nodes" } };
    expect(treeOptions(long)).toEqual({ node: "_index", hideDirs: "nodes", foldersFirst: false });
    expect(treeOptions({ fields: [], layout: "tree" })).toEqual({ node: null, hideDirs: null, foldersFirst: false });
  });
});

describe("buildTree", () => {
  const entries = ids(["zeta", "a/index", "a/b", "a/c/d", "assets/logo", "0-start"]);

  it("nests entries under their folders, and the node file stands for its folder", () => {
    const tree = buildTree(entries, { node: "index", hideDirs: null, foldersFirst: false });
    expect(outline(tree)).toEqual([
      "0-start",
      { "a/*": ["a/b", { "c/": ["a/c/d"] }] },
      { "assets/": ["assets/logo"] },
      "zeta",
    ]);
    const a = tree[1];
    expect(a.type === "folder" && a.path).toBe("a");
    expect(a.type === "folder" && a.node?.id).toBe("a/index");
  });

  it("lists folders before entries with foldersFirst", () => {
    const tree = buildTree(entries, { node: "index", hideDirs: null, foldersFirst: true });
    expect(outline(tree).map(i => (typeof i === "string" ? i : Object.keys(i as object)[0]))).toEqual(["a/*", "assets/", "0-start", "zeta"]);
  });

  it("keeps the node file as an entry when no node is configured", () => {
    const tree = buildTree(ids(["a/index", "a/b"]), { node: null, hideDirs: null, foldersFirst: false });
    expect(outline(tree)).toEqual([{ "a/": ["a/b", "a/index"] }]);
  });

  it("treats a node file at the collection root as a plain entry", () => {
    const tree = buildTree(ids(["index", "a/index"]), { node: "index", hideDirs: null, foldersFirst: true });
    expect(outline(tree)).toEqual([{ "a/*": [] }, "index"]);
  });

  it("hideDirs nodes shows a folder with a node as that entry alone", () => {
    const tree = buildTree(entries, { node: "index", hideDirs: "nodes", foldersFirst: true });
    expect(outline(tree)).toEqual([{ "assets/": ["assets/logo"] }, "0-start", "a/index", "zeta"]);
  });

  it("hideDirs others drops folders without a node", () => {
    const tree = buildTree(entries, { node: "index", hideDirs: "others", foldersFirst: true });
    expect(outline(tree)).toEqual([{ "a/*": ["a/b"] }, "0-start", "zeta"]);
  });

  it("hideDirs all keeps only top-level entries and folder nodes", () => {
    const tree = buildTree(entries, { node: "index", hideDirs: "all", foldersFirst: true });
    expect(outline(tree)).toEqual(["0-start", "a/index", "zeta"]);
  });
});

describe("treeRows", () => {
  const tree = buildTree(ids(["a/index", "a/b", "a/c/d", "z"]), { node: "index", hideDirs: null, foldersFirst: true });
  const shown = (rows: ReturnType<typeof treeRows>) => rows.map(r => `${r.depth}:${r.item.type === "entry" ? r.item.entry.id : `${r.item.path}/`}`);

  it("shows only the top level while every folder is folded", () => {
    expect(shown(treeRows(tree, new Set()))).toEqual(["0:a/", "0:z"]);
  });

  it("shows an unfolded folder's rows under it, one level deeper", () => {
    expect(shown(treeRows(tree, new Set(["a"])))).toEqual(["0:a/", "1:a/c/", "1:a/b", "0:z"]);
    expect(shown(treeRows(tree, new Set(["a", "a/c"])))).toEqual(["0:a/", "1:a/c/", "2:a/c/d", "1:a/b", "0:z"]);
    // A folder inside a folded one stays out of sight.
    expect(shown(treeRows(tree, new Set(["a/c"])))).toEqual(["0:a/", "0:z"]);
  });

  it("unfolds everything when asked, as while filtering", () => {
    expect(shown(treeRows(tree, new Set(), true))).toEqual(["0:a/", "1:a/c/", "2:a/c/d", "1:a/b", "0:z"]);
  });
});

describe("buildTree with a filter", () => {
  it("keeps a shown folder's node entry even when the node itself is filtered out", () => {
    const all = ids(["a/index", "a/b", "c/index"]);
    const tree = buildTree(ids(["a/b"]), { node: "index", hideDirs: null, foldersFirst: true }, all);
    expect(outline(tree)).toEqual([{ "a/*": ["a/b"] }]);
    const a = tree[0];
    expect(a.type === "folder" && a.node?.id).toBe("a/index");
  });
});

describe("buildTree with a filter and hidden folders", () => {
  it("does not bring back a hidden folder's node the filter left out", () => {
    const all = ids(["a/index", "a/b"]);
    const tree = buildTree(ids(["a/b"]), { node: "index", hideDirs: "all", foldersFirst: true }, all);
    expect(outline(tree)).toEqual([]);
  });
});
