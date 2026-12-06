import type { ContentEntrySummary, ContentView, HideDirs } from "@/core/types";
import { humanize } from "./labels";

/** How a tree-layout collection is drawn. `node` is the node file's name without its extension. */
export interface TreeOptions {
  node: string | null;
  hideDirs: HideDirs | null;
  foldersFirst: boolean;
}

/** One row of the tree: an entry, or a folder with its node entry (if any) and what it holds. */
export type TreeItem =
  | { type: "entry"; entry: ContentEntrySummary }
  | { type: "folder"; path: string; name: string; node?: ContentEntrySummary; children: TreeItem[] };

const HIDE_DIRS: readonly HideDirs[] = ["nodes", "others", "all"];

const stem = (file: string) => file.replace(/\.[^./]+$/, "");

/** The tree settings of `view`, or null when the collection is a flat list. */
export function treeOptions(view: ContentView | undefined): TreeOptions | null {
  if (view?.layout !== "tree") return null;
  const node = view.node;
  const filename = typeof node === "string" ? node : node?.filename;
  const hideDirs = typeof node === "object" && node && HIDE_DIRS.includes(node.hideDirs as HideDirs) ? node.hideDirs! : null;
  return { node: filename ? stem(filename) : null, hideDirs, foldersFirst: view.foldersFirst === true };
}

interface Folder {
  path: string; name: string; node?: ContentEntrySummary; folders: Map<string, Folder>; entries: ContentEntrySummary[];
  /** The node came from the unfiltered list: it opens the folder but is not a match to show. */
  nodeFiltered?: boolean;
}

const nameOf = (item: TreeItem) => humanize(item.type === "entry" ? item.entry.id.split("/").at(-1)! : item.name);

function hidden(folder: Folder, hideDirs: HideDirs | null): boolean {
  if (hideDirs === "all") return true;
  if (hideDirs === "nodes") return !!folder.node;
  if (hideDirs === "others") return !folder.node;
  return false;
}

function items(folder: Folder, opts: TreeOptions): TreeItem[] {
  const out: TreeItem[] = folder.entries.map(entry => ({ type: "entry", entry }));
  for (const child of folder.folders.values()) {
    // A hidden folder is not browsed into; one with a node is still listed as that entry.
    if (hidden(child, opts.hideDirs)) {
      if (child.node && !child.nodeFiltered) out.push({ type: "entry", entry: child.node });
      continue;
    }
    out.push({ type: "folder", path: child.path, name: child.name, node: child.node, children: items(child, opts) });
  }
  // Hidden node entries sort by their folder's name, the name they are shown under.
  const label = (item: TreeItem) => (item.type === "entry" && opts.node && item.entry.id.split("/").at(-1) === opts.node
    ? humanize(item.entry.id.split("/").at(-2) ?? opts.node)
    : nameOf(item));
  return out.sort((a, b) => {
    if (opts.foldersFirst && a.type !== b.type) return a.type === "folder" ? -1 : 1;
    return label(a).localeCompare(label(b), undefined, { sensitivity: "base", numeric: true });
  });
}

/**
 * Entries as a folder tree, from the `/` in their ids. A folder's node file (`a/index` for
 * `node: index.md`) is the folder's own entry rather than a row inside it; at the collection
 * root it is an ordinary entry. `hideDirs` leaves folders out of the tree: a hidden folder with
 * a node shows as that entry alone, one without a node is not shown. `all` (every entry, when
 * `entries` is filtered) supplies node entries for the folders shown, so a folder still opens its
 * node when the filter left the node out.
 */
export function buildTree(entries: readonly ContentEntrySummary[], opts: TreeOptions, all: readonly ContentEntrySummary[] = entries): TreeItem[] {
  const root: Folder = { path: "", name: "", folders: new Map(), entries: [] };
  for (const entry of entries) {
    const parts = entry.id.split("/");
    const file = parts.pop()!;
    let folder = root;
    for (const part of parts) {
      let next = folder.folders.get(part);
      if (!next) {
        next = { path: folder.path ? `${folder.path}/${part}` : part, name: part, folders: new Map(), entries: [] };
        folder.folders.set(part, next);
      }
      folder = next;
    }
    if (folder !== root && opts.node && file === opts.node) folder.node = entry;
    else folder.entries.push(entry);
  }
  if (opts.node && all !== entries) {
    for (const entry of all) {
      const parts = entry.id.split("/");
      if (parts.length < 2 || parts.at(-1) !== opts.node) continue;
      let folder: Folder | undefined = root;
      for (const part of parts.slice(0, -1)) folder = folder?.folders.get(part);
      if (folder && !folder.node) Object.assign(folder, { node: entry, nodeFiltered: true });
    }
  }
  return items(root, opts);
}

/** One line of the tree on screen, `depth` folders deep. */
export interface TreeRow { item: TreeItem; depth: number }

/** The rows on screen: each folder's contents follow it while it is unfolded (or `all` is set). */
export function treeRows(items: readonly TreeItem[], unfolded: ReadonlySet<string>, all = false, depth = 0): TreeRow[] {
  return items.flatMap(item => {
    const row = { item, depth };
    if (item.type === "entry" || !(all || unfolded.has(item.path))) return [row];
    return [row, ...treeRows(item.children, unfolded, all, depth + 1)];
  });
}
