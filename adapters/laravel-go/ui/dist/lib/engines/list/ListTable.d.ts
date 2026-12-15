/** ListTable — presentational TanStack table (SOLID). */
import { type Table } from "@tanstack/react-table";
import type { ResourceRecord } from "@quaestor/spec";
export declare function ListTable({ table, columnCount, rowClickable, onRowClick, noRecordsMessage, }: {
    table: Table<ResourceRecord>;
    columnCount: number;
    rowClickable?: boolean;
    onRowClick?: (record: ResourceRecord, e: React.MouseEvent | React.KeyboardEvent) => void;
    noRecordsMessage?: string;
}): import("react").JSX.Element;
