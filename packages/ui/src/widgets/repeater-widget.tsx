/** Repeater widget: array of nested field groups via React Hook Form useFieldArray. */
import { useFieldArray, type Control } from "react-hook-form";
import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { FieldRenderer } from "@/engines/form/field-renderer";
import type { FieldSchema } from "@quaestor/spec";
import type { WidgetProps } from "./widget-registry";

export function RepeaterWidget({ name, schema, control, disabled, readonly }: WidgetProps) {
  const ctrl = control as Control;
  const { fields, append, remove, move } = useFieldArray({ control: ctrl, name });
  const nested = normalizeNested(schema.form);
  const maxItems = schema.maxItems ?? Infinity;
  const minItems = schema.minItems ?? 0;
  const canAdd = !disabled && !readonly && fields.length < maxItems;
  const sortable = schema.sortableItems !== false;

  return (
    <div className="space-y-2">
      {fields.length === 0 && <p className="text-sm text-muted-foreground">Нет элементов.</p>}
      {fields.map((field, index) => (
        <Card key={field.id} className="p-3">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {nested.map(([fieldName, fieldSchema]) => (
              <FieldRenderer
                key={fieldName}
                name={`${name}.${index}.${fieldName}`}
                schema={fieldSchema}
                control={ctrl}
                disabled={disabled || readonly}
              />
            ))}
          </div>
          <div className="mt-2 flex justify-end gap-1">
            {sortable && !readonly && (
              <>
                <Button type="button" variant="ghost" size="sm" disabled={index === 0} onClick={() => move(index, index - 1)}>
                  ↑
                </Button>
                <Button type="button" variant="ghost" size="sm" disabled={index === fields.length - 1} onClick={() => move(index, index + 1)}>
                  ↓
                </Button>
              </>
            )}
            {!readonly && !disabled && fields.length > minItems && (
              <Button type="button" variant="ghost" size="sm" onClick={() => remove(index)} aria-label="Удалить строку">
                <Trash2 className="size-4" />
              </Button>
            )}
          </div>
        </Card>
      ))}
      {canAdd && (
        <Button type="button" variant="outline" size="sm" onClick={() => append(buildEmpty(nested))}>
          <Plus className="mr-1 size-4" /> Добавить
        </Button>
      )}
    </div>
  );
}

function normalizeNested(form: FieldSchema["form"]): Array<[string, FieldSchema]> {
  if (!form) return [];
  if (Array.isArray(form)) {
    return form.map((f, i) => [f.label ? slug(f.label) : `field_${i}`, f]);
  }
  return Object.entries(form);
}

function slug(s: string): string {
  return s.toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_+|_+$/g, "");
}

function buildEmpty(nested: Array<[string, FieldSchema]>): Record<string, unknown> {
  const obj: Record<string, unknown> = {};
  for (const [name, schema] of nested) obj[name] = schema.default ?? (schema.type === "number" ? null : "");
  return obj;
}
