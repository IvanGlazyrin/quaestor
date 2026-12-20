/** Pure schema helpers for FormEngine (SOLID: separate from rendering + transport). */
import type { FieldErrors, Resolver } from "react-hook-form";
import type { FieldSchema, FormFields, FormProps, FormSchema } from "@quaestor/spec";
import { addRequiredRule } from "@quaestor/spec/normalize-resource";
import { validateValue } from "@/lib/rules";
import { translate, type TFunction } from "@/lib/i18n";
import { getPath, humanize } from "@/lib/format";
import { getterFrom, isFieldVisible } from "@/lib/conditional";
import { normalizeNested } from "@/lib/nested-form";

/** Flatten every field across fields + tabs + secondaryTabs. */
export function flattenFields(form?: FormSchema): Array<[string, FieldSchema]> {
  if (!form) return [];
  const out: Array<[string, FieldSchema]> = [];
  for (const [name, schema] of Object.entries(form.fields ?? {})) out.push([name, schema]);
  for (const fields of Object.values(form.tabs ?? {})) {
    for (const [name, schema] of Object.entries(fields)) out.push([name, schema]);
  }
  for (const fields of Object.values(form.secondaryTabs ?? {})) {
    for (const [name, schema] of Object.entries(fields)) out.push([name, schema]);
  }
  return out;
}

/**
 * Widget-appropriate starting value: the schema default when present,
 * otherwise the widget's empty value ([] for repeaters, {} for nested forms,
 * false for booleans, null for numbers, "" for everything else).
 */
export function defaultFieldValue(schema: FieldSchema): unknown {
  if (schema.default !== undefined) return schema.default;
  switch (schema.type) {
    case "repeater":
      return [];
    case "nestedform":
      return {};
    case "switch":
    case "checkbox":
      return false;
    case "number":
      return null;
    default:
      return "";
  }
}

export function buildDefaults(
  form: FormSchema | undefined,
  record?: Record<string, unknown> | null,
): Record<string, unknown> {
  const defaults: Record<string, unknown> = {};
  for (const [name, schema] of flattenFields(form)) {
    const fromRecord = record ? getPath(record, name) : undefined;
    defaults[name] = fromRecord !== undefined ? fromRecord : defaultFieldValue(schema);
  }
  return defaults;
}

/** Whether a field carries submittable data (not hidden/read-only/disabled, not a non-data section/partial). */
export function isDataField(schema: FieldSchema): boolean {
  return (
    !schema.hidden &&
    !schema.readOnly &&
    !schema.readonly &&
    !schema.disabled &&
    schema.type !== "section" &&
    schema.type !== "partial"
  );
}

/**
 * Container widgets render their children (and their children's errors)
 * themselves: a server error nested under the container belongs to it.
 */
export function isContainerField(schema: FieldSchema): boolean {
  return schema.type === "repeater" || schema.type === "nestedform";
}

/**
 * A `section` field becomes a collapsible group when it opts in with
 * `collapsible: true` (top-level) or `props: { collapsible: true }`.
 * FormFieldsGrid then nests the fields that follow it (until the next
 * `section`) inside the group.
 */
export function isCollapsibleSection(schema: FieldSchema): boolean {
  if (schema.type !== "section") return false;
  if (schema.collapsible === true) return true;
  const props = schema.props;
  return typeof props === "object" && props !== null && props.collapsible === true;
}

/** Collapsible sections start expanded unless `collapsed: true` is set (also via props). */
export function sectionStartsCollapsed(schema: FieldSchema): boolean {
  if (schema.collapsed === true) return true;
  const props = schema.props;
  return typeof props === "object" && props !== null && props.collapsed === true;
}

/**
 * Form paths that drive a field's visibility/enablement: `dependsOn` and
 * `trigger.field`, with `field[]` reduced to `field` (same as the evaluators in
 * `@/lib/conditional`). Inside a repeater row a name may resolve to a sibling
 * first and to the global path second, so both paths are returned. Used to
 * scope value subscriptions to exactly what the field reads.
 */
