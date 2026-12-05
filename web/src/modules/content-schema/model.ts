import type { ContentNode } from "@/core/types";

export type FieldAuthoring = {
  name: string;
  type?: string;
  component?: string;
  label?: string;
  description?: string;
  required?: boolean;
  hidden?: boolean;
  readonly?: boolean;
  /** A regular expression, or `{ regex, message }` with the message shown when it fails. */
  pattern?: string | { regex: string; message?: string };
  fields?: FieldAuthoring[];
  [key: string]: unknown;
};

/** The field's pattern as its regex and optional message. */
export function patternParts(f: FieldAuthoring): { regex: string; message: string } {
  const p = f.pattern;
  if (typeof p === "string") return { regex: p, message: "" };
  return { regex: p?.regex ?? "", message: p?.message ?? "" };
}

/** The `pattern` value for a regex and message: a plain string when there is no message. */
export function patternValue(regex: string, message: string): FieldAuthoring["pattern"] {
  if (!regex && !message) return undefined;
  return message ? { regex, message } : regex;
}

export function emptyCollection(): ContentNode {
  return { name: "", type: "collection", path: "", pattern: "*.md", kind: "markdown", fields: [] };
}

export function emptyFile(): ContentNode {
  return { name: "", type: "file", path: "", kind: "json", fields: [] };
}

export function emptyGroup(): ContentNode {
  return { name: "", type: "group", content: [] };
}

export function emptyField(): FieldAuthoring {
  return { name: "", type: "string", required: true };
}

export function emptyComponentDef(): FieldAuthoring {
  return { name: "", type: "object", fields: [] };
}

/** The key a group lists its entries under: `items` when it uses it, else orso's `content`. */
export function childKey(group: ContentNode): "items" | "content" {
  return group.items !== undefined ? "items" : "content";
}

/** A group's entries, from whichever key it uses. */
export function childrenOf(node: ContentNode): ContentNode[] {
  return node[childKey(node)] ?? [];
}

export function addChild(parent: ContentNode, child: ContentNode): ContentNode {
  const key = childKey(parent);
  return { ...parent, [key]: [...childrenOf(parent), child] };
}

/** A deep copy. The tree is plain settings data, often behind Vue proxies `structuredClone` refuses. */
function cloneTree(tree: ContentNode[]): ContentNode[] {
  return JSON.parse(JSON.stringify(tree)) as ContentNode[];
}

function at(tree: ContentNode[], path: number[]): { parent: ContentNode[] | ContentNode; index: number } | null {
  if (path.length === 0) return null;
  let nodes = tree;
  for (let i = 0; i < path.length - 1; i++) {
    const idx = path[i]!;
    const node = nodes[idx];
    if (!node) return null;
    const key = childKey(node);
    node[key] ??= [];
    nodes = node[key]!;
  }
  const index = path[path.length - 1]!;
  return { parent: nodes, index };
}

export function updateNode(tree: ContentNode[], path: number[], patch: Partial<ContentNode>): ContentNode[] {
  const next = cloneTree(tree);
  const loc = at(next, path);
  if (!loc || !Array.isArray(loc.parent)) return next;
  const cur = loc.parent[loc.index];
  if (!cur) return next;
  loc.parent[loc.index] = { ...cur, ...patch };
  return next;
}

export function removeNode(tree: ContentNode[], path: number[]): ContentNode[] {
  const next = cloneTree(tree);
  const loc = at(next, path);
  if (!loc || !Array.isArray(loc.parent)) return next;
  loc.parent.splice(loc.index, 1);
  return next;
}

export function moveNode(tree: ContentNode[], from: number[], to: number[]): ContentNode[] {
  if (from.length !== to.length) return tree;
  const next = cloneTree(tree);
  const fromLoc = at(next, from);
  if (!fromLoc || !Array.isArray(fromLoc.parent)) return next;
  const [item] = fromLoc.parent.splice(fromLoc.index, 1);
  if (!item) return next;
  // `to` is the destination index after removal (same parent).
  const toPath = [...to];
  if (!from.slice(0, -1).every((v, i) => v === to[i])) {
    fromLoc.parent.splice(fromLoc.index, 0, item);
    return next;
  }
  const toLoc = at(next, toPath);
  if (!toLoc || !Array.isArray(toLoc.parent)) {
    fromLoc.parent.splice(fromLoc.index, 0, item);
    return next;
  }
  toLoc.parent.splice(toLoc.index, 0, item);
  return next;
}

export function updateField(fields: unknown[], index: number, patch: Partial<FieldAuthoring>): unknown[] {
  return fields.map((f, i) => (i === index && f && typeof f === "object" ? { ...(f as object), ...patch } : f));
}

export type ClientIssue = { path: string[]; message: string };

export function validateClient(
  tree: ContentNode[],
  _components: Record<string, unknown>,
): ClientIssue[] {
  const issues: ClientIssue[] = [];
  const names = new Map<string, string[]>();

  function walk(nodes: ContentNode[], path: string[]) {
    for (const node of nodes) {
      const here = [...path, node.name || "(unnamed)"];
      if (node.name) {
        const prev = names.get(node.name);
        if (prev) issues.push({ path: here, message: `duplicate name ${JSON.stringify(node.name)}` });
        else names.set(node.name, here);
      }
      const t = node.type ?? "collection";
      if (t === "group") {
        if (node.path) issues.push({ path: here, message: "group must not have a path" });
        walk(childrenOf(node), here);
        continue;
      }
      if (!node.path?.trim()) issues.push({ path: here, message: "needs a path" });
      const fields = Array.isArray(node.fields) ? node.fields : [];
      for (const raw of fields) {
        if (!raw || typeof raw !== "object") continue;
        const f = raw as FieldAuthoring;
        if (f.type && f.component) {
          issues.push({ path: [...here, f.name || "(field)"], message: "must not set both type and component" });
        }
      }
    }
  }

  walk(tree, []);
  return issues;
}
