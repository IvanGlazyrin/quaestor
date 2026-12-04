/** Label + value formatting helpers. Pure; no backend coupling. */

/** "project_id" -> "Project", "is_active" -> "Is active". */
export function humanize(name: string): string {
  const last = name.split(".").pop() ?? name;
  return last
    .replace(/[_-]+/g, " ")
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/\s+/g, " ")
    .trim()
    .replace(/^./, (c) => c.toUpperCase())
    .replace(/\bid\b/i, "ID");
}

/** Resolve a dot-path ("project.name") against a record. */
export function getPath(record: unknown, path: string): unknown {
  if (record == null) return undefined;
  const parts = path.split(".");
  let cur: unknown = record;
  for (const p of parts) {
    if (cur == null) return undefined;
    if (typeof cur === "object") {
      cur = (cur as Record<string, unknown>)[p];
    } else {
      return undefined;
    }
  }
  return cur;
}

export function formatCellValue(value: unknown, type?: string): string {
  if (value == null || value === "") return "—";
  switch (type) {
    case "boolean":
    case "switch":
      return truthy(value) ? "Да" : "Нет";
    case "date":
      return formatDate(value, false);
    case "datetime":
      return formatDate(value, true);
    case "number":
      return typeof value === "number" ? value.toLocaleString() : String(value);
    case "relation":
      if (typeof value === "object") {
        const obj = value as Record<string, unknown>;
        return String(obj.name ?? obj.label ?? obj.title ?? obj.id ?? "—");
      }
      return String(value);
    default:
      if (typeof value === "object") return JSON.stringify(value);
      return String(value);
  }
}

export function truthy(value: unknown): boolean {
  if (typeof value === "string") {
    const v = value.trim().toLowerCase();
    return v === "1" || v === "true" || v === "yes" || v === "on";
  }
  return Boolean(value);
}

function formatDate(value: unknown, withTime: boolean): string {
  const d = value instanceof Date ? value : new Date(String(value));
  if (Number.isNaN(d.getTime())) return String(value);
  return withTime ? d.toLocaleString() : d.toLocaleDateString();
}
