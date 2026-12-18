/** Apply backend (Inertia/422) errors to a React Hook Form instance. */
import type { UseFormReturn } from "react-hook-form";

export type ServerErrors = Record<string, string | string[]>;

/** A server error that no rendered field can display next to. */
export interface ServerErrorEntry {
  /** Backend error key (a field path or a general key like `message`). */
  field: string;
  message: string;
}

/** First non-empty message of a server error value. */
export function serverErrorMessage(value: string | string[] | undefined): string {
  const messages = Array.isArray(value) ? value : [value];
  return messages.find((m): m is string => typeof m === "string" && m !== "") ?? "";
}

/** A schema field as seen by the server-error router. */
export interface ServerErrorField {
  /** Field path as declared by the schema. */
  name: string;
  /** Container widget (repeater/nestedform): it renders its children's errors. */
  container?: boolean;
}

/**
 * Whether an error key addresses a field.
 *
 * Exact keys always match. Nested paths match in either direction only for a
 * container field: a repeater/nestedform renders its children (and reads their
 * nested errors), while a regular field reads exactly its own key - routing
 * `a` to field `a.b` would put the message where `extractMessage` cannot see it.
 */
export function errorBelongsToField(key: string, field: string | ServerErrorField): boolean {
  const { name, container = false } = typeof field === "string" ? { name: field } : field;
  if (key === name) return true;
  if (!container) return false;
  return key.startsWith(`${name}.`) || name.startsWith(`${key}.`);
}

/**
 * Split server errors into the ones a rendered field can display and the rest.
 * The rest must be shown as a form-level summary: otherwise they are written
 * into RHF but never rendered, and the user never learns why the save failed.
 */
export function splitServerErrors(
  errors: ServerErrors | undefined,
  fields: Iterable<string | ServerErrorField>,
): { fieldErrors: ServerErrors; summary: ServerErrorEntry[] } {
  const addresses = [...fields];
  const fieldErrors: ServerErrors = {};
  const summary: ServerErrorEntry[] = [];
  for (const [field, value] of Object.entries(errors ?? {})) {
    const message = serverErrorMessage(value);
    if (!message) continue;
    if (addresses.some((address) => errorBelongsToField(field, address))) fieldErrors[field] = value;
    else summary.push({ field, message });
  }
  return { fieldErrors, summary };
}

export function applyServerErrors(rhf: UseFormReturn<Record<string, unknown>>, errors: ServerErrors): void {
  for (const [field, message] of Object.entries(errors ?? {})) {
    const msg = serverErrorMessage(message);
    if (!msg) continue;
    // A client validation error written after the last response is fresher:
    // re-applying the stale server message on every keystroke would erase it.
    const current = rhf.getFieldState(field).error;
    if (current && current.type !== "server") continue;
    rhf.setError(field, { type: "server", message: msg });
  }
}

/**
 * Reconcile RHF with a new routing result and return the keys written now.
 *
 * Server errors are transient: a key can disappear because the backend fixed
 * it, or because its field got hidden and the message moved to the summary.
 * The RHF error written last time must then go too, or the field keeps
 * rendering a stale message. Only errors of type "server" are cleared - a
 * client validation error that landed at the same path since must survive.
 *
 * Stale keys are cleared *before* applying the new ones: paths can overlap
 * (`a` and `a.b`), and clearing a parent after setting a child would wipe it.
 */
export function syncServerErrors(
  rhf: UseFormReturn<Record<string, unknown>>,
  errors: ServerErrors,
  previous: Iterable<string> = [],
): string[] {
  const next = Object.keys(errors ?? {});
  for (const field of previous) {
    if (next.includes(field)) continue;
    if (rhf.getFieldState(field).error?.type === "server") rhf.clearErrors(field);
  }
  applyServerErrors(rhf, errors);
  return next;
}
