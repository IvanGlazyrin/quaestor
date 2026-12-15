import { type RowSelectionState } from "@tanstack/react-table";
import { toggleSort } from "./list-query";
import type { ColumnSchema, ListQuery, Paginated, ResourceRecord } from "@quaestor/spec";
export declare function useServerTable(args: {
    columns: ColumnSchema[];
    records: Paginated<ResourceRecord>;
    query: ListQuery;
    onSort: (field: string) => void;
    showCheckboxes?: boolean;
    showSorting?: boolean;
}): {
    table: import("@tanstack/table-core").Table<ResourceRecord>;
    rowSelection: RowSelectionState;
    setRowSelection: import("react").Dispatch<import("react").SetStateAction<RowSelectionState>>;
    selectedIds: (string | number)[];
    columnCount: number;
};
export { toggleSort };
