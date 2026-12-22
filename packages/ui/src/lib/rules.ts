/**
 * Minimal Laravel-style validation-rules engine.
 *
 * FieldSchema.rules is a pipe string, e.g. "required|max:64|email".
 * We parse it and validate a value, returning a human message or null.
 * The backend adapter MUST re-validate server-side; this is UX only.
 *
 * Cross-stack contract: this engine mirrors adapters/laravel-go/validation.go
 * and adapters/laravel-php/src/Validation.php. The guaranteed common subset and
 * its semantics are documented in spec/rule-vectors.md; the shared cases are
 * asserted by all three stacks from spec/rule-vectors.json.
 *
 * `unique` and `exists` are server-only: they need the database, which the
 * browser does not have. They are an explicit no-op here (never an error) and
 * are enforced by the Go/PHP adapters - see spec/rule-vectors.md.
 *
 * Messages go through the i18n layer: callers that have a locale-bound
 * translator (the form resolver) pass it as `t`; direct callers get the
 * Russian default, exactly like the rest of the UI.
 */
import { translate, type TFunction } from "./i18n";

export interface ParsedRule {
  name: string;
  params: string[];
}

export function parseRules(rules?: string): ParsedRule[] {
  if (!rules) return [];
  return rules
    .split("|")
    .map((r) => r.trim())
    .filter(Boolean)
    .map((token) => {
      const idx = token.indexOf(":");
      if (idx === -1) return { name: token.toLowerCase(), params: [] };
      const name = token.slice(0, idx).toLowerCase();
      const arg = token.slice(idx + 1);
      // Laravel allows comma-separated params; keep quoted lists and the
      // whole regex body (which may itself contain commas) intact.
      const params = name === "regex" || name === "not_regex" ? [arg] : splitParams(arg);
      return { name, params };
    });
}

function splitParams(arg: string): string[] {
  const out: string[] = [];
  let cur = "";
  let inQuote = false;
  for (const ch of arg) {
    if (ch === '"') {
      inQuote = !inQuote;
      continue;
    }
    if (ch === "," && !inQuote) {
      out.push(cur);
      cur = "";
    } else {
      cur += ch;
    }
  }
  out.push(cur);
  return out.map((s) => s.trim());
}

const NUMERIC_RE = /^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/;
const INTEGER_RE = /^[+-]?\d+$/;
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const DATE_RE = /^(\d{4})-(\d{2})-(\d{2})(?:[T ](\d{2}):(\d{2})(?::(\d{2}))?)?$/;

function isEmpty(value: unknown): boolean {
  if (value == null) return true;
  if (typeof value === "string") return value.trim() === "";
  if (Array.isArray(value)) return value.length === 0;
  return false;
}

export function hasRule(rules: string | undefined, name: string): boolean {
  return parseRules(rules).some((r) => r.name === name);
}

export function isRequired(rules: string | undefined): boolean {
  return hasRule(rules, "required");
}

/** Validate a single value against a Laravel-style rules string. */
export function validateValue(
  value: unknown,
  rules: string | undefined,
  label = "Field",
  t: TFunction = translate,
): string | null {
  const parsed = parseRules(rules);
  const required = parsed.some((r) => r.name === "required");

  if (isEmpty(value)) {
    if (required) return t("validation.required", { label });
    // Remaining rules are skipped for empty optional values.
    return null;
  }

  for (const rule of parsed) {
    const err = checkRule(value, rule, label, t);
    if (err) return err;
  }
  return null;
}

function checkRule(value: unknown, rule: ParsedRule, label: string, t: TFunction): string | null {
  const { name, params } = rule;
  const str = stringify(value);

  switch (name) {
    case "required":
    case "nullable":
    case "sometimes":
      return null;
    case "string":
      return typeof value === "string" ? null : t("validation.string", { label });
    case "numeric":
      return isNumericValue(value) ? null : t("validation.numeric", { label });
    case "integer":
      return isIntegerValue(value) ? null : t("validation.integer", { label });
    case "boolean":
      return isBool(value) ? null : t("validation.boolean", { label });
    case "array":
      return Array.isArray(value) ? null : t("validation.array", { label });
    case "email":
      return EMAIL_RE.test(str) ? null : t("validation.email", { label });
    case "url":
      return isHttpUrl(str) ? null : t("validation.url", { label });
    case "date":
      return isDate(str) ? null : t("validation.date", { label });
    case "max": {
      const n = numericParam(params[0]);
      if (n === null) return null;
      const len = measureLength(value);
      return len <= n ? null : t("validation.max", { label, max: n });
    }
    case "min": {
      const n = numericParam(params[0]);
      if (n === null) return null;
      const len = measureLength(value);
      return len >= n ? null : t("validation.min", { label, min: n });
    }
    case "between": {
      const a = numericParam(params[0]);
      const b = numericParam(params[1]);
      if (a === null || b === null) return null;
      const len = measureLength(value);
      return len >= a && len <= b ? null : t("validation.between", { label, min: a, max: b });
    }
    case "size": {
      const n = numericParam(params[0]);
      if (n === null) return null;
      return measureLength(value) === n ? null : t("validation.size", { label, size: n });
    }
    case "in":
      return params.includes(str) ? null : t("validation.in", { label });
    case "not_in":
      return !params.includes(str) ? null : t("validation.notIn", { label });
    case "regex": {
      const re = compileRegex(params[0]);
      if (!re) return null;
      return re.test(str) ? null : t("validation.regex", { label });
    }
    case "not_regex": {
      const re = compileRegex(params[0]);
      if (!re) return null;
      return !re.test(str) ? null : t("validation.notRegex", { label });
    }
    case "unique":
    case "exists":
      // Server-only: the client cannot query the database. Deliberately a
      // no-op (not an "unknown rule" fallthrough) so the intent is explicit;
      // the Go/PHP adapters enforce it (spec/rule-vectors.md).
      return null;
    default:
      // Unknown rule: don't block (backend will re-validate).
      return null;
  }
}

