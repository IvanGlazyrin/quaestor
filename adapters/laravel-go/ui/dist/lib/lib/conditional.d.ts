/**
 * Conditional field visibility / enablement.
 * Supports October-CMS `trigger` + simple `dependsOn`.
 */
import type { FieldSchema } from "@quaestor/spec";
export type ValueGetter = (name: string) => unknown;
/** Is a field rendered at all? */
export declare function isFieldVisible(schema: FieldSchema, getValue: ValueGetter): boolean;
/** Is a field editable? */
export declare function isFieldEnabled(schema: FieldSchema, getValue: ValueGetter): boolean;
/** Evaluate an October-CMS style condition string against a sibling value. */
export declare function evalCondition(condition: string, value: unknown): boolean;
/** Build a ValueGetter from a flat values object (dot-path aware). */
export declare function getterFrom(values: Record<string, unknown>): ValueGetter;