export function fieldDependencyPaths(name: string, schema: FieldSchema): string[] {
  const paths = new Set<string>();
  const parentPath = name.split(".").slice(0, -1).join(".");
  const add = (raw: string) => {
    const dep = raw.replace(/\[.*$/, "").trim();
    if (!dep) return;
    for (const candidate of dependencyCandidates(parentPath, dep)) paths.add(candidate);
  };
  if (schema.dependsOn != null) {
    for (const dep of Array.isArray(schema.dependsOn) ? schema.dependsOn : [schema.dependsOn]) add(dep);
  }
  if (schema.trigger?.field) add(schema.trigger.field);
  return [...paths];
}

/**
 * Paths a dependency `dep` of a field under `parentPath` may resolve to, in
 * read order: the row-sibling form first (when `dep` is relative), then the
 * dependency as written. An already-absolute dependency is not prefixed again.
 * Shared by the value getter and the subscription so the two cannot drift.
 */
export function dependencyCandidates(parentPath: string, dep: string): string[] {
  if (!parentPath || dep === parentPath || dep.startsWith(`${parentPath}.`)) return [dep];
  return [`${parentPath}.${dep}`, dep];
}

/** Whether a field renders (and validates) in the given form mode. */
export function fieldVisibleForMode(schema: FieldSchema, mode: FormProps["mode"]): boolean {
  if (mode === "create" && (schema.hiddenOnCreate || schema.updateOnly)) return false;
  // `@create` only renders on create; `@update` renders on edit/preview.
  if ((mode === "edit" || mode === "preview") && (schema.hiddenOnUpdate || schema.createOnly)) return false;
  return true;
}

/** Drop fields that don't render in this mode (used by both rendering and validation). */
export function filterFieldsForMode(fields: FormFields, mode: FormProps["mode"]): FormFields {
  return Object.fromEntries(Object.entries(fields).filter(([, schema]) => fieldVisibleForMode(schema, mode)));
}

/** RHF resolver applying Laravel-style rules from schema (incl. nested fields).
 * Skips fields that are hidden by mode or by `dependsOn`/`trigger` conditions.
 * `t` is the locale-bound translator; without it messages fall back to Russian. */
export function makeResolver(
  form: FormSchema | undefined,
  mode: FormProps["mode"] = "create",
  t: TFunction = translate,
): Resolver {
  const fields = flattenFields(form);
  return async (values) => {
    const errors: FieldErrors = {};
    const getValue = getterFrom(values as Record<string, unknown>);
    for (const [name, schema] of fields) {
      if (!isDataField(schema) || !fieldVisibleForMode(schema, mode) || !isFieldVisible(schema, getValue)) continue;
      validateField(name, schema, values as Record<string, unknown>, errors as Record<string, unknown>, t);
    }
    return { values, errors } as never;
  };
}

function validateField(
  name: string,
  schema: FieldSchema,
  values: Record<string, unknown>,
  errors: Record<string, unknown>,
  t: TFunction,
): void {
  const value = getPath(values, name);
  const label = schema.label ?? humanize(name);

  // top-level rules
  const rules = addRequiredRule(schema.rules ?? "", schema.required === true);
  const msg = validateValue(value, rules, label, t);
  if (msg) setNested(errors, name, { type: "validate", message: msg });

  if (schema.type === "nestedform") {
    // nested fields under name.*
    for (const [n, s] of normalizeNested(schema.form)) validateField(`${name}.${n}`, s, values, errors, t);
    return;
  }

  if (schema.type === "repeater") {
    const arr = Array.isArray(value) ? value : [];
    // min/max items
    if (schema.minItems != null && arr.length < schema.minItems) {
      setNested(errors, name, {
        type: "validate",
        message: t("validation.repeaterMin", { label, min: schema.minItems }),
      });
    }
    if (schema.maxItems != null && arr.length > schema.maxItems) {
      setNested(errors, name, {
        type: "validate",
        message: t("validation.repeaterMax", { label, max: schema.maxItems }),
      });
    }
    // validate nested field `rules` for each item (recursive -> nested repeater)
    const nested = normalizeNested(schema.form);
    arr.forEach((_item, i) => {
      for (const [n, s] of nested) validateField(`${name}.${i}.${n}`, s, values, errors, t);
    });
  }
}

export function setNested(obj: Record<string, unknown>, path: string, val: unknown): void {
  const parts = path.split(".");
  let cur = obj;
  for (let i = 0; i < parts.length - 1; i++) {
    const k = parts[i];
    if (typeof cur[k] !== "object" || cur[k] == null) cur[k] = /^\d+$/.test(parts[i + 1]) ? [] : {};
    cur = cur[k] as Record<string, unknown>;
  }
  cur[parts[parts.length - 1]] = val;
}

export function firstKey(obj: Record<string, unknown>): string {
  return Object.keys(obj)[0] ?? "";
}
