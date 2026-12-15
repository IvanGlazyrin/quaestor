import type { ListProps, ResourceRecord, SelectOption } from "@quaestor/spec";
export interface ListEngineProps extends ListProps {
    onBulkDelete?: (ids: Array<string | number>) => void | Promise<void>;
    onNavigate?: (url: string) => void;
    createUrl?: string;
    mock?: boolean;
    relationOptions?: Record<string, SelectOption[]>;
    rowClickToEdit?: boolean;
    onRowClick?: (record: ResourceRecord) => void;
    editUrl?: (record: ResourceRecord) => string;
    /** CSV import/export overrides (defaults use the backend endpoints). */
    onImportFile?: (file: File) => void | Promise<void>;
    onExport?: () => void;
}
export declare function ListEngine(props: ListEngineProps): import("react").JSX.Element;
