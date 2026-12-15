import type { FieldRenderProps } from "./FormFieldsGrid";
import type { FormFields } from "@quaestor/spec";
export interface TabErrorState {
    /** Selected tab, falling back to the first tab when the selection is stale. */
    current: string;
    setActive: (value: string) => void;
    /** Number of fields with an error, per tab. */
    errorCounts: Record<string, number>;
}
/**
 * Radix unmounts inactive tab content, so an error in another tab is invisible
 * and the submit looks like it did nothing. Count errors per tab (validation and
 * server errors both live in RHF) and jump to the first tab that has one, on a
 * new error or a new submit attempt.
 */
export declare function useTabErrorState(tabs: Record<string, FormFields>, fieldProps: (name: string) => FieldRenderProps, submitCount?: number): TabErrorState;
/** Count bubble rendered inside a tab trigger. */
export declare function TabErrorBadge({ count }: {
    count: number;
}): import("react").JSX.Element | null;
