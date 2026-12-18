/** NestedForm widget (`nestedform`): a nested group of fields (not an array). */
import { useFormState, type Control } from "react-hook-form";
import { Card } from "@/components/ui/card";
import { FieldRenderer } from "@/engines/form/field-renderer";
import { getPath } from "@/lib/format";
import { normalizeNested } from "@/lib/nested-form";
import type { WidgetProps } from "./widget-registry";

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
        {nested.map(([fieldName, fieldSchema]) => (
          <FieldRenderer
            key={fieldName}
            name={`${name}.${fieldName}`}
            schema={fieldSchema}
            control={ctrl}
            disabled={disabled || readonly}
            uploadUrl={uploadUrl}
            resourceName={resourceName}
            relationOptions={options}
            onRelationSearch={onRelationSearch}
            renderRelationManager={renderRelationManager}
            rhfError={getPath(errors as Record<string, unknown>, `${name}.${fieldName}`)}
          />
        ))}
      </div>
    </Card>
  );
}
