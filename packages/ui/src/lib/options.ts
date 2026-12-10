/** Shared option normalization (was duplicated as schemaOptions/normalizeOptions). */
import type { FieldSchema, SelectOption } from "@quaestor/spec";

export type RawOptions = Array<SelectOption | string | number> | Record<string, string | number | SelectOption>;

/** Map raw `string | number | SelectOption` to SelectOption. */
export function toSelectOption(o: SelectOption | string | number): SelectOption {
  return typeof o === "string" || typeof o === "number"
    ? { value: o, label: String(o) }
    : { value: o.value, label: o.label, disabled: o.disabled };
}

/** Normalize October-style options: a sequence or a map keyed by value. */
export function normalizeRawOptions(raw: RawOptions = []): SelectOption[] {
  if (Array.isArray(raw)) return raw.map(toSelectOption);
  return Object.entries(raw).map(([value, label]) => {
    if (label != null && typeof label === "object") {
      const opt = label as SelectOption;
      return { value: opt.value ?? value, label: opt.label || value, disabled: opt.disabled };
    }
    return { value, label: String(label ?? value) };
  });
}

/** Options from a field schema. */
export function schemaOptions(schema: FieldSchema): SelectOption[] {
  return normalizeRawOptions((schema.options ?? []) as RawOptions);
}

/** Explicit `options` win; otherwise fall back to schema.options. */
export function normalizeOptions(schema: FieldSchema, options?: SelectOption[]): SelectOption[] {
  if (options && options.length) return options;
  return schemaOptions(schema);
}
