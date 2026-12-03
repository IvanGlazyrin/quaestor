/**
 * Minimal Laravel-style validation-rules engine.
 *
 * FieldSchema.rules is a pipe string, e.g. "required|max:64|email".
 * We parse it and validate a value, returning a human message or null.
 * The backend adapter MUST re-validate server-side; this is UX only.
 */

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
      // Laravel allows comma-separated params; keep quoted regex intact.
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
export function validateValue(value: unknown, rules: string | undefined, label = "Field"): string | null {
  const parsed = parseRules(rules);
  const nullable = parsed.some((r) => r.name === "nullable");
  const required = parsed.some((r) => r.name === "required");

  if (isEmpty(value)) {
    if (required) return `${label} обязательно.`;
    // remaining rules skipped for empty + nullable/optional
    return null;
  }
  if (nullable && value == null) return null;

  for (const rule of parsed) {
    const err = checkRule(value, rule, label);
    if (err) return err;
  }
  return null;
}

function checkRule(value: unknown, rule: ParsedRule, label: string): string | null {
  const { name, params } = rule;
  const str = value == null ? "" : String(value);
  const num = typeof value === "number" ? value : Number(str);

  switch (name) {
    case "required":
    case "nullable":
    case "sometimes":
      return null;
    case "string":
      return typeof value === "string" ? null : `${label} должно быть строкой.`;
    case "numeric":
      return !Number.isNaN(num) && str.trim() !== "" ? null : `${label} должно быть числом.`;
    case "integer":
      return Number.isInteger(num) ? null : `${label} должно быть целым числом.`;
    case "boolean":
      return isBool(value) ? null : `${label} должно быть булевым.`;
    case "array":
      return Array.isArray(value) ? null : `${label} должно быть массивом.`;
    case "email":
      return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(str) ? null : `${label} должно быть корректным email.`;
    case "url":
      return isUrl(str) ? null : `${label} должно быть корректным URL.`;
    case "date":
      return !Number.isNaN(Date.parse(str)) ? null : `${label} должно быть корректной датой.`;
    case "max": {
      const n = Number(params[0]);
      const len = measureLength(value);
      return len <= n ? null : `${label} не должно превышать ${n}.`;
    }
    case "min": {
      const n = Number(params[0]);
      const len = measureLength(value);
      return len >= n ? null : `${label} должно быть не менее ${n}.`;
    }
    case "between": {
      const a = Number(params[0]);
      const b = Number(params[1]);
      const len = measureLength(value);
      return len >= a && len <= b ? null : `${label} должно быть между ${a} и ${b}.`;
    }
    case "size": {
      const n = Number(params[0]);
      return measureLength(value) === n ? null : `${label} должно иметь размер ${n}.`;
    }
    case "in":
      return params.includes(str) ? null : `${label} содержит недопустимое значение.`;
    case "not_in":
      return !params.includes(str) ? null : `${label} содержит недопустимое значение.`;
    case "regex": {
      const re = compileRegex(params[0]);
      return re ? re.test(str) ? null : `${label} не соответствует формату.` : null;
    }
    case "not_regex": {
      const re = compileRegex(params[0]);
      return re ? !re.test(str) ? null : `${label} не соответствует формату.` : null;
    }
    default:
      // Unknown rule: don't block (backend will re-validate).
      return null;
  }
}

function measureLength(value: unknown): number {
  if (typeof value === "number") return value;
  if (Array.isArray(value)) return value.length;
  if (value == null) return 0;
  return String(value).length;
}

function isBool(value: unknown): boolean {
  if (typeof value === "boolean") return true;
  if (value === 0 || value === 1) return true;
  if (value === "0" || value === "1") return true;
  if (value === "true" || value === "false") return true;
  return false;
}

function isUrl(str: string): boolean {
  try {
    new URL(str);
    return true;
  } catch {
    return false;
  }
}

function compileRegex(pattern: string | undefined): RegExp | null {
  if (!pattern) return null;
  try {
    // Laravel regex: regex:/pattern/flags  (often wrapped in /.../)
    const m = pattern.match(/^\/(.*)\/([a-z]*)$/i);
    if (m) return new RegExp(m[1], m[2]);
    return new RegExp(pattern);
  } catch {
    return null;
  }
}
