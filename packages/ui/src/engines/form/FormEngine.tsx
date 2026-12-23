/**
 * FormEngine — schema-driven form (SOLID-split).
 * State + transport: useSchemaForm. Rendering: FormFieldsGrid/FormTabs/FormSecondaryTabs/SubmitBar.
 */
import { useEffect, useMemo, useState } from "react";
import { router } from "@inertiajs/react";
import { useSchemaForm } from "./useSchemaForm";
import { filterFieldsForMode } from "./form-schema";
import { FormFieldsGrid, type FieldRenderProps } from "./FormFieldsGrid";
import { FormTabs } from "./FormTabs";
import { FormSecondaryTabs } from "./FormSecondaryTabs";
import { SubmitBar } from "./SubmitBar";
import { FormErrorSummary } from "./FormErrorSummary";
import { RelationManager } from "@/engines/relation/RelationManager";
import { useRelationActions } from "@/engines/relation/useRelationActions";
import { registerBuiltinWidgets } from "@/widgets/register-builtins";
import { getPath } from "@/lib/format";
import { useT } from "@/lib/i18n";
import type { FieldSchema, FormProps, FormFields, RelationManagerData, ResourceRecord } from "@quaestor/spec";
import { normalizeResource } from "@quaestor/spec/normalize-resource";

registerBuiltinWidgets();

export interface FormEngineProps extends Omit<FormProps, "method"> {
  method?: "post" | "put" | "patch";
  onSubmit?: (values: Record<string, unknown>) => void | Promise<void>;
  onRelationAttach?: (relation: string, id: string | number) => void | Promise<void>;
  onRelationDetach?: (relation: string, id: string | number) => void | Promise<void>;
  onRelationUpdatePivot?: (
    relation: string,
    id: string | number,
    pivot: Record<string, unknown>,
  ) => void | Promise<void>;
  onRelationCreate?: (relation: string, values: ResourceRecord) => void | Promise<void>;
  onRelationDelete?: (relation: string, id: string | number) => void | Promise<void>;
  secondarySidebar?: React.ReactNode;
  submitLabel?: string;
  cancelUrl?: string;
  className?: string;
}

// re-export for back-compat
export { flattenFields } from "./form-schema";

