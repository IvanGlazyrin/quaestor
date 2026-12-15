/** Apply backend (Inertia/422) errors to a React Hook Form instance. */
import type { UseFormReturn } from "react-hook-form";
export type ServerErrors = Record<string, string | string[]>;
export declare function applyServerErrors(rhf: UseFormReturn<Record<string, unknown>>, errors: ServerErrors): void;
