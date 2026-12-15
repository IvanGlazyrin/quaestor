import type { FilterSchema, SelectOption } from "@quaestor/spec";
export declare function ListToolbar(props: {
    searchable: string[];
    search: string;
    onSearchChange: (v: string) => void;
    onSearch: () => void;
    filters: FilterSchema[];
    filtersValue: Record<string, unknown>;
    onFilters: (f: Record<string, unknown>) => void;
    relationOptions?: Record<string, SelectOption[]>;
    canManage?: boolean;
    canCreate?: boolean;
    canBulkDelete?: boolean;
    selectedCount: number;
    onBulkDelete: () => void | Promise<void>;
    onCreate: () => void;
    /** CSV import/export (list.importable / list.exportable). */
    importable?: boolean;
    exportable?: boolean;
    onImport?: (file: File) => void | Promise<void>;
    onExport?: () => void;
}): import("react").JSX.Element;
