import type { FieldDescriptor } from "@/core/types";

/**
 * Check a draft against its field descriptors before saving, as the daemon does on save:
 * required values present (and not empty for `notEmpty` fields), string patterns matched, nested objects, list items
 * and block/union items included, and list lengths against `minItems`/`maxItems`. Keys are field paths joined with "." (`seo.title`,
 * `faq.1.question`), the same keys the form and the daemon's `invalid_schema` details use.
 */
export function fieldErrors(descriptor: FieldDescriptor | null | undefined, value: unknown): Record<string, string> {
  const errors: Record<string, string> = {};
  if (descriptor && isObject(value)) checkObject(descriptor, value, [], errors);
  return errors;
}

/** Types whose empty string means "not filled in". */
const TEXT_TYPES = new Set(["string", "date", "image", "enum", "reference", "code", "uuid", "file", "color"]);

function isObject(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value);
}

function checkObject(d: FieldDescriptor, value: Record<string, unknown>, path: (string | number)[], errors: Record<string, string>) {
  for (const [name, child] of Object.entries(d.properties ?? {})) checkValue(child, value[name], [...path, name], errors);
}

function checkValue(d: FieldDescriptor, value: unknown, path: (string | number)[], errors: Record<string, string>) {
  const key = path.join(".");
  if (value === undefined || value === null) {
    if (d.required !== false) errors[key] = "required";
    return;
  }
  if (typeof value === "string") {
    if (value === "") {
      if (d.notEmpty && TEXT_TYPES.has(d.type)) errors[key] = "required";
      return;
    }
    if (d.pattern) {
      let re: RegExp | null = null;
      try { re = new RegExp(d.pattern); } catch { errors[key] = "pattern is not a valid regular expression"; }
      if (re && !re.test(value)) errors[key] = d.patternMessage ?? "does not match the pattern";
    }
    return;
  }
  if (Array.isArray(value)) {
    if (d.minItems !== undefined && value.length < d.minItems) errors[key] = `add at least ${d.minItems} ${d.minItems === 1 ? "item" : "items"}`;
    else if (d.maxItems !== undefined && value.length > d.maxItems) errors[key] = `use at most ${d.maxItems} ${d.maxItems === 1 ? "item" : "items"}`;
    if (d.type === "array" && d.items) value.forEach((item, index) => checkValue(d.items!, item, [...path, index], errors));
    return;
  }
  if (!isObject(value)) return;
  if (d.type === "union") {
    const disc = d.discriminator;
    const variant = disc ? d.variants?.find(v => v.properties?.[disc]?.values?.[0] === value[disc]) : undefined;
    if (variant) checkObject(variant, value, path, errors);
  } else if (d.type === "object") checkObject(d, value, path, errors);
}
