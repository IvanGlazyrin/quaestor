/**
 * useSchemaForm — combines React Hook Form (field state + validation) with
 * Inertia `useForm` (transport + processing + server errors) for a schema.
 * Single server-error source. (KISS/D-SOLID; isolated transport.)
 */
import { useEffect, useMemo, useRef } from "react";
import { useForm, useWatch, type Control, type UseFormReturn } from "react-hook-form";
import { useForm as useInertiaForm } from "@inertiajs/react";
import type { FormProps, FormSchema } from "@quaestor/spec";
import {
  buildDefaults,
  fieldDependencyPaths,
  fieldVisibleForMode,
  flattenFields,
  isContainerField,
  makeResolver,
} from "./form-schema";
import { splitServerErrors, syncServerErrors, type ServerErrorEntry, type ServerErrors } from "./apply-server-errors";
import { useDirtyGuard } from "./useDirtyGuard";
import { getterFrom, isFieldVisible } from "@/lib/conditional";
import { useT } from "@/lib/i18n";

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

export function useSchemaForm(args: UseSchemaFormArgs): SchemaForm {
  const { form, record, serverErrors, method, submitUrl, mode = "create", onSubmit } = args;
  const t = useT();

  const defaults = useMemo(() => buildDefaults(form, record), [form, record]);

  const rhf = useForm<Record<string, unknown>>({
    defaultValues: defaults,
    resolver: makeResolver(form, mode, t),
    mode: "onSubmit",
  });

  const inertia = useInertiaForm(defaults as never);
  // Prompt before leaving with unsaved changes; the form's own submit bypasses it.
  const guard = useDirtyGuard(rhf.formState.isDirty);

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
  // A 422 key that matches no rendered field (e.g. `message`) would be lost:
  // keep it out of RHF and surface it in the form summary instead.
  // Visibility is dynamic: dependsOn/trigger may hide a field after mount, and
  // then nothing renders its RHF error either - so evaluate it with the values.
  // Watch only the paths some field's dependsOn/trigger reads: a whole-form
  // useWatch re-rendered FormEngine (and every FieldRenderer) on each keystroke.
  const dependencyPaths = useMemo(() => {
    const paths = new Set<string>();
    for (const [name, schema] of flattenFields(form)) {
      for (const path of fieldDependencyPaths(name, schema)) paths.add(path);
    }
    return [...paths];
  }, [form]);
  const watched = useWatch({ control: rhf.control, name: dependencyPaths }) as unknown[] | undefined;
  const watchedValues = useMemo(() => {
    const values: Record<string, unknown> = {};
    dependencyPaths.forEach((path, index) => {
      values[path] = watched?.[index];
    });
    return values;
  }, [dependencyPaths, watched]);
  const renderedFields = useMemo(
    () =>
      flattenFields(form)
        .filter(([, schema]) => fieldVisibleForMode(schema, mode))
        .filter(([, schema]) => isFieldVisible(schema, getterFrom(watchedValues)))
        .map(([name, schema]) => ({ name, container: isContainerField(schema) })),
    [form, mode, watchedValues],
  );
  const { fieldErrors, summary: summaryErrors } = useMemo(
    () => splitServerErrors(mergedServerErrors, renderedFields),
    [mergedServerErrors, renderedFields],
  );
  // R19: keep RHF in sync with routing - keys that disappeared (fixed on the
  // server, or moved to the summary because their field got hidden) must not
  // keep showing a stale message next to a field. Client errors are preserved.
  const appliedServerFields = useRef<string[]>([]);
  useEffect(() => {
    appliedServerFields.current = syncServerErrors(rhf, fieldErrors, appliedServerFields.current);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fieldErrors]);

  const handleValid = async (values: Record<string, unknown>) => {
    if (onSubmit) {
      await onSubmit(values);
      // Saved: the form must not keep guarding navigation away from the page.
      rhf.reset(values);
      return;
    }
    guard.bypassNext();
    inertia.clearErrors();
    inertia.setData(values as never);
    const opts = { preserveScroll: true, onSuccess: () => rhf.reset(values) };
    if (method === "put") inertia.put(submitUrl, opts);
    else if (method === "patch") inertia.patch(submitUrl, opts);
    else inertia.post(submitUrl, opts);
  };

  return {
    rhf,
    control: rhf.control,
    processing: inertia.processing,
    handleSubmit: rhf.handleSubmit(handleValid),
    summaryErrors,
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
