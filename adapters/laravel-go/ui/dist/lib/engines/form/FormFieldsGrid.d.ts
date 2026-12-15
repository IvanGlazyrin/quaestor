import type { FieldSchema, FormFields } from "@quaestor/spec";
import type { FieldRendererProps } from "./field-renderer";
export type FieldRenderProps = Omit<FieldRendererProps, "name" | "schema" | "bare">;
type FieldEntry = [string, FieldSchema];
type FieldBlock = {
    kind: "field";
    name: string;
    schema: FieldSchema;
} | {
    kind: "section";
    name: string;
    schema: FieldSchema;
    fields: FieldEntry[];
};
/**
 * Split a field map into render blocks. A collapsible `section` claims every
 * following field until the next `section`; an empty group falls back to a
 * plain field so an accordion is never rendered without content.
 */
export declare function groupFieldsBySection(fields: FormFields): FieldBlock[];
export declare function FormFieldsGrid({ fields, fieldProps, className }: {
    fields: FormFields;
    fieldProps: (name: string) => FieldRenderProps;
    className?: string;
}): import("react").JSX.Element;
export {};
