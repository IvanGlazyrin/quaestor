/**
 * useSchemaForm — combines React Hook Form (field state + validation) with
 * Inertia `useForm` (transport + processing + server errors) for a schema.
 * Single server-error source. (KISS/D-SOLID; isolated transport.)
 */
import { useEffect, useMemo } from "react";
import { useForm, type Control, type UseFormReturn } from "react-hook-form";
import { useForm as useInertiaForm } from "@inertiajs/react";
import type { FormProps, FormSchema } from "@quaestor/spec";
import { buildDefaults, makeResolver } from "./form-schema";
import { applyServerErrors, type ServerErrors } from "./apply-server-errors";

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
}

export function useSchemaForm(args: UseSchemaFormArgs): SchemaForm {
  const { form, record, serverErrors, method, submitUrl, mode = "create", onSubmit } = args;

  const defaults = useMemo(() => buildDefaults(form, record), [form, record]);

  const rhf = useForm<Record<string, unknown>>({
    defaultValues: defaults,
    resolver: makeResolver(form, mode),
    mode: "onSubmit",
  });

  const inertia = useInertiaForm(defaults as never);

  useEffect(() => {
    rhf.reset(defaults);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [defaults]);

  // single source of truth: server `errors` prop + Inertia transport errors
  const mergedServerErrors = useMemo(
    () => ({ ...(serverErrors ?? {}), ...((inertia.errors ?? {}) as ServerErrors) }),
    [serverErrors, inertia.errors],
  );
  useEffect(() => {
    applyServerErrors(rhf, mergedServerErrors);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mergedServerErrors]);

  const handleValid = async (values: Record<string, unknown>) => {
    if (onSubmit) {
      await onSubmit(values);
      return;
    }
    inertia.clearErrors();
    inertia.setData(values as never);
    const opts = { preserveScroll: true };
    if (method === "put") inertia.put(submitUrl, opts);
    else if (method === "patch") inertia.patch(submitUrl, opts);
    else inertia.post(submitUrl, opts);
  };

  return {
    rhf,
    control: rhf.control,
    processing: inertia.processing,
    handleSubmit: rhf.handleSubmit(handleValid),
  };
}
