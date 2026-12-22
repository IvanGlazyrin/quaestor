/** useServerTable — TanStack table wired for server-side sorting/pagination/filtering. */
import { useMemo, useState } from "react";
import {
  useReactTable,
  getCoreRowModel,
  type ColumnDef,
  type SortingState,
  type RowSelectionState,
} from "@tanstack/react-table";
import { Checkbox } from "@/components/ui/checkbox";
import { Button } from "@/components/ui/button";
import { ArrowUpDown, ArrowUp, ArrowDown, ChevronUp, ChevronDown } from "lucide-react";
import { getPath, humanize } from "@/lib/format";
import { matchesConditions } from "@/lib/conditional";
import { useT, useLocale } from "@/lib/i18n";
import { toggleSort } from "./list-query";
import { renderCell } from "./render-cell";
import type { ColumnSchema, ListQuery, Paginated, ResourceRecord, SortDir } from "@quaestor/spec";

/** Row reordering controls (list.reorder): the engine owns the request. */
export interface TableReorder {
  /** Move the row at index by direction; disabled by the caller while pending. */
  onMove: (index: number, direction: -1 | 1) => void;
  /** A reorder request is in flight: the controls are disabled. */
  pending?: boolean;
}

export function useServerTable(args: {
  columns: ColumnSchema[];
  records: Paginated<ResourceRecord>;
  query: ListQuery;
  onSort: (field: string) => void;
  showCheckboxes?: boolean;
  showSorting?: boolean;
  reorder?: TableReorder;
}) {
  const { columns, records, query, onSort, showCheckboxes = true, showSorting = true, reorder } = args;
  const reorderOnMove = reorder?.onMove;
  const reorderPending = reorder?.pending === true;
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
  const t = useT();
  const locale = useLocale();

  const sorting: SortingState = useMemo(
    () => (query.sort ? [{ id: query.sort, desc: query.dir === "desc" }] : []),
    [query.sort, query.dir],
  );

  const columnDefs = useMemo<ColumnDef<ResourceRecord>[]>(() => {
    const defs: ColumnDef<ResourceRecord>[] = [];
    if (reorderOnMove) {
      // Leading control column: up/down move the row inside the current page;
      // the engine posts the resulting id order and updates optimistically.
      defs.push({
        id: "__reorder",
        header: () => null,
        cell: ({ row, table }) => (
          <div className="flex items-center gap-0.5" data-no-row-click>
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              disabled={reorderPending || row.index === 0}
              onClick={() => reorderOnMove(row.index, -1)}
              aria-label={t("common.moveUp")}
            >
              <ChevronUp />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              disabled={reorderPending || row.index >= table.getRowModel().rows.length - 1}
              onClick={() => reorderOnMove(row.index, 1)}
              aria-label={t("common.moveDown")}
            >
              <ChevronDown />
            </Button>
          </div>
        ),
        enableSorting: false,
        size: 64,
      });
    }
    if (showCheckboxes) {
      defs.push({
        id: "__select",
        header: ({ table }) => (
          <Checkbox
            checked={table.getIsAllPageRowsSelected() || (table.getIsSomePageRowsSelected() && "indeterminate")}
            onCheckedChange={(v) => table.toggleAllPageRowsSelected(!!v)}
            aria-label={t("common.selectAll")}
          />
        ),
        cell: ({ row }) => (
          <Checkbox
            checked={row.getIsSelected()}
            onCheckedChange={(v) => row.toggleSelected(!!v)}
            aria-label={t("common.selectRow")}
          />
        ),
        enableSorting: false,
      });
    }
    for (const col of columns) {
      defs.push({
        id: col.name,
        accessorFn: (row) => getPath(row, col.name),
        header: () => sortableHeader(col, query.sort === col.name ? query.dir : undefined, onSort, showSorting),
        enableSorting: showSorting && Boolean(col.sortable),
        size: parseWidth(col.width),
        cell: ({ getValue, row }) => {
          const value = getValue();
          // October column conditions gate the cell against record values;
          // the header stays so the table keeps its shape.
          if (!matchesConditions(col.conditions, (name) => getPath(row.original, name), value)) return null;
          return <span className={col.cssClass}>{renderCell(value, col, row.original, locale)}</span>;
        },
      });
    }
    return defs;
  }, [columns, query.sort, query.dir, onSort, showCheckboxes, showSorting, reorderOnMove, reorderPending, t, locale]);

  const table = useReactTable({
    data: records.data ?? [],
    columns: columnDefs,
    state: { sorting, rowSelection },
    onRowSelectionChange: setRowSelection,
    manualSorting: true,
    manualPagination: true,
    manualFiltering: true,
    pageCount: records.lastPage ?? 1,
    enableRowSelection: showCheckboxes,
    getCoreRowModel: getCoreRowModel(),
    getRowId: (row, i) => String((row.id as string | number) ?? i),
  });

  const selectedIds = table.getSelectedRowModel().rows.map((r) => (r.original.id as string | number) ?? r.id);

  return { table, rowSelection, setRowSelection, selectedIds, columnCount: columnDefs.length };
}

function parseWidth(width?: string): number | undefined {
  if (!width) return undefined;
  const n = Number.parseFloat(width);
  return Number.isFinite(n) ? n : undefined;
}

function sortableHeader(
  col: ColumnSchema,
  sorted: SortDir | undefined,
  onSort: (f: string) => void,
  showSorting = true,
): React.ReactNode {
  const label = col.label ?? humanize(col.name);
  if (!showSorting || !col.sortable) return label;
  return (
    <Button variant="ghost" size="sm" className="-ml-3 h-8" onClick={() => onSort(col.name)}>
      {label}
      {sorted === "asc" ? (
        <ArrowUp className="ml-1 size-3" />
      ) : sorted === "desc" ? (
        <ArrowDown className="ml-1 size-3" />
      ) : (
        <ArrowUpDown className="ml-1 size-3 opacity-50" />
      )}
    </Button>
  );
}

export { toggleSort };
