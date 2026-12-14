/** Pure schema helpers for FormEngine (SOLID: separate from rendering + transport). */
import type { FieldErrors, Resolver } from "react-hook-form";
import type { FieldSchema, FormFields, FormProps, FormSchema } from "@quaestor/spec";
import { addRequiredRule } from "@quaestor/spec/normalize-resource";
import { validateValue } from "@/lib/rules";
import { getPath, humanize } from "@/lib/format";
import { getterFrom, isFieldVisible } from "@/lib/conditional";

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

export function buildDefaults(form: FormSchema | undefined, record?: Record<string, unknown> | null): Record<string, unknown> {
  const defaults: Record<string, unknown> = {};
  for (const [name, schema] of flattenFields(form)) {
    const fromRecord = record ? getPath(record, name) : undefined;
    if (fromRecord !== undefined) defaults[name] = fromRecord;
    else if (schema.default !== undefined) defaults[name] = schema.default;
    else if (schema.type === "repeater") defaults[name] = [];
    else if (schema.type === "nestedform") defaults[name] = schema.default ?? {};
    else if (schema.type === "switch" || schema.type === "checkbox") defaults[name] = false;
    else defaults[name] = "";
  }
  return defaults;
}

/** Whether a field carries submittable data (not hidden/read-only/disabled, not a non-data section/partial). */
export function isDataField(schema: FieldSchema): boolean {
  return !schema.hidden && !schema.readOnly && !schema.readonly && !schema.disabled && schema.type !== "section" && schema.type !== "partial";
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
 * Skips fields that are hidden by mode or by `dependsOn`/`trigger` conditions. */
export function makeResolver(form: FormSchema | undefined, mode: FormProps["mode"] = "create"): Resolver {
  const fields = flattenFields(form);
  return async (values) => {
    const errors: FieldErrors = {};
    const getValue = getterFrom(values as Record<string, unknown>);
    for (const [name, schema] of fields) {
      if (!isDataField(schema) || !fieldVisibleForMode(schema, mode) || !isFieldVisible(schema, getValue)) continue;
      validateField(name, schema, values as Record<string, unknown>, errors as Record<string, unknown>);
    }
    return { values, errors } as never;
  };
}

function validateField(name: string, schema: FieldSchema, values: Record<string, unknown>, errors: Record<string, unknown>): void {
  const value = getPath(values, name);
  const label = schema.label ?? humanize(name);

  // top-level rules
  const rules = addRequiredRule(schema.rules ?? "", schema.required === true);
  const msg = validateValue(value, rules, label);
  if (msg) setNested(errors, name, { type: "validate", message: msg });

  if (schema.type === "nestedform") {
    // nested fields under name.*
    for (const [n, s] of nestedEntries(schema)) validateField(`${name}.${n}`, s, values, errors);
    return;
  }

  if (schema.type === "repeater") {
    const arr = Array.isArray(value) ? value : [];
    // min/max items
    if (schema.minItems != null && arr.length < schema.minItems) {
      setNested(errors, name, { type: "validate", message: `${label}: минимум ${schema.minItems} элементов.` });
    }
    if (schema.maxItems != null && arr.length > schema.maxItems) {
      setNested(errors, name, { type: "validate", message: `${label}: максимум ${schema.maxItems} элементов.` });
    }
    // validate nested field `rules` for each item (recursive -> nested repeater)
    const nested = nestedEntries(schema);
    arr.forEach((_item, i) => {
      for (const [n, s] of nested) validateField(`${name}.${i}.${n}`, s, values, errors);
    });
  }
}

function nestedEntries(schema: FieldSchema): Array<[string, FieldSchema]> {
  const form = schema.form;
  if (!form) return [];
  if (Array.isArray(form)) return form.map((f, i) => [f.label ? slugLabel(f.label) : `field_${i}`, f]);
  return Object.entries(form);
}

function slugLabel(s: string): string {
  return s.toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_+|_+$/g, "");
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
