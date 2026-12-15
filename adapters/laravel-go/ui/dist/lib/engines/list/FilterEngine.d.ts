import type { FilterSchema, SelectOption } from "@quaestor/spec";
export interface FilterEngineProps {
    filters: FilterSchema[];
    value: Record<string, unknown>;
    onChange: (next: Record<string, unknown>) => void;
    /** Options for relation filters keyed by filter name. */
    relationOptions?: Record<string, SelectOption[]>;
}
export declare function FilterEngine({ filters, value, onChange, relationOptions }: FilterEngineProps): import("react").JSX.Element | null;
