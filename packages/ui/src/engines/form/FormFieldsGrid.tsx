/** FormFieldsGrid — 2-col grid rendering a set of fields (SOLID: presentational). */
import { FieldRenderer } from "./field-renderer";
import type { FormFields } from "@quaestor/spec";
import type { FieldRendererProps } from "./field-renderer";

export type FieldRenderProps = Omit<FieldRendererProps, "name" | "schema" | "bare">;

export function FormFieldsGrid({ fields, fieldProps, className }: { fields: FormFields; fieldProps: (name: string) => FieldRenderProps; className?: string }) {
  return (
    <div className={className ?? "grid grid-cols-1 gap-4 md:grid-cols-2"}>
      {Object.entries(fields).map(([name, schema]) => (
        <FieldRenderer key={name} name={name} schema={schema} {...fieldProps(name)} />
      ))}
    </div>
  );
}
