/** FormFieldsGrid — 2-col grid rendering a set of fields (SOLID: presentational). */
import { useEffect, useState } from "react";
import { useFormState } from "react-hook-form";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { FieldRenderer, useFieldValues } from "./field-renderer";
import { isCollapsibleSection, sectionStartsCollapsed } from "./form-schema";
import { getterFrom, isFieldVisible } from "@/lib/conditional";
import { getPath } from "@/lib/format";
import type { FieldSchema, FormFields } from "@quaestor/spec";
import type { FieldRendererProps } from "./field-renderer";

export type FieldRenderProps = Omit<FieldRendererProps, "name" | "schema" | "bare">;

type FieldEntry = [string, FieldSchema];

type FieldBlock =
  | { kind: "field"; name: string; schema: FieldSchema }
  | { kind: "section"; name: string; schema: FieldSchema; fields: FieldEntry[] };

/**
 * Split a field map into render blocks. A collapsible `section` claims every
 * following field until the next `section`; an empty group falls back to a
 * plain field so an accordion is never rendered without content.
 */
export function groupFieldsBySection(fields: FormFields): FieldBlock[] {
  const blocks: FieldBlock[] = [];
  let open: Extract<FieldBlock, { kind: "section" }> | null = null;
  for (const [name, schema] of Object.entries(fields)) {
    if (schema.type === "section") {
      open = null;
      if (isCollapsibleSection(schema)) {
        open = { kind: "section", name, schema, fields: [] };
        blocks.push(open);
      } else {
        blocks.push({ kind: "field", name, schema });
      }
      continue;
    }
    if (open) open.fields.push([name, schema]);
    else blocks.push({ kind: "field", name, schema });
  }
  return blocks.map((block) =>
    block.kind === "section" && block.fields.length === 0
      ? { kind: "field", name: block.name, schema: block.schema }
      : block,
  );
}

export function FormFieldsGrid({
  fields,
  fieldProps,
  className,
}: {
  fields: FormFields;
  fieldProps: (name: string) => FieldRenderProps;
  className?: string;
}) {
  const blocks = groupFieldsBySection(fields);
  return (
    <div className={className ?? "grid grid-cols-1 gap-x-6 gap-y-5 md:grid-cols-2"}>
      {blocks.map((block) =>
        block.kind === "field" ? (
          <FieldRenderer key={block.name} name={block.name} schema={block.schema} {...fieldProps(block.name)} />
        ) : (
          <CollapsibleSection
            key={block.name}
            name={block.name}
            schema={block.schema}
            fields={block.fields}
            fieldProps={fieldProps}
          />
        ),
      )}
    </div>
  );
}

function CollapsibleSection({
  name,
  schema,
  fields,
  fieldProps,
}: {
  name: string;
  schema: FieldSchema;
  fields: FieldEntry[];
  fieldProps: (name: string) => FieldRenderProps;
}) {
  const { control } = fieldProps(name);
  // Sections honour dependsOn/trigger like regular fields do inside FieldRenderer.
  const values = useFieldValues(control, name, schema);
  // A collapsed section unmounts its fields but the resolver still validates
  // them, so submitting would silently do nothing: reopen on any error inside.
  const { errors } = useFormState({ control });
  const [open, setOpen] = useState(!sectionStartsCollapsed(schema));
  const hasError = fields.some(([fieldName]) => Boolean(getPath(errors as Record<string, unknown>, fieldName)));
  useEffect(() => {
    if (hasError) setOpen(true);
  }, [hasError]);
  if (!isFieldVisible(schema, getterFrom(values))) return null;

  const comment = schema.comment;
  return (
    <Accordion
      type="single"
      collapsible
      value={open ? name : ""}
      onValueChange={(v) => setOpen(v === name)}
      className="md:col-span-2"
    >
      <AccordionItem value={name}>
        <AccordionTrigger>
          <span className="flex flex-col items-start gap-1">
            <span>{schema.label ?? name}</span>
            {comment && <span className="text-sm font-normal text-muted-foreground">{comment}</span>}
          </span>
        </AccordionTrigger>
        <AccordionContent>
          <div className="grid grid-cols-1 gap-x-6 gap-y-5 md:grid-cols-2">
            {fields.map(([fieldName, fieldSchema]) => (
              <FieldRenderer key={fieldName} name={fieldName} schema={fieldSchema} {...fieldProps(fieldName)} />
            ))}
          </div>
        </AccordionContent>
      </AccordionItem>
    </Accordion>
  );
}
