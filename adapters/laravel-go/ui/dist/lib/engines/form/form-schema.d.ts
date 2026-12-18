/** Pure schema helpers for FormEngine (SOLID: separate from rendering + transport). */
import type { Resolver } from "react-hook-form";
import type { FieldSchema, FormFields, FormProps, FormSchema } from "@quaestor/spec";
import { type TFunction } from "@/lib/i18n";
/** Flatten every field across fields + tabs + secondaryTabs. */
export declare function flattenFields(form?: FormSchema): Array<[string, FieldSchema]>;
/**
 * Widget-appropriate starting value: the schema default when present,
 * otherwise the widget's empty value ([] for repeaters, {} for nested forms,
 * false for booleans, null for numbers, "" for everything else).
 */
export declare function defaultFieldValue(schema: FieldSchema): unknown;
export declare function buildDefaults(form: FormSchema | undefined, record?: Record<string, unknown> | null): Record<string, unknown>;
/** Whether a field carries submittable data (not hidden/read-only/disabled, not a non-data section/partial). */
export declare function isDataField(schema: FieldSchema): boolean;
/**
 * Container widgets render their children (and their children's errors)
 * themselves: a server error nested under the container belongs to it.
 */
export declare function isContainerField(schema: FieldSchema): boolean;
/**
 * A `section` field becomes a collapsible group when it opts in with
 * `collapsible: true` (top-level) or `props: { collapsible: true }`.
 * FormFieldsGrid then nests the fields that follow it (until the next
 * `section`) inside the group.
 */
export declare function isCollapsibleSection(schema: FieldSchema): boolean;
/** Collapsible sections start expanded unless `collapsed: true` is set (also via props). */
export declare function sectionStartsCollapsed(schema: FieldSchema): boolean;
/** Whether a field renders (and validates) in the given form mode. */
export declare function fieldVisibleForMode(schema: FieldSchema, mode: FormProps["mode"]): boolean;
/** Drop fields that don't render in this mode (used by both rendering and validation). */
export declare function filterFieldsForMode(fields: FormFields, mode: FormProps["mode"]): FormFields;
/** RHF resolver applying Laravel-style rules from schema (incl. nested fields).
 * Skips fields that are hidden by mode or by `dependsOn`/`trigger` conditions.
 * `t` is the locale-bound translator; without it messages fall back to Russian. */
export declare function makeResolver(form: FormSchema | undefined, mode?: FormProps["mode"], t?: TFunction): Resolver;
export declare function setNested(obj: Record<string, unknown>, path: string, val: unknown): void;
export declare function firstKey(obj: Record<string, unknown>): string;
