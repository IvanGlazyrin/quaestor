import { type Control, type UseFormReturn } from "react-hook-form";
import type { FormProps, FormSchema } from "@quaestor/spec";
import { type ServerErrorEntry, type ServerErrors } from "./apply-server-errors";
export type FormMethod = "post" | "put" | "patch";
export interface UseSchemaFormArgs {
    form?: FormSchema;
    record?: Record<string, unknown> | null;
    serverErrors?: ServerErrors;
    method: FormMethod;
    submitUrl: string;
    /** Form mode; drives which fields render/validate (`@create`/`@update`). */
    mode?: FormProps["mode"];
    onSubmit?: (values: Record<string, unknown>) => void | Promise<void>;
}
export interface SchemaForm {
    rhf: UseFormReturn<Record<string, unknown>>;
    control: Control<Record<string, unknown>>;
    processing: boolean;
    handleSubmit: (e?: React.BaseSyntheticEvent) => Promise<void>;
    /** Server errors no rendered field can display; show them as a form summary. */
    summaryErrors: ServerErrorEntry[];
}
export declare function useSchemaForm(args: UseSchemaFormArgs): SchemaForm;
