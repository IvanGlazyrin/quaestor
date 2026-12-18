/** Label + value formatting helpers. Pure; no backend coupling. */

import { format as formatDateFns, formatDistanceToNow } from "date-fns";
import { enUS, ru } from "date-fns/locale";
import type { Locale } from "date-fns";
import { translate } from "@/lib/i18n";

/** "project_id" -> "Project", "is_active" -> "Is active". */
export function humanize(name: string): string {
  const last = name.split(".").pop() ?? name;
  return last
    .replace(/[_-]+/g, " ")
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/\s+/g, " ")
    .trim()
    .replace(/^./, (c) => c.toUpperCase())
    .replace(/\bid\b/i, "ID");
}

/** Resolve a dot-path ("project.name") against a record. */
export function getPath(record: unknown, path: string): unknown {
  if (record == null) return undefined;
  const parts = path.split(".");
  let cur: unknown = record;
  for (const p of parts) {
    if (cur == null) return undefined;
    if (typeof cur === "object") {
      cur = (cur as Record<string, unknown>)[p];
    } else {
      return undefined;
    }
  }
  return cur;
}

/** Map a UI locale prefix to a date-fns locale (Russian is the UI default). */
export function dateFnsLocale(locale?: string): Locale {
  return locale?.toLowerCase().startsWith("en") ? enUS : ru;
}

export function formatCellValue(
  value: unknown,
  type?: string,
  format?: string,
  currency?: string,
  locale?: string,
): string {
  if (value == null || value === "") return "—";
  switch (type) {
    case "boolean":
    case "switch":
      return truthy(value)
        ? translate("common.yes", undefined, undefined, locale)
        : translate("common.no", undefined, undefined, locale);
    case "date":
      return formatDate(value, false, format, locale);
    case "datetime":
      return formatDate(value, true, format, locale);
    case "time":
      if (typeof value === "string" && /^\d{1,2}:\d{2}(:\d{2})?$/.test(value)) return value;
      return formatDate(value, true, format ?? "H:i", locale);
    case "number":
      return typeof value === "number" ? value.toLocaleString(locale) : String(value);
    case "currency": {
      const n = typeof value === "number" ? value : Number(value);
      if (Number.isNaN(n)) return String(value);
      try {
        return new Intl.NumberFormat(locale, { style: "currency", currency: currency || "USD" }).format(n);
      } catch {
        return String(value);
      }
    }
    case "timetense": {
      const d = toDate(value);
      if (!d) return String(value);
      return formatDistanceToNow(d, { addSuffix: true, locale: dateFnsLocale(locale) });
    }
    case "relation":
      if (typeof value === "object") {
        const obj = value as Record<string, unknown>;
        return String(obj.name ?? obj.label ?? obj.title ?? obj.id ?? "—");
      }
      return String(value);
    default:
      if (typeof value === "object") return JSON.stringify(value);
      return String(value);
  }
}

export function truthy(value: unknown): boolean {
  if (typeof value === "string") {
    const v = value.trim().toLowerCase();
    return v === "1" || v === "true" || v === "yes" || v === "on";
  }
  return Boolean(value);
}

function formatDate(value: unknown, withTime: boolean, format?: string, locale?: string): string {
  const d = toDate(value);
  if (!d) return String(value);
  if (format) {
    try {
      return formatDateFns(d, phpDateToDateFns(format), { locale: dateFnsLocale(locale) });
    } catch {
      // fall through to locale formatting for unsupported tokens
    }
  }
  return withTime ? d.toLocaleString(locale) : d.toLocaleDateString(locale);
}

function toDate(value: unknown): Date | null {
  const d = value instanceof Date ? value : new Date(String(value));
  return Number.isNaN(d.getTime()) ? null : d;
}

/**
 * Convert the common PHP/October date-format tokens to date-fns tokens.
 * October's `format` is PHP-style (`Y-m-d H:i`, `d.m.Y`, `M j, Y`).
 */
export function phpDateToDateFns(pattern: string): string {
  const map: Record<string, string> = {
    d: "dd",
    j: "d",
    D: "EEE",
    l: "EEEE",
    N: "i",
    S: "do",
    F: "MMMM",
    M: "MMM",
    m: "MM",
    n: "M",
    Y: "yyyy",
    y: "yy",
    H: "HH",
    G: "H",
    h: "hh",
    g: "h",
    i: "mm",
    s: "ss",
    A: "a",
    U: "t",
  };
  let out = "";
  for (const ch of pattern) {
    out += map[ch] ?? ch;
  }
  return out;
}
