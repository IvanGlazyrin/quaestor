/**
 * Minimal Laravel-style validation-rules engine.
 *
 * FieldSchema.rules is a pipe string, e.g. "required|max:64|email".
 * We parse it and validate a value, returning a human message or null.
 * The backend adapter MUST re-validate server-side; this is UX only.
 *
 * Messages go through the i18n layer: callers that have a locale-bound
 * translator (the form resolver) pass it as `t`; direct callers get the
 * Russian default, exactly like the rest of the UI.
 */
import { type TFunction } from "./i18n";
export interface ParsedRule {
    name: string;
    params: string[];
}
export declare function parseRules(rules?: string): ParsedRule[];
export declare function hasRule(rules: string | undefined, name: string): boolean;
export declare function isRequired(rules: string | undefined): boolean;
/** Validate a single value against a Laravel-style rules string. */
export declare function validateValue(value: unknown, rules: string | undefined, label?: string, t?: TFunction): string | null;
