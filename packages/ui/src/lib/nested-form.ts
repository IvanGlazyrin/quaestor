/** Shared nested-form normalization (repeater + nestedform). */
import type { FieldSchema } from "@quaestor/spec";

/** Normalize `form` (map | array) into [name, schema] pairs. */
export function normalizeNested(form: FieldSchema["form"]): Array<[string, FieldSchema]> {
  if (!form) return [];
  if (Array.isArray(form)) {
    return form.map((f, i) => [f.label ? slug(f.label) : `field_${i}`, f]);
  }
  return Object.entries(form);
}

export function slug(s: string): string {
  return s
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "");
}
