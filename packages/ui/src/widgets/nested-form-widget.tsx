/** NestedForm widget (`nestedform`): a nested group of fields (not an array). */
import { useFormState, type Control } from "react-hook-form";
import { Card } from "@/components/ui/card";
import { normalizeNested } from "@/lib/nested-form";
import type { WidgetProps } from "./widget-registry";
import { NestedFieldList } from "./nested-field-list";

export function NestedFormWidget({
  name,
  schema,
  control,
  disabled,
  readonly,
  uploadUrl,
  resourceName,
  options,
  onRelationSearch,
  renderRelationManager,
}: WidgetProps) {
  const ctrl = control as Control;
  const nested = normalizeNested(schema.form);
  // Resolver errors for nested fields live under `name.<field>`; pass them down
  // explicitly or the field renders invalid with no visible message.
  const { errors } = useFormState({ control: ctrl });
  return (
    <Card className="p-3">
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <NestedFieldList
          basePath={name}
          fields={nested}
          control={ctrl}
          disabled={disabled || readonly}
          uploadUrl={uploadUrl}
          resourceName={resourceName}
          relationOptions={options}
          onRelationSearch={onRelationSearch}
          renderRelationManager={renderRelationManager}
          errors={errors}
        />
      </div>
    </Card>
  );
}