export function FormEngine(props: FormEngineProps) {
  const {
    resource,
    record,
    mode,
    errors: serverErrors,
    relationOptions,
    relationManagers,
    submitUrl,
    method = mode === "edit" ? "put" : "post",
    onSubmit,
    onRelationAttach,
    onRelationDetach,
    onRelationUpdatePivot,
    onRelationCreate,
    onRelationDelete,
    secondarySidebar,
    submitLabel,
    cancelUrl,
    className,
    baseUrl,
  } = props;

  const form = useMemo(() => normalizeResource(resource).form, [resource]);
  const adminBase = (props.adminUrl ?? "").replace(/\/$/, "");
  // baseUrl points at the resource (/admin/todos), not the admin root.
  const uploadEndpoint = props.uploadUrl ?? (adminBase ? `${adminBase}/upload` : "/admin/upload");
  const [relations, setRelations] = useState<Record<string, RelationManagerData>>(() => relationManagers ?? {});
  // Compare by value: Inertia partial reloads send fresh props objects with unchanged data.
  const relationsKey = JSON.stringify(relationManagers ?? {});
  useEffect(() => {
    setRelations(relationManagers ?? {});
    // Keyed on relationsKey: identical Inertia partial reloads must not reset local relation edits.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [relationsKey]);
  const recordId = record ? String(record.id ?? "") : "";
  const relationEnabled = mode === "edit" && recordId !== "";

  const { rhf, control, processing, handleSubmit, summaryErrors } = useSchemaForm({
    form,
    record,
    serverErrors,
    method,
    submitUrl,
    mode,
    onSubmit,
  });

  // Tabs need to know a submit happened even when the failing tab is unmounted.
  const [submitCount, setSubmitCount] = useState(0);
  const onSubmitAttempt = (e: React.FormEvent<HTMLFormElement>) => {
    setSubmitCount((count) => count + 1);
    return handleSubmit(e);
  };

  const renderRelationManager = (name: string, schema: FieldSchema) => {
    if (!schema.relationManager) return null;
    // normalizeResource fills an absent relation with "" — fall back on the field name.
    const relKey = schema.relation || name;
    const rmData = relations[name] ?? relations[relKey] ?? relationManagers?.[name] ?? relationManagers?.[relKey];
    const attached =
      rmData?.attached ??
      (Array.isArray(record?.[relKey])
        ? (record[relKey] as ResourceRecord[])
        : Array.isArray(record?.[name])
          ? (record[name] as ResourceRecord[])
          : []);
    const available = rmData?.available ?? relationOptions?.[name] ?? relationOptions?.[relKey] ?? [];
    return (
      <RelationManagerField
        key={name}
        schema={schema}
        baseUrl={baseUrl}
        recordId={recordId}
        enabled={relationEnabled}
        relation={relKey}
        data={{ attached, available }}
        onData={(d) => setRelations((s) => ({ ...s, [name]: d }))}
        externalOnAttach={onRelationAttach ? (id) => onRelationAttach(relKey, id) : undefined}
        externalOnDetach={onRelationDetach ? (id) => onRelationDetach(relKey, id) : undefined}
        externalOnUpdatePivot={
          onRelationUpdatePivot ? (id, pivot) => onRelationUpdatePivot(relKey, id, pivot) : undefined
        }
        externalOnCreate={onRelationCreate ? (vals) => onRelationCreate(relKey, vals) : undefined}
        externalOnDelete={onRelationDelete ? (id) => onRelationDelete(relKey, id) : undefined}
      />
    );
  };

  const isPreview = mode === "preview";
  const fieldProps = (name: string): FieldRenderProps => ({
    control,
    disabled: processing || isPreview,
    uploadUrl: uploadEndpoint,
    resourceName: resource.resource,
    relationOptions: relationOptions?.[name],
    renderRelationManager,
    rhfError: getPath(rhf.formState.errors as Record<string, unknown>, name),
  });

  const mainFields = filterFieldsForMode(form?.fields ?? {}, mode);
  const tabs = mapTabMap(form?.tabs ?? {}, mode);
  const secondaryTabs = mapTabMap(form?.secondaryTabs ?? {}, mode);
  const hasSecondary = Object.keys(secondaryTabs).length > 0;

  return (
    <form onSubmit={onSubmitAttempt} className={className} noValidate>
      <FormErrorSummary errors={summaryErrors} />
      <div className={hasSecondary ? "grid grid-cols-1 gap-6 lg:grid-cols-3" : "grid grid-cols-1 gap-6"}>
        <div className="space-y-6 lg:col-span-2">
          {Object.keys(mainFields).length > 0 && <FormFieldsGrid fields={mainFields} fieldProps={fieldProps} />}
          <FormTabs tabs={tabs} fieldProps={fieldProps} submitCount={submitCount} />
        </div>

        {hasSecondary && (
          <aside className="space-y-4">
            <FormSecondaryTabs tabs={secondaryTabs} fieldProps={fieldProps} submitCount={submitCount} />
            {secondarySidebar}
          </aside>
        )}

        {!isPreview && (
          // Last in the DOM so mobile stacking reaches the submit action after
          // the secondary tabs; on lg it returns below the main column.
          <div
            className={
              (hasSecondary ? "lg:col-span-2 lg:col-start-1 lg:row-start-2 " : "") +
              "mt-2 flex items-center border-t pt-5"
            }
          >
            <SubmitBar
              processing={processing}
              mode={mode}
              submitLabel={submitLabel}
              cancelUrl={cancelUrl}
              baseUrl={baseUrl}
              // Inertia visit instead of a full reload: the dirty guard intercepts it.
              onCancel={cancelUrl ? () => router.visit(cancelUrl) : undefined}
            />
          </div>
        )}
      </div>
    </form>
  );
}

interface RelationManagerFieldProps {
  schema: FieldSchema;
  relation: string;
  baseUrl: string;
  recordId: string;
  enabled: boolean;
  data: RelationManagerData;
  onData: (data: RelationManagerData) => void;
  /** Legacy explicit callbacks take precedence over the HTTP transport. */
  externalOnAttach?: (id: string | number) => void | Promise<void>;
  externalOnDetach?: (id: string | number) => void | Promise<void>;
  externalOnUpdatePivot?: (id: string | number, pivot: Record<string, unknown>) => void | Promise<void>;
  externalOnCreate?: (values: ResourceRecord) => void | Promise<void>;
  externalOnDelete?: (id: string | number) => void | Promise<void>;
}

function RelationManagerField({
  schema,
  relation,
  baseUrl,
  recordId,
  enabled,
  data,
  onData,
  externalOnAttach,
  externalOnDetach,
  externalOnUpdatePivot,
  externalOnCreate,
  externalOnDelete,
}: RelationManagerFieldProps) {
  // Hook must be called unconditionally; `enabled` only gates the returned callbacks.
  const actions = useRelationActions({ baseUrl, recordId, relation, enabled, onData });
  const t = useT();
  if (!schema.relationManager) return null;
  // Without any transport the manager would render buttons that silently do
  // nothing (create/preview modes): don't render it at all.
  const onAttach = externalOnAttach ?? actions.onAttach;
  const onDetach = externalOnDetach ?? actions.onDetach;
  const onUpdatePivot = externalOnUpdatePivot ?? actions.onUpdatePivot;
  const onCreate = externalOnCreate ?? actions.onCreate;
  const onDelete = externalOnDelete ?? actions.onDelete;
  if (!onAttach && !onDetach && !onUpdatePivot && !onCreate && !onDelete) return null;
  return (
    <RelationManager
      schema={schema.relationManager}
      relation={relation}
      attached={data.attached ?? []}
      available={data.available ?? []}
      onAttach={onAttach}
      onDetach={onDetach}
      onUpdatePivot={onUpdatePivot}
      onCreate={onCreate}
      onDelete={onDelete}
      onLoad={actions.onLoad}
      triggerLabel={t("relation.manageLabel")}
    />
  );
}

function mapTabMap(tabs: Record<string, FormFields>, mode: FormProps["mode"]): Record<string, FormFields> {
  return Object.fromEntries(Object.entries(tabs).map(([tab, fields]) => [tab, filterFieldsForMode(fields, mode)]));
}
