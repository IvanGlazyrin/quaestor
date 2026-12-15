/** Shared nested-form normalization (repeater + nestedform). */
import type { FieldSchema } from "@quaestor/spec";
/** Normalize `form` (map | array) into [name, schema] pairs. */
export declare function normalizeNested(form: FieldSchema["form"]): Array<[string, FieldSchema]>;
export declare function slug(s: string): string;
