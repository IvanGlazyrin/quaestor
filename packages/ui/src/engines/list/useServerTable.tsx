/** useServerTable — TanStack table wired for server-side sorting/pagination/filtering. */
import { useMemo, useState } from "react";
import {
  useReactTable, getCoreRowModel, type ColumnDef, type SortingState, type RowSelectionState,
} from "@tanstack/react-table";
import { Checkbox } from "@/components/ui/checkbox";
import { Button } from "@/components/ui/button";
import { ArrowUpDown, ArrowUp, ArrowDown } from "lucide-react";
import { getPath, humanize } from "@/lib/format";
import { toggleSort } from "./list-query";
import { renderCell } from "./render-cell";
import type { ColumnSchema, ListQuery, Paginated, ResourceRecord, SortDir } from "@quaestor/spec";

export function useServerTable(args: {
  columns: ColumnSchema[];
  records: Paginated<ResourceRecord>;
  query: ListQuery;
  onSort: (field: string) => void;
}) {
  const { columns, records, query, onSort } = args;
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({});

  const sorting: SortingState = useMemo(
    () => (query.sort ? [{ id: query.sort, desc: query.dir === "desc" }] : []),
    [query.sort, query.dir],
  );

  const columnDefs = useMemo<ColumnDef<ResourceRecord>[]>(() => {
    const defs: ColumnDef<ResourceRecord>[] = [
      {
        id: "__select",
        header: ({ table }) => (
          <Checkbox
            checked={table.getIsAllPageRowsSelected() || (table.getIsSomePageRowsSelected() && "indeterminate")}
            onCheckedChange={(v) => table.toggleAllPageRowsSelected(!!v)}
            aria-label="Выбрать все"
          />
        ),
        cell: ({ row }) => <Checkbox checked={row.getIsSelected()} onCheckedChange={(v) => row.toggleSelected(!!v)} aria-label="Выбрать строку" />,
        enableSorting: false,
      },
    ];
    for (const col of columns) {
      defs.push({
        id: col.name,
        accessorFn: (row) => getPath(row, col.name),
        header: () => sortableHeader(col, query, onSort),
        enableSorting: Boolean(col.sortable),
        cell: ({ getValue, row }) => renderCell(getValue(), col, row.original),
      });
    }
    return defs;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [columns, query.sort, query.dir]);

  const table = useReactTable({
    data: records.data ?? [],
    columns: columnDefs,
    state: { sorting, rowSelection },
    onRowSelectionChange: setRowSelection,
    manualSorting: true,
    manualPagination: true,
    manualFiltering: true,
    pageCount: records.lastPage ?? 1,
    getCoreRowModel: getCoreRowModel(),
    getRowId: (row, i) => String((row.id as string | number) ?? i),
  });

  const selectedIds = table.getSelectedRowModel().rows.map((r) => (r.original.id as string | number) ?? r.id);

  return { table, rowSelection, setRowSelection, selectedIds, columnCount: columnDefs.length };
}

function sortableHeader(col: ColumnSchema, query: ListQuery, onSort: (f: string) => void): React.ReactNode {
  const label = col.label ?? humanize(col.name);
  if (!col.sortable) return label;
  const sorted: SortDir | undefined = query.sort === col.name ? query.dir : undefined;
  return (
    <Button variant="ghost" size="sm" className="-ml-3 h-8" onClick={() => onSort(col.name)}>
      {label}
      {sorted === "asc" ? <ArrowUp className="ml-1 size-3" /> : sorted === "desc" ? <ArrowDown className="ml-1 size-3" /> : <ArrowUpDown className="ml-1 size-3 opacity-50" />}
    </Button>
  );
}

export { toggleSort };
