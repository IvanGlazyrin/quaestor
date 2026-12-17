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
export declare function serverErrorMessage(value: string | string[] | undefined): string;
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
export declare function errorBelongsToField(key: string, field: string | ServerErrorField): boolean;
/**
 * Split server errors into the ones a rendered field can display and the rest.
 * The rest must be shown as a form-level summary: otherwise they are written
 * into RHF but never rendered, and the user never learns why the save failed.
 */
export declare function splitServerErrors(errors: ServerErrors | undefined, fields: Iterable<string | ServerErrorField>): {
    fieldErrors: ServerErrors;
    summary: ServerErrorEntry[];
};
export declare function applyServerErrors(rhf: UseFormReturn<Record<string, unknown>>, errors: ServerErrors): void;
