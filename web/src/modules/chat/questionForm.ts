// An ACP form elicitation's restricted JSON Schema as the fields the question card shows, and
// the card's answers back as the `content` the agent expects. Claude and OpenCode send one
// choice field per question (`oneOf` single, array `anyOf` multi) plus a `<key>_custom` text
// field for a typed answer; anything else is a plain text, number or yes/no field.

export interface ChoiceOption {
  value: string;
  label: string;
  description?: string;
}

export type QuestionField =
  | {
      kind: "choice";
      key: string;
      title: string;
      description?: string;
      multiple: boolean;
      options: ChoiceOption[];
      /** The sibling `<key>_custom` field for a typed answer, if the agent offers one. */
      otherKey?: string;
    }
  | { kind: "text" | "number" | "boolean"; key: string; title: string; description?: string; integer?: boolean };

type Props = Record<string, Record<string, unknown>>;

const str = (v: unknown): string | undefined => (typeof v === "string" && v ? v : undefined);

function options(list: unknown, fallback: unknown): ChoiceOption[] {
  if (Array.isArray(list))
    return list.flatMap((o) =>
      o && typeof o === "object" && "const" in o
        ? [{ value: String(o.const), label: str(o.title) ?? String(o.const), description: str(o.description) }]
        : [],
    );
  if (Array.isArray(fallback)) return fallback.map((v) => ({ value: String(v), label: String(v) }));
  return [];
}

/** The fields to show, in the schema's order; `_custom` fields fold into their choice field. */
export function questionFields(schema: unknown): QuestionField[] {
  const props = ((schema as { properties?: unknown })?.properties ?? {}) as Props;
  const keys = Object.keys(props);
  const folded = new Set<string>();
  const fields: QuestionField[] = [];
  for (const key of keys) {
    if (folded.has(key)) continue;
    const p = props[key] ?? {};
    const title = str(p.title) ?? key;
    const description = str(p.description);
    const items = (p.items ?? {}) as Record<string, unknown>;
    const single = p.type === "string" && (Array.isArray(p.oneOf) || Array.isArray(p.enum));
    const multi = p.type === "array" && (Array.isArray(items.anyOf) || Array.isArray(items.enum));
    if (single || multi) {
      const otherKey = `${key}_custom` in props ? `${key}_custom` : undefined;
      if (otherKey) folded.add(otherKey);
      fields.push({
        kind: "choice",
        key,
        title,
        description,
        multiple: multi,
        options: single ? options(p.oneOf, p.enum) : options(items.anyOf, items.enum),
        otherKey,
      });
    } else if (p.type === "boolean") fields.push({ kind: "boolean", key, title, description });
    else if (p.type === "number" || p.type === "integer")
      fields.push({ kind: "number", key, title, description, integer: p.type === "integer" });
    else fields.push({ kind: "text", key, title, description });
  }
  return fields;
}

/** What the person picked or typed, keyed like the schema. */
export type QuestionAnswers = Record<string, string | string[] | boolean | undefined>;

/** The `content` for an accept: empty answers are left out, numbers are parsed. */
export function answerContent(fields: QuestionField[], answers: QuestionAnswers): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const f of fields) {
    const v = answers[f.key];
    if (f.kind === "choice") {
      if (Array.isArray(v) ? v.length : typeof v === "string" && v) out[f.key] = v;
      const other = f.otherKey ? answers[f.otherKey] : undefined;
      if (f.otherKey && typeof other === "string" && other.trim()) out[f.otherKey] = other.trim();
    } else if (f.kind === "boolean") {
      if (typeof v === "boolean") out[f.key] = v;
    } else if (f.kind === "number") {
      const n = typeof v === "string" && v.trim() ? Number(v) : NaN;
      if (Number.isFinite(n)) out[f.key] = f.integer ? Math.trunc(n) : n;
    } else if (typeof v === "string" && v.trim()) out[f.key] = v.trim();
  }
  return out;
}

/** Whether every field has an answer (a typed "other" counts for its choice field). */
export function isComplete(fields: QuestionField[], answers: QuestionAnswers): boolean {
  const content = answerContent(fields, answers);
  return fields.every((f) => f.key in content || (f.kind === "choice" && !!f.otherKey && f.otherKey in content));
}
