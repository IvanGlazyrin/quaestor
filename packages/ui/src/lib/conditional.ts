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
