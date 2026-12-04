/**
 * FormEngine — schema-driven form (SOLID-split).
 * State + transport: useSchemaForm. Rendering: FormFieldsGrid/FormTabs/FormSecondaryTabs/SubmitBar.
 */
import { useSchemaForm } from "./useSchemaForm";
import { FormFieldsGrid, type FieldRenderProps } from "./FormFieldsGrid";
import { FormTabs } from "./FormTabs";
import { FormSecondaryTabs } from "./FormSecondaryTabs";
import { SubmitBar } from "./SubmitBar";
import { RelationManager } from "@/engines/relation/RelationManager";
import { registerBuiltinWidgets } from "@/widgets/register-builtins";
import { getPath } from "@/lib/format";
import type { FieldSchema, FormProps } from "@quaestor/spec";

registerBuiltinWidgets();

export interface FormEngineProps extends Omit<FormProps, "method"> {
  method?: "post" | "put" | "patch";
  onSubmit?: (values: Record<string, unknown>) => void | Promise<void>;
  secondarySidebar?: React.ReactNode;
  submitLabel?: string;
  cancelUrl?: string;
  className?: string;
}

// re-export for back-compat
export { flattenFields } from "./form-schema";

export function FormEngine(props: FormEngineProps) {
  const {
    resource, record, mode, errors: serverErrors, relationOptions, submitUrl,
    method = mode === "edit" ? "put" : "post", onSubmit, secondarySidebar,
    submitLabel, cancelUrl, className, baseUrl,
  } = props;

  const form = resource.form;

  const { rhf, control, processing, handleSubmit } = useSchemaForm({
    form, record, serverErrors, method, submitUrl, onSubmit,
  });

  const renderRelationManager = (name: string, schema: FieldSchema) => {
    if (!schema.relationManager) return null;
    return (
      <RelationManager
        schema={schema.relationManager}
        relation={schema.relation ?? name}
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

  const mainFields = form?.fields ?? {};
  const tabs = form?.tabs ?? {};
  const secondaryTabs = form?.secondaryTabs ?? {};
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
