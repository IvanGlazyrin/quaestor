import { type FieldRenderProps } from "./FormFieldsGrid";
import type { FormFields } from "@quaestor/spec";
export declare function FormSecondaryTabs({ tabs, fieldProps, submitCount, }: {
    tabs: Record<string, FormFields>;
    fieldProps: (name: string) => FieldRenderProps;
    /** Increments on every submit attempt; re-focuses the first tab with an error. */
    submitCount?: number;
}): import("react").JSX.Element;
