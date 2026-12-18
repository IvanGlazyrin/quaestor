/**
 * Repeater widget (rich): nested form fields, ANY registered widget type,
 * NESTED repeater-in-repeater, drag-and-drop reorder (+ keyboard up/down),
 * min/max items, sortable. Nested `rules` validation handled by makeResolver.
 */
import { useState } from "react";
import { useFieldArray, useFormState, type Control } from "react-hook-form";
import { Plus, Trash2, GripVertical, ChevronUp, ChevronDown } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { FieldRenderer } from "@/engines/form/field-renderer";
import { defaultFieldValue } from "@/engines/form/form-schema";
import { getPath } from "@/lib/format";
import { normalizeNested } from "@/lib/nested-form";
import { useT } from "@/lib/i18n";
import type { FieldSchema } from "@quaestor/spec";
import type { WidgetProps } from "./widget-registry";

export function RepeaterWidget({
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
  const { fields, append, remove, move } = useFieldArray({ control: ctrl, name });
  // Resolver errors for row fields live under `name.<index>.<field>`, so the
  // widget must read them itself: FieldRenderer only receives what we pass.
  const { errors } = useFormState({ control: ctrl });
  const nested = normalizeNested(schema.form);
  const maxItems = schema.maxItems ?? Infinity;
  const minItems = schema.minItems ?? 0;
  const canAdd = !disabled && !readonly && fields.length < maxItems;
  const sortable = schema.sortableItems !== false && !readonly;
  const [dragIndex, setDragIndex] = useState<number | null>(null);
  const t = useT();
  // schema.prompt (October's repeater prompt) labels the add button;
  // the localized label is only the fallback.
  const addLabel = schema.prompt?.trim() || t("repeater.add");

  function onDrop(toIndex: number) {
    if (dragIndex != null && dragIndex !== toIndex) move(dragIndex, toIndex);
    setDragIndex(null);
  }

  return (
    <div className="space-y-2">
      {fields.length === 0 && <p className="text-sm text-muted-foreground">{t("repeater.empty")}</p>}
      {fields.map((field, index) => (
        <Card
          key={field.id}
          className={"p-3 " + (dragIndex === index ? "opacity-50" : "")}
          draggable={sortable}
          onDragStart={() => sortable && setDragIndex(index)}
          onDragOver={(e) => {
            if (sortable) e.preventDefault();
          }}
          onDrop={() => sortable && onDrop(index)}
          onDragEnd={() => setDragIndex(null)}
        >
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {nested.map(([fieldName, fieldSchema]) => (
              <FieldRenderer
                key={fieldName}
                name={`${name}.${index}.${fieldName}`}
                schema={fieldSchema}
                control={ctrl}
                disabled={disabled || readonly}
                uploadUrl={uploadUrl}
                resourceName={resourceName}
                relationOptions={options}
                onRelationSearch={onRelationSearch}
                renderRelationManager={renderRelationManager}
                rhfError={getPath(errors as Record<string, unknown>, `${name}.${index}.${fieldName}`)}
              />
            ))}
          </div>
          <div className="mt-2 flex items-center justify-end gap-1">
            {sortable && <GripVertical className="mr-auto size-4 cursor-grab text-muted-foreground" aria-hidden />}
            {sortable && (
              <>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={index === 0}
                  onClick={() => move(index, index - 1)}
                  aria-label={t("common.moveUp")}
                >
                  <ChevronUp className="size-4" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={index === fields.length - 1}
                  onClick={() => move(index, index + 1)}
                  aria-label={t("common.moveDown")}
                >
                  <ChevronDown className="size-4" />
                </Button>
              </>
            )}
            {!readonly && !disabled && fields.length > minItems && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => remove(index)}
                aria-label={t("common.removeRow")}
              >
                <Trash2 className="size-4" />
              </Button>
            )}
          </div>
        </Card>
      ))}
      {canAdd && (
        <Button type="button" variant="outline" size="sm" onClick={() => append(buildEmpty(nested))}>
          <Plus className="mr-1 size-4" /> {addLabel}
        </Button>
      )}
    </div>
  );
}

function buildEmpty(nested: Array<[string, FieldSchema]>): Record<string, unknown> {
  const obj: Record<string, unknown> = {};
  for (const [name, schema] of nested) obj[name] = defaultFieldValue(schema);
  return obj;
}
