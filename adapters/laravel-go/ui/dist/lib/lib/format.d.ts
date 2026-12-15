/** Label + value formatting helpers. Pure; no backend coupling. */
import type { Locale } from "date-fns";
/** "project_id" -> "Project", "is_active" -> "Is active". */
export declare function humanize(name: string): string;
/** Resolve a dot-path ("project.name") against a record. */
export declare function getPath(record: unknown, path: string): unknown;
/** Map a UI locale prefix to a date-fns locale (Russian is the UI default). */
export declare function dateFnsLocale(locale?: string): Locale;
export declare function formatCellValue(value: unknown, type?: string, format?: string, currency?: string, locale?: string): string;
export declare function truthy(value: unknown): boolean;
/**
 * Convert the common PHP/October date-format tokens to date-fns tokens.
 * October's `format` is PHP-style (`Y-m-d H:i`, `d.m.Y`, `M j, Y`).
 */
export declare function phpDateToDateFns(pattern: string): string;
