/** Pure schema helpers for FormEngine (SOLID: separate from rendering + transport). */
import type { FieldErrors, Resolver } from "react-hook-form";
import type { FieldSchema, FormSchema } from "@quaestor/spec";
import { validateValue } from "@/lib/rules";
import { getPath, humanize } from "@/lib/format";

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
    else if (schema.type === "switch" || schema.type === "checkbox") defaults[name] = false;
    else defaults[name] = "";
  }
  return defaults;
}

/** RHF resolver applying Laravel-style rules from schema. */
export function makeResolver(form: FormSchema | undefined): Resolver {
  const fields = flattenFields(form);
  return async (values) => {
    const errors: FieldErrors = {};
    for (const [name, schema] of fields) {
      if (schema.hidden) continue;
      const value = getPath(values as Record<string, unknown>, name);
      const label = schema.label ?? humanize(name);
      const msg = validateValue(value, schema.rules, label);
      if (msg) setNested(errors as Record<string, unknown>, name, { type: "validate", message: msg });
    }
    return { values, errors } as never;
  };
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
