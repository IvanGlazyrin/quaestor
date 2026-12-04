/** Apply backend (Inertia/422) errors to a React Hook Form instance. */
import type { UseFormReturn } from "react-hook-form";

export type ServerErrors = Record<string, string | string[]>;

export function applyServerErrors(rhf: UseFormReturn<Record<string, unknown>>, errors: ServerErrors): void {
  for (const [field, message] of Object.entries(errors ?? {})) {
    const msg = Array.isArray(message) ? message[0] : message;
    rhf.setError(field, { type: "server", message: msg });
  }
}
