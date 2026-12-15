import type { FormProps, ResourceRecord } from "@quaestor/spec";
export interface FormEngineProps extends Omit<FormProps, "method"> {
    method?: "post" | "put" | "patch";
    onSubmit?: (values: Record<string, unknown>) => void | Promise<void>;
    onRelationAttach?: (relation: string, id: string | number) => void | Promise<void>;
    onRelationDetach?: (relation: string, id: string | number) => void | Promise<void>;
    onRelationUpdatePivot?: (relation: string, id: string | number, pivot: Record<string, unknown>) => void | Promise<void>;
    onRelationCreate?: (relation: string, values: ResourceRecord) => void | Promise<void>;
    onRelationDelete?: (relation: string, id: string | number) => void | Promise<void>;
    secondarySidebar?: React.ReactNode;
    submitLabel?: string;
    cancelUrl?: string;
    className?: string;
}
export { flattenFields } from "./form-schema";
export declare function FormEngine(props: FormEngineProps): import("react").JSX.Element;
