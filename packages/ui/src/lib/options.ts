/** Shared option normalization (was duplicated as schemaOptions/normalizeOptions). */
import type { FieldSchema, SelectOption } from "@quaestor/spec";

/** Map raw `string | number | SelectOption` to SelectOption. */
export function toSelectOption(o: SelectOption | string | number): SelectOption {
  return typeof o === "string" || typeof o === "number"
    ? { value: o, label: String(o) }
    : { value: o.value, label: o.label, disabled: o.disabled };
}

/** Options from a field schema. */
export function schemaOptions(schema: FieldSchema): SelectOption[] {
  const raw = schema.options ?? [];
  if (Array.isArray(raw)) return raw.map(toSelectOption);
  return Object.entries(raw).map(([value, label]) => {
    if (label != null && typeof label === "object") {
      const opt = label as SelectOption;
      return { value: opt.value ?? value, label: opt.label || value, disabled: opt.disabled };
    }
    return { value, label: String(label ?? value) };
  });
}

/** Explicit `options` win; otherwise fall back to schema.options. */
export function normalizeOptions(schema: FieldSchema, options?: SelectOption[]): SelectOption[] {
  if (options && options.length) return options;
  return schemaOptions(schema);
}
