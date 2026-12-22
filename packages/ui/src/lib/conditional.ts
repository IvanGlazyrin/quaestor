/**
 * Conditional field visibility / enablement.
 * Supports October-CMS `trigger` + simple `dependsOn`.
 */
import type { FieldSchema, TriggerCondition } from "@quaestor/spec";
import { getPath } from "./format";

export type ValueGetter = (name: string) => unknown;

/** Is a field rendered at all? */
export function isFieldVisible(schema: FieldSchema, getValue: ValueGetter): boolean {
  if (schema.hidden) return false;

  // dependsOn: string | string[]; show when referenced field(s) are non-empty/truthy.
  if (schema.dependsOn != null) {
    const names = Array.isArray(schema.dependsOn) ? schema.dependsOn : [schema.dependsOn];
    const allTruthy = names.every((n) => isTruthy(getValue(stripBrackets(n))));
    // a field that is also explicitly shown by trigger overrides; keep simple:
    if (!allTruthy && !schema.trigger) return false;
  }

  if (schema.trigger) {
    return applyTrigger(schema.trigger, "show", "hide", getValue);
  }

  return true;
}

/** Is a field editable? */
export function isFieldEnabled(schema: FieldSchema, getValue: ValueGetter): boolean {
  if (schema.disabled || schema.readonly || schema.readOnly) return false;
  if (schema.trigger) {
    return applyTrigger(schema.trigger, "enable", "disable", getValue, true);
  }
  return true;
}

function applyTrigger(
  trigger: TriggerCondition,
  positive: "show" | "enable",
  negative: "hide" | "disable",
  getValue: ValueGetter,
  defaultState = true,
): boolean {
  const action = trigger.action ?? "show";
  const matches = evalCondition(trigger.condition, getValue(stripBrackets(trigger.field)));

  if (action === positive) return matches;
  if (action === negative) return !matches;
  // trigger targets visibility/enablement of the opposite kind; leave state.
  return defaultState;
}

/** Evaluate an October-CMS style condition string against a sibling value. */
export function evalCondition(condition: string, value: unknown): boolean {
  const cond = condition.trim();

  if (cond === "checked") return isTruthy(value);
  if (cond === "unchecked") return !isTruthy(value);
  if (cond === "empty") return isEmptyVal(value);
  if (cond === "notEmpty") return !isEmptyVal(value);

  // value[a,b,c] : value is one of
  const valueMatch = cond.match(/^value\[(.*)\]$/);
  if (valueMatch) {
    const wanted = valueMatch[1].split(",").map((s) => s.trim());
    const cur = value == null ? "" : String(value);
    return wanted.includes(cur);
  }

  // regex[/.../flags]
  const regexMatch = cond.match(/^regex\[(.*)\]$/i);
  if (regexMatch) {
    try {
      const inner = regexMatch[1];
      const m = inner.match(/^\/(.*)\/([a-z]*)$/i);
      const re = m ? new RegExp(m[1], m[2]) : new RegExp(inner);
      return re.test(value == null ? "" : String(value));
    } catch {
      return false;
    }
  }

  // bare value equality fallback
  return (value == null ? "" : String(value)) === cond;
}

