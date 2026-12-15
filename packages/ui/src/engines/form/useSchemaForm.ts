/**
 * useSchemaForm — combines React Hook Form (field state + validation) with
 * Inertia `useForm` (transport + processing + server errors) for a schema.
 * Single server-error source. (KISS/D-SOLID; isolated transport.)
 */
import { useEffect, useMemo, useRef } from "react";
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

  // Inertia re-sends page props as fresh objects on every visit (including a
  // 422 validation redirect), so `defaults` changes identity even when its
  // content is unchanged. Reset only when the semantic content really changes,
  // otherwise everything the user typed would be wiped.
  const defaultsKey = useMemo(() => stableStringify(defaults), [defaults]);
  const appliedDefaultsKey = useRef(defaultsKey);
  useEffect(() => {
    if (appliedDefaultsKey.current === defaultsKey) return;
    appliedDefaultsKey.current = defaultsKey;
    rhf.reset(defaults);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [defaultsKey]);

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

/** JSON with object keys sorted, so equal values always serialize equally. */
function stableStringify(value: unknown): string {
  return JSON.stringify(sortKeys(value));
}

function sortKeys(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(sortKeys);
  if (value !== null && typeof value === "object") {
    const source = value as Record<string, unknown>;
    return Object.keys(source)
      .sort()
      .reduce<Record<string, unknown>>((acc, key) => {
        acc[key] = sortKeys(source[key]);
        return acc;
      }, {});
  }
  return value;
}
