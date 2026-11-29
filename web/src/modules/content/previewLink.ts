/** Fill a preview template from `orso.json`. Field tokens keep their stored text. */
export function previewLink(
  template: string,
  id: string,
  primary: string,
  fields: Record<string, unknown>,
): string {
  const primaryValue = fieldString(fields, primary) || id;
  const rendered = template.replace(/\{([^{}]+)\}/g, (_m, key: string) => {
    switch (key) {
      case "slug":
      case "id":
        return id;
      case "primary":
        return primaryValue;
      default:
        return fieldString(fields, key);
    }
  }).trim();
  if (!rendered || rendered.includes("..")) return "";
  return rendered.startsWith("/") ? rendered : `/${rendered}`;
}

function fieldString(fields: Record<string, unknown>, key: string): string {
  const name = key.startsWith("fields.") ? key.slice("fields.".length) : key;
  const value = fields[name];
  if (typeof value === "string" || typeof value === "number" || typeof value === "boolean") return String(value);
  return "";
}