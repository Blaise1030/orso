import type { DesignTokens, FieldDescriptor } from "@/core/types";

/**
 * DESIGN.md tokens shown in the same field form as content entries. Token groups are maps keyed
 * by name (`colors: { primary: "#111" }`); the form edits them as lists of `{ name, ... }` items,
 * converted back on every change. Unknown keys, top level and inside a style, are carried over.
 */

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj => !!v && typeof v === "object" && !Array.isArray(v);

const text = (label?: string, required = true): FieldDescriptor => ({ type: "string", required, ...(label ? { label } : {}) });
const named = (label: string, value: FieldDescriptor, fallback: Obj): FieldDescriptor => ({
  type: "array",
  required: false,
  label,
  items: { type: "object", required: true, label: label.replace(/s$/, ""), default: fallback, properties: { name: text("Name"), value } },
});

export const DESIGN_FIELDS: FieldDescriptor = {
  type: "object",
  required: true,
  properties: {
    brand: { type: "object", required: true, label: "Brand", properties: { name: text("Name", false), description: text("Description", false) } },
    colors: named("Colours", { type: "color", required: true, label: "Value" }, { name: "color", value: "#000000" }),
    typography: {
      type: "array",
      required: false,
      label: "Typography",
      items: {
        type: "object",
        required: true,
        label: "Style",
        default: { name: "style", fontFamily: "Inter", fontSize: "16px", fontWeight: 400, lineHeight: "1.5" },
        properties: {
          name: text("Name"),
          fontFamily: text("Font family"),
          fontSize: text("Font size"),
          fontWeight: { type: "number", required: true, label: "Font weight" },
          lineHeight: text("Line height"),
          letterSpacing: text("Letter spacing", false),
        },
      },
    },
    rounded: named("Rounded", text("Value"), { name: "size", value: "8px" }),
    spacing: named("Spacing", text("Value"), { name: "size", value: "8px" }),
  },
};

const VALUE_GROUPS = ["colors", "rounded", "spacing"] as const;
const GROUPS = [...VALUE_GROUPS, "typography"] as const;
const NUMBER = /^(\d+(\.\d+)?|\.\d+)$/;

/** Tokens → the form's value. */
export function toForm(tokens: DesignTokens): Obj {
  const group = (name: string) => (isObj(tokens[name]) ? tokens[name] as Obj : {});
  const form: Obj = { brand: { name: tokens.name, description: tokens.description } };
  for (const g of VALUE_GROUPS) form[g] = Object.entries(group(g)).map(([name, value]) => ({ name, value: value === undefined || value === null ? "" : String(value) }));
  form.typography = Object.entries(group("typography")).map(([name, style]) => {
    const s = isObj(style) ? style : {};
    return { ...s, name, ...(s.lineHeight !== undefined ? { lineHeight: String(s.lineHeight) } : {}) };
  });
  return form;
}

/** Name problems keyed by field path (`colors.1.name`), the way the form shows errors. */
export function formErrors(form: Obj): Record<string, string> {
  const errors: Record<string, string> = {};
  for (const g of GROUPS) {
    const seen = new Set<string>();
    (Array.isArray(form[g]) ? form[g] as unknown[] : []).forEach((item, i) => {
      const name = isObj(item) && typeof item.name === "string" ? item.name.trim() : "";
      if (!name) errors[`${g}.${i}.name`] = "enter a name";
      else if (seen.has(name)) errors[`${g}.${i}.name`] = "name already used";
      seen.add(name);
    });
  }
  return errors;
}

/** The form's value → tokens, on top of `base` so unknown keys and key order survive. */
export function fromForm(form: Obj, base: DesignTokens): DesignTokens {
  const out: DesignTokens = { ...base };
  const brand = isObj(form.brand) ? form.brand : {};
  for (const key of ["name", "description"] as const) {
    if (brand[key] === undefined || brand[key] === "") delete out[key];
    else out[key] = brand[key];
  }
  const list = (g: string) => (Array.isArray(form[g]) ? (form[g] as unknown[]).filter(isObj) : []);
  for (const g of GROUPS) {
    const items = list(g);
    if (!items.length && !(g in base)) continue;
    out[g] = Object.fromEntries(items.map(({ name, ...rest }) => {
      if (g !== "typography") return [String(name).trim(), rest.value];
      const style = Object.fromEntries(Object.entries(rest).filter(([, v]) => v !== undefined && v !== ""));
      if (typeof style.lineHeight === "string" && NUMBER.test(style.lineHeight.trim())) style.lineHeight = Number(style.lineHeight);
      return [String(name).trim(), style];
    }));
  }
  return out;
}
