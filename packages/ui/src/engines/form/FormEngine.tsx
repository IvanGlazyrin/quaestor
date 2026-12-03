/**
 * FormEngine — schema-driven form.
 * React Hook Form for field state + client validation (Laravel-rules subset),
 * Inertia `useForm` for transport + server-error surfacing + processing state.
 * Grid (span left|right|full), tabs, secondaryTabs, conditional fields, RelationManager.
 */
import { useMemo, useEffect } from "react";
import { useForm, type Resolver, type FieldErrors } from "react-hook-form";
import { useForm as useInertiaForm } from "@inertiajs/react";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { FieldRenderer } from "./field-renderer";
import { RelationManager } from "@/engines/relation/RelationManager";
import { registerBuiltinWidgets } from "@/widgets/register-builtins";
import { validateValue } from "@/lib/rules";
import { getPath, humanize } from "@/lib/format";
import { getterFrom } from "@/lib/conditional";
import type { FieldSchema, FormFields, FormProps, FormSchema } from "@quaestor/spec";

registerBuiltinWidgets();

export interface FormEngineProps extends Omit<FormProps, "method"> {
  method?: "post" | "put" | "patch";
  /** Custom submit; when provided, Inertia transport is skipped. */
  onSubmit?: (values: Record<string, unknown>) => void | Promise<void>;
  /** Extra content rendered in secondary sidebar. */
  secondarySidebar?: React.ReactNode;
  submitLabel?: string;
  cancelUrl?: string;
  className?: string;
}

/** Flatten every field across fields + tabs + secondaryTabs. */
export function flattenFields(form?: FormSchema): Array<[string, FieldSchema]> {
  if (!form) return [];
  const out: Array<[string, FieldSchema]> = [];
  for (const [name, schema] of Object.entries(form.fields ?? {})) out.push([name, schema]);
  for (const fields of Object.values(form.tabs ?? {})) {
    for (const [name, schema] of Object.entries(fields)) out.push([name, schema]);
  }
  for (const fields of Object.values(form.secondaryTabs ?? {})) {
    for (const [name, schema] of Object.entries(fields)) out.push([name, schema]);
  }
  return out;
}

function buildDefaults(form: FormSchema | undefined, record?: Record<string, unknown> | null): Record<string, unknown> {
  const defaults: Record<string, unknown> = {};
  for (const [name, schema] of flattenFields(form)) {
    const fromRecord = record ? getPath(record, name) : undefined;
    if (fromRecord !== undefined) defaults[name] = fromRecord;
    else if (schema.default !== undefined) defaults[name] = schema.default;
    else if (schema.type === "repeater") defaults[name] = [];
    else if (schema.type === "switch" || schema.type === "checkbox") defaults[name] = false;
    else defaults[name] = "";
  }
  return defaults;
}

/** RHF resolver applying Laravel-style rules from schema. */
function makeResolver(form: FormSchema | undefined): Resolver {
  const fields = flattenFields(form);
  return async (values) => {
    const errors: FieldErrors = {};
    for (const [name, schema] of fields) {
      // only validate rendered (visible) fields
      if (schema.hidden) continue;
      const value = getPath(values as Record<string, unknown>, name);
      const label = schema.label ?? humanize(name);
      const msg = validateValue(value, schema.rules, label);
      if (msg) {
        setNested(errors as Record<string, unknown>, name, { type: "validate", message: msg });
      }
    }
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    return { values, errors } as any;
  };
}

function setNested(obj: Record<string, unknown>, path: string, val: unknown): void {
  const parts = path.split(".");
  let cur = obj;
  for (let i = 0; i < parts.length - 1; i++) {
    const k = parts[i];
    if (typeof cur[k] !== "object" || cur[k] == null) cur[k] = /^\d+$/.test(parts[i + 1]) ? [] : {};
    cur = cur[k] as Record<string, unknown>;
  }
  cur[parts[parts.length - 1]] = val;
}

