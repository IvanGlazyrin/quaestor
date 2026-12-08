/**
 * FormEngine — schema-driven form (SOLID-split).
 * State + transport: useSchemaForm. Rendering: FormFieldsGrid/FormTabs/FormSecondaryTabs/SubmitBar.
 */
import { useMemo } from "react";
import { useSchemaForm } from "./useSchemaForm";
import { filterFieldsForMode } from "./form-schema";
import { FormFieldsGrid, type FieldRenderProps } from "./FormFieldsGrid";
import { FormTabs } from "./FormTabs";
import { FormSecondaryTabs } from "./FormSecondaryTabs";
import { SubmitBar } from "./SubmitBar";
import { RelationManager } from "@/engines/relation/RelationManager";
import { registerBuiltinWidgets } from "@/widgets/register-builtins";
import { getPath } from "@/lib/format";
import type { FieldSchema, FormProps, FormFields, ResourceRecord } from "@quaestor/spec";
import { normalizeResource } from "@quaestor/spec/normalize-resource";

registerBuiltinWidgets();

export interface FormEngineProps extends Omit<FormProps, "method"> {
  method?: "post" | "put" | "patch";
  onSubmit?: (values: Record<string, unknown>) => void | Promise<void>;
  onRelationAttach?: (relation: string, id: string | number) => void | Promise<void>;
  onRelationDetach?: (relation: string, id: string | number) => void | Promise<void>;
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
    resource, record, mode, errors: serverErrors, relationOptions, relationManagers, submitUrl,
    method = mode === "edit" ? "put" : "post", onSubmit,
    onRelationAttach, onRelationDetach, onRelationCreate, onRelationDelete,
    secondarySidebar, submitLabel, cancelUrl, className, baseUrl,
  } = props;

  const form = useMemo(() => normalizeResource(resource).form, [resource]);

  const { rhf, control, processing, handleSubmit } = useSchemaForm({
    form, record, serverErrors, method, submitUrl, mode, onSubmit,
  });

  const renderRelationManager = (name: string, schema: FieldSchema) => {
    if (!schema.relationManager) return null;
    const relKey = schema.relation ?? name;
    const rmData = relationManagers?.[name] ?? relationManagers?.[relKey];
    const attached = rmData?.attached ?? (Array.isArray(record?.[relKey]) ? (record[relKey] as ResourceRecord[]) : Array.isArray(record?.[name]) ? (record[name] as ResourceRecord[]) : []);
    const available = rmData?.available ?? relationOptions?.[name] ?? relationOptions?.[relKey] ?? [];
    return (
      <RelationManager
        schema={schema.relationManager}
        relation={relKey}
        attached={attached}
        available={available}
        onAttach={onRelationAttach ? (id) => onRelationAttach(relKey, id) : undefined}
        onDetach={onRelationDetach ? (id) => onRelationDetach(relKey, id) : undefined}
        onCreate={onRelationCreate ? (vals) => onRelationCreate(relKey, vals) : undefined}
        onDelete={onRelationDelete ? (id) => onRelationDelete(relKey, id) : undefined}
        triggerLabel="Управлять связями"
      />
    );
  };

  const isPreview = mode === "preview";
  const fieldProps = (name: string): FieldRenderProps => ({
    control,
    disabled: processing || isPreview,
    uploadUrl: "/admin/upload",
    relationOptions: relationOptions?.[name],
    renderRelationManager,
    rhfError: getPath(rhf.formState.errors as Record<string, unknown>, name),
  });

  const mainFields = filterFieldsForMode(form?.fields ?? {}, mode);
  const tabs = mapTabMap(form?.tabs ?? {}, mode);
  const secondaryTabs = mapTabMap(form?.secondaryTabs ?? {}, mode);
  const hasSecondary = Object.keys(secondaryTabs).length > 0;

  return (
    <form onSubmit={handleSubmit} className={className} noValidate>
      <div className={hasSecondary ? "grid grid-cols-1 gap-6 lg:grid-cols-3" : "grid grid-cols-1 gap-6"}>
        <div className="space-y-6 lg:col-span-2">
          {Object.keys(mainFields).length > 0 && <FormFieldsGrid fields={mainFields} fieldProps={fieldProps} />}
          <FormTabs tabs={tabs} fieldProps={fieldProps} />
          {!isPreview && <SubmitBar processing={processing} mode={mode} submitLabel={submitLabel} cancelUrl={cancelUrl} baseUrl={baseUrl} />}
        </div>

        {hasSecondary && (
          <aside className="space-y-4">
            <FormSecondaryTabs tabs={secondaryTabs} fieldProps={fieldProps} />
            {secondarySidebar}
          </aside>
        )}
      </div>
    </form>
  );
}

function mapTabMap(tabs: Record<string, FormFields>, mode: FormProps["mode"]): Record<string, FormFields> {
  return Object.fromEntries(Object.entries(tabs).map(([tab, fields]) => [tab, filterFieldsForMode(fields, mode)]));
}