/** Rule parameters use the same strict decimal grammar as `numeric`. */
function numericParam(param: string | undefined): number | null {
  if (param === undefined) return null;
  const s = param.trim();
  if (!NUMERIC_RE.test(s)) return null;
  const n = Number(s);
  return Number.isFinite(n) ? n : null;
}

function isNumericValue(value: unknown): boolean {
  if (typeof value === "number") return Number.isFinite(value);
  if (typeof value === "string") return NUMERIC_RE.test(value.trim());
  return false;
}

function isIntegerValue(value: unknown): boolean {
  if (typeof value === "number") return Number.isInteger(value);
  if (typeof value === "string") return INTEGER_RE.test(value.trim());
  return false;
}

function isBool(value: unknown): boolean {
  return value === true || value === false || value === 0 || value === 1 || value === "0" || value === "1";
}

function isLeapYear(year: number): boolean {
  return (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0;
}

const DAYS_IN_MONTH = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];

/** Canonical date subset: YYYY-MM-DD with an optional HH:MM[:SS] time. */
function isDate(str: string): boolean {
  const m = DATE_RE.exec(str.trim());
  if (!m) return false;
  const year = Number(m[1]);
  const month = Number(m[2]);
  const day = Number(m[3]);
  const hour = m[4] === undefined ? 0 : Number(m[4]);
  const minute = m[5] === undefined ? 0 : Number(m[5]);
  const second = m[6] === undefined ? 0 : Number(m[6]);
  if (month < 1 || month > 12) return false;
  if (hour > 23 || minute > 59 || second > 59) return false;
  const lastDay = month === 2 && isLeapYear(year) ? 29 : DAYS_IN_MONTH[month - 1];
  return day >= 1 && day <= lastDay;
}

function isHttpUrl(str: string): boolean {
  const s = str.trim();
  // Internal whitespace never belongs in a URL (the parser would silently
  // strip tabs/newlines or percent-encode spaces, hiding typos).
  if (!s || /[ \t\r\n\v\f]/.test(s)) return false;
  try {
    const url = new URL(s);
    if (url.protocol !== "http:" && url.protocol !== "https:") return false;
    if (url.hostname === "") return false;
    if (url.port !== "") {
      const port = Number(url.port);
      if (port < 1 || port > 65535) return false;
    }
    return true;
  } catch {
    return false;
  }
}

/** Length used by min/max/between/size: code points, items or the number. */
function measureLength(value: unknown): number {
  if (typeof value === "number") return value;
  if (Array.isArray(value)) return value.length;
  if (typeof value === "boolean") return value ? 1 : 0;
  if (value == null) return 0;
  const s = typeof value === "object" ? JSON.stringify(value) : String(value);
  return [...s].length;
}

/** Scalar-to-string form shared with Go/PHP for in/not_in and regex. */
function stringify(value: unknown): string {
  if (value == null) return "";
  if (typeof value === "boolean") return value ? "1" : "0";
  if (typeof value === "string") return value;
  if (typeof value === "number") return String(value);
  try {
    return JSON.stringify(value) ?? "";
  } catch {
    return String(value);
  }
}

function compileRegex(pattern: string | undefined): RegExp | null {
  if (!pattern) return null;
  try {
    // Laravel regex: regex:/pattern/flags  (often wrapped in /.../)
    const m = pattern.match(/^\/(.*)\/([a-z]*)$/i);
    if (m) {
      // Only lowercase i/m/s exist in all three engines (JS, RE2, PCRE);
      // anything else is ignored instead of making JS throw and skip the rule.
      const flags = [...new Set(m[2])].filter((f) => "ims".includes(f)).join("");
      return new RegExp(m[1], flags);
    }
    return new RegExp(pattern);
  } catch {
    return null;
  }
}