export function FormEngine(props: FormEngineProps) {
  const {
    resource,
    record,
    mode,
    errors: serverErrors,
    relationOptions,
    submitUrl,
    method = mode === "edit" ? "put" : "post",
    onSubmit,
    secondarySidebar,
    submitLabel,
    cancelUrl,
    className,
    baseUrl,
  } = props;

  const form = resource.form;
  const defaults = useMemo(() => buildDefaults(form, record), [form, record]);

  const rhf = useForm<Record<string, unknown>>({
    defaultValues: defaults,
    resolver: makeResolver(form),
    mode: "onSubmit",
  });

  const inertia = useInertiaForm(defaults as never);

  // Reset when record arrives / changes.
  useEffect(() => {
    rhf.reset(defaults);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [defaults]);

  // Single source of truth: merge server `errors` prop + Inertia transport errors.
  const mergedServerErrors = useMemo(
    () => ({ ...(serverErrors ?? {}), ...((inertia.errors ?? {}) as Record<string, string | string[]>) }),
    [serverErrors, inertia.errors],
  );
  useEffect(() => {
    applyServerErrors(rhf, mergedServerErrors);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mergedServerErrors]);

  const control = rhf.control;
  const uploadUrl = "/admin/upload";

  const handleValid = async (values: Record<string, unknown>) => {
    if (onSubmit) {
      await onSubmit(values);
      return;
    }
    // Inertia transport
    inertia.clearErrors();
    inertia.setData(values as never);
    // server errors surface once via mergedServerErrors effect (no duplicate onError).
    const opts = { preserveScroll: true };
    if (method === "put") inertia.put(submitUrl, opts);
    else if (method === "patch") inertia.patch(submitUrl, opts);
    else inertia.post(submitUrl, opts);
  };

  const processing = inertia.processing;

  const renderRelationManager = (name: string, schema: FieldSchema) => {
    if (!schema.relationManager) return null;
    return (
      <RelationManager
        schema={schema.relationManager}
        relation={schema.relation ?? name}
        triggerLabel={schema.relationManager ? "Управлять связями" : undefined}
      />
    );
  };

  const mainFields = form?.fields ?? {};
  const tabs = form?.tabs ?? {};
  const secondaryTabs = form?.secondaryTabs ?? {};
  const hasSecondary = Object.keys(secondaryTabs).length > 0;

  const fieldProps = (name: string) => ({
    control,
    disabled: processing,
    uploadUrl,
    relationOptions: relationOptions?.[name],
    renderRelationManager,
    rhfError: getPath(rhf.formState.errors as Record<string, unknown>, name),
  });

  return (
    <form onSubmit={rhf.handleSubmit(handleValid)} className={className} noValidate>
      <div className={hasSecondary ? "grid grid-cols-1 gap-6 lg:grid-cols-3" : "grid grid-cols-1 gap-6"}>
        <div className="space-y-6 lg:col-span-2">
          {/* main (untyped) fields */}
          {Object.keys(mainFields).length > 0 && (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              {Object.entries(mainFields).map(([name, schema]) => (
                <FieldRenderer key={name} name={name} schema={schema} {...fieldProps(name)} />
              ))}
            </div>
          )}

          {/* tabs */}
          {Object.keys(tabs).length > 0 && (
            <Tabs defaultValue={firstKey(tabs)}>
              <TabsList>
                {Object.keys(tabs).map((t) => (
                  <TabsTrigger key={t} value={t}>
                    {t}
                  </TabsTrigger>
                ))}
              </TabsList>
              {Object.entries(tabs).map(([title, fields]) => (
                <TabsContent key={title} value={title} className="mt-4">
                  <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                    {Object.entries(fields as FormFields).map(([name, schema]) => (
                      <FieldRenderer key={name} name={name} schema={schema} {...fieldProps(name)} />
                    ))}
                  </div>
                </TabsContent>
              ))}
            </Tabs>
          )}

          <div className="flex items-center gap-2">
            <Button type="submit" disabled={processing}>
              {processing ? "Сохранение…" : submitLabel ?? (mode === "edit" ? "Сохранить" : "Создать")}
            </Button>
            {cancelUrl && (
              <Button type="button" variant="outline" onClick={() => (window.location.href = cancelUrl ?? baseUrl ?? "/")}>
                Отмена
              </Button>
            )}
          </div>
        </div>

        {/* secondary sidebar tabs */}
        {hasSecondary && (
          <aside className="space-y-4">
            <Tabs defaultValue={firstKey(secondaryTabs)}>
              <TabsList>
                {Object.keys(secondaryTabs).map((t) => (
                  <TabsTrigger key={t} value={t}>
                    {t}
                  </TabsTrigger>
                ))}
              </TabsList>
              {Object.entries(secondaryTabs).map(([title, fields]) => (
                <TabsContent key={title} value={title} className="mt-4">
                  <Card>
                    <CardHeader className="py-3">
                      <CardTitle className="text-sm">{title}</CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-4">
                      {Object.entries(fields as FormFields).map(([name, schema]) => (
                        <FieldRenderer key={name} name={name} schema={schema} {...fieldProps(name)} />
                      ))}
                    </CardContent>
                  </Card>
                </TabsContent>
              ))}
            </Tabs>
            {secondarySidebar}
          </aside>
        )}
      </div>
    </form>
  );
}

function firstKey(obj: Record<string, unknown>): string {
  return Object.keys(obj)[0] ?? "";
}

function applyServerErrors(rhf: ReturnType<typeof useForm<Record<string, unknown>>>, errors: Record<string, string | string[]>): void {
  for (const [field, message] of Object.entries(errors ?? {})) {
    const msg = Array.isArray(message) ? message[0] : message;
    rhf.setError(field, { type: "server", message: msg });
  }
}
