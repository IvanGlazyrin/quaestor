/** Shared option normalization (was duplicated as schemaOptions/normalizeOptions). */
import type { FieldSchema, SelectOption } from "@quaestor/spec";
export type RawOptions = Array<SelectOption | string | number> | Record<string, string | number | SelectOption>;
/** Map raw `string | number | SelectOption` to SelectOption. */
export declare function toSelectOption(o: SelectOption | string | number): SelectOption;
/** Normalize October-style options: a sequence or a map keyed by value. */
export declare function normalizeRawOptions(raw?: RawOptions): SelectOption[];
/** Options from a field schema. */
export declare function schemaOptions(schema: FieldSchema): SelectOption[];
/** Explicit `options` win; otherwise fall back to schema.options. */
export declare function normalizeOptions(schema: FieldSchema, options?: SelectOption[]): SelectOption[];
