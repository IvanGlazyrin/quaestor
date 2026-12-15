import { type Control } from "react-hook-form";
import type { FieldSchema, SelectOption } from "@quaestor/spec";
export interface FieldRendererProps {
    name: string;
    schema: FieldSchema;
    control: Control;
    /** Server-side / resolver error message. */
    error?: string;
    /** RHF error object (nested). */
    rhfError?: unknown;
    disabled?: boolean;
    uploadUrl?: string;
    /** Resource name, forwarded to upload widgets for permission scoping. */
    resourceName?: string;
    relationOptions?: SelectOption[];
    onRelationSearch?: (query: string) => Promise<SelectOption[]>;
    renderRelationManager?: (name: string, schema: FieldSchema) => React.ReactNode;
    /** Render without outer Field wrapper (used inside repeater rows). */
    bare?: boolean;
}
export declare function FieldRenderer(props: FieldRendererProps): import("react").JSX.Element | null;
