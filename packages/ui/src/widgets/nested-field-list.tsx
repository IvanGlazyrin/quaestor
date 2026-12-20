/**
 * NestedFieldList - the fields of one repeater row or nested form group.
 * Shared by RepeaterWidget and NestedFormWidget so both wire FieldRenderer
 * (row-scoped error lookup, upload/relation props, disabled state) the same way.
 */
import type { Control } from "react-hook-form";
import type { FieldSchema, SelectOption } from "@quaestor/spec";
import { FieldRenderer } from "@/engines/form/field-renderer";
import { getPath } from "@/lib/format";

export interface NestedFieldListProps {
  /** Path prefix of the group, e.g. `items.0` or `address`. */
  basePath: string;
  fields: Array<[string, FieldSchema]>;
  control: Control;
  disabled?: boolean;
  uploadUrl?: string;
  resourceName?: string;
  relationOptions?: SelectOption[];
  onRelationSearch?: (query: string) => Promise<SelectOption[]>;
  renderRelationManager?: (name: string, schema: FieldSchema) => React.ReactNode;
  /** RHF errors tree: each field reads its own entry under basePath. */
  errors?: unknown;
}

export function NestedFieldList({
  basePath,
  fields,
  control,
  disabled,
  uploadUrl,
  resourceName,
  relationOptions,
  onRelationSearch,
  renderRelationManager,
  errors,
}: NestedFieldListProps) {
  return (
    <>
      {fields.map(([fieldName, fieldSchema]) => (
        <FieldRenderer
          key={fieldName}
          name={`${basePath}.${fieldName}`}
          schema={fieldSchema}
          control={control}
          disabled={disabled}
          uploadUrl={uploadUrl}
          resourceName={resourceName}
          relationOptions={relationOptions}
          onRelationSearch={onRelationSearch}
          renderRelationManager={renderRelationManager}
          rhfError={getPath(errors as Record<string, unknown>, `${basePath}.${fieldName}`)}
        />
      ))}
    </>
  );
}