function stripBrackets(name: string): string {
  // allow "field[]" style; resolve base name
  return name.replace(/\[.*$/, "");
}

function isTruthy(value: unknown): boolean {
  if (value == null) return false;
  if (typeof value === "boolean") return value;
  if (typeof value === "number") return value !== 0;
  if (typeof value === "string") {
    const v = value.trim().toLowerCase();
    return v !== "" && v !== "0" && v !== "false" && v !== "no";
  }
  if (Array.isArray(value)) return value.length > 0;
  return true;
}

function isEmptyVal(value: unknown): boolean {
  if (value == null) return true;
  if (typeof value === "string") return value.trim() === "";
  if (Array.isArray(value)) return value.length === 0;
  return false;
}

/** Build a ValueGetter from a flat values object (dot-path aware). */
export function getterFrom(values: Record<string, unknown>): ValueGetter {
  return (name: string) => {
    if (name in values) return values[name];
    return getPath(values, name);
  };
}

/**
 * Raw October `conditions` metadata carried by a column or filter schema:
 * a single predicate, a list of them, or a `{ field: expected }` map.
 */
export type ConditionsValue = string | Record<string, unknown> | ConditionsValue[] | null | undefined;

/** A plain field path: `status`, `project.name`. */
const FIELD_PATH = /^[\w$-]+(?:\.[\w$-]+)*$/;

/**
 * Evaluate October-style `conditions` metadata against a value source.
 *
 * Supported subset (everything else is opaque and counts as satisfied):
 * - `field[value1,value2]` - the field equals one of the values;
 * - a bare `field` - the field is truthy (an unknown name is treated as a
 *   backend named scope and stays visible);
 * - October trigger keywords (`checked`, `unchecked`, `empty`, `notEmpty`,
 *   `value[...]`, `regex[...]`) - evaluated against `subject`, the control's
 *   own value;
 * - `{ field: expected }` - every entry matches; an array of expected values
 *   is membership, `true`/`false` is truthiness, `null` is emptiness;
 * - an array of conditions - all of them must match (AND).
 *
 * SQL fragments (`status in (:filtered)`, `CASE ...`) are backend-owned: the
 * UI never parses SQL and never hides a control because of one.
 */
export function matchesConditions(conditions: ConditionsValue, getValue: ValueGetter, subject?: unknown): boolean {
  if (conditions == null) return true;

  if (typeof conditions === "string") return matchesConditionString(conditions, getValue, subject);

  if (Array.isArray(conditions)) {
    return conditions.every((entry) => matchesConditions(entry, getValue, subject));
  }

  if (typeof conditions === "object") {
    return Object.entries(conditions).every(([field, expected]) =>
      valueMatches(getValue(stripBrackets(field)), expected),
    );
  }

  return true;
}

function matchesConditionString(raw: string, getValue: ValueGetter, subject: unknown): boolean {
  const cond = raw.trim();
  if (cond === "") return true;

  // October trigger keywords apply to the control's own value.
  if (/^(checked|unchecked|empty|notEmpty)$/.test(cond) || /^(?:regex|value)\[/.test(cond)) {
    return evalCondition(cond, subject);
  }

  // field[value1,value2] - the field is part of the condition itself.
  const fieldMatch = cond.match(/^([^[\]]+)\[(.*)\]$/);
  if (fieldMatch && FIELD_PATH.test(fieldMatch[1]!.trim())) {
    const wanted = fieldMatch[2]!.split(",").map((s) => s.trim());
    return valueMatches(getValue(stripBrackets(fieldMatch[1]!.trim())), wanted);
  }

  // A bare name is a field when the source has it; otherwise it may be a
  // backend named scope, which the UI leaves alone.
  if (FIELD_PATH.test(cond)) {
    const value = getValue(stripBrackets(cond));
    return value === undefined ? true : isTruthy(value);
  }

  // SQL fragments and anything else stay backend-owned: never hide on them.
  return true;
}

function valueMatches(actual: unknown, expected: unknown): boolean {
  if (Array.isArray(expected)) return expected.some((entry) => valueMatches(actual, entry));
  if (expected === true) return isTruthy(actual);
  if (expected === false) return !isTruthy(actual);
  if (expected == null) return isEmptyVal(actual);
  // A shape the UI cannot compare (daterange object, ...): fail open.
  if (typeof expected === "object") return true;
  // October form/filter values compare as strings: 1 == "1", true == 1.
  return scalar(actual) === scalar(expected);
}

function scalar(value: unknown): string {
  if (value == null) return "";
  if (typeof value === "boolean") return value ? "1" : "0";
  return String(value);
}
