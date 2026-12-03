/**
 * ListEngine — schema-driven data table (TanStack Table v8) + server-side
 * sorting / pagination / search / filters via Inertia router.visit (preserveState).
 * Bulk actions (bulk delete). Column rendering by type.
 */
import { useMemo, useState, useCallback } from "react";
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
  type SortingState,
  type RowSelectionState,
} from "@tanstack/react-table";
import { router } from "@inertiajs/react";
import { ArrowUpDown, ArrowUp, ArrowDown, Trash2, Search, Plus } from "lucide-react";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import { Checkbox } from "@/components/ui/checkbox";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { FilterEngine } from "./FilterEngine";
import { columnRendererRegistry } from "./column-renderer-registry";
import { buildListParams, withParams, toggleSort } from "./list-query";
import { formatCellValue, getPath, humanize, truthy } from "@/lib/format";
import type { ColumnSchema, ListProps, ResourceRecord } from "@quaestor/spec";

export interface ListEngineProps extends ListProps {
  /** Confirm + run bulk delete on selected ids. */
  onBulkDelete?: (ids: Array<string | number>) => void | Promise<void>;
  /** Override navigation (defaults to Inertia router.visit). */
  onNavigate?: (url: string) => void;
  /** URL to create page. */
  createUrl?: string;
  /** Disable inertia navigation (mock mode). */
  mock?: boolean;
  relationOptions?: Record<string, { value: string | number; label: string }[]>;
  /** Row click opens edit form. Default true (unless mock / canManage=false). */
  rowClickToEdit?: boolean;
  /** Custom row-click handler (overrides default edit navigation). */
  onRowClick?: (record: ResourceRecord) => void;
  /** Build edit URL. Default `${baseUrl}/${id}/edit`. */
  editUrl?: (record: ResourceRecord) => string;
}

export function ListEngine(props: ListEngineProps) {
  const { resource, records, query, baseUrl, onBulkDelete, onNavigate, createUrl, mock, relationOptions, onRowClick, editUrl } = props;
  // clicking a row opens its edit form
  const canManage = props.canManage ?? true;
  const rowClickable = (props.rowClickToEdit ?? canManage) && !props.mock;
  const onRowClickEdit = (record: ResourceRecord, e: React.MouseEvent) => {
    // don't hijack clicks on controls inside the row (checkbox/button/link/input)
    const target = e.target as HTMLElement;
    if (target.closest("button, a, input, label, [role='checkbox'], [data-no-row-click]")) return;
    if (onRowClick) {
      onRowClick(record);
      return;
    }
    const id = (record.id as string | number) ?? "";
    const url = editUrl ? editUrl(record) : `${baseUrl}/${encodeURIComponent(String(id))}/edit`;
    navigateTo(url, mock, onNavigate);
  };
  const list = resource.list ?? {};
  const columns = list.columns ?? [];
  const filters = list.filters ?? [];
  const searchable = list.searchable ?? [];

  const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
  const [search, setSearch] = useState(query.search ?? "");

  const navigate = useCallback(
    (nextQuery: typeof query) => {
      const url = withParams(baseUrl, buildListParams(nextQuery));
      if (onNavigate) onNavigate(url);
      else if (!mock) router.visit(url, { preserveState: true, preserveScroll: true, replace: true });
    },
    [baseUrl, onNavigate, mock],
  );

  const sorting: SortingState = useMemo(() => (query.sort ? [{ id: query.sort, desc: query.dir === "desc" }] : []), [query.sort, query.dir]);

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
        cell: ({ row }) => (
          <Checkbox checked={row.getIsSelected()} onCheckedChange={(v) => row.toggleSelected(!!v)} aria-label="Выбрать строку" />
        ),
        enableSorting: false,
      },
    ];

    for (const col of columns) {
      defs.push({
        id: col.name,
        accessorFn: (row) => getPath(row, col.name),
        header: ({ column }) => {
          const label = col.label ?? humanize(col.name);
          if (!col.sortable) return label;
          const sorted = query.sort === col.name ? query.dir : undefined;
          return (
            <Button variant="ghost" size="sm" className="-ml-3 h-8" onClick={() => onSort(col.name)}>
              {label}
              {sorted === "asc" ? <ArrowUp className="ml-1 size-3" /> : sorted === "desc" ? <ArrowDown className="ml-1 size-3" /> : <ArrowUpDown className="ml-1 size-3 opacity-50" />}
            </Button>
          );
        },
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

  function onSort(field: string) {
    const next = toggleSort({ sort: query.sort, dir: query.dir }, field);
    navigate({ ...query, sort: next.sort, dir: next.dir, page: 1 });
  }

  function applyFilters(nextFilters: Record<string, unknown>) {
    navigate({ ...query, filters: nextFilters, page: 1 });
  }

  function applySearch() {
    navigate({ ...query, search, page: 1 });
  }

  function gotoPage(page: number) {
    navigate({ ...query, page });
  }

  const selectedIds = table.getSelectedRowModel().rows.map((r) => (r.original.id as string | number) ?? r.id);
  const canBulkDelete = (list.bulkActions ?? ["delete"]).includes("delete");

  async function runBulkDelete() {
    if (onBulkDelete) {
      await onBulkDelete(selectedIds);
    } else if (!mock) {
      router.post(`${baseUrl}/bulk-delete`, { ids: selectedIds }, { preserveState: true });
    }
    setRowSelection({});
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          {searchable.length > 0 && (
            <div className="flex items-center gap-1">
              <Input
                placeholder="Поиск…"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && applySearch()}
                className="w-56"
              />
              <Button variant="outline" size="icon" onClick={applySearch} aria-label="Найти">
                <Search className="size-4" />
              </Button>
            </div>
          )}
        </div>
        <div className="flex items-center gap-2">
          {selectedIds.length > 0 && canBulkDelete && (
            <AlertDialog>
              <AlertDialogTrigger asChild>
                <Button variant="destructive" size="sm">
                  <Trash2 className="mr-1 size-4" /> Удалить выбранные ({selectedIds.length})
                </Button>
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>Удалить выбранные записи?</AlertDialogTitle>
                  <AlertDialogDescription>Будут удалены {selectedIds.length} запис(ей). Действие необратимо.</AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel>Отмена</AlertDialogCancel>
                  <AlertDialogAction onClick={runBulkDelete}>Удалить</AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          )}
          {props.canManage && (
            <Button size="sm" onClick={() => navigateTo(createUrl ?? `${baseUrl}/create`, mock, onNavigate)}>
              <Plus className="mr-1 size-4" /> Создать
            </Button>
          )}
        </div>
      </div>

      <FilterEngine filters={filters} value={query.filters ?? {}} onChange={applyFilters} relationOptions={relationOptions} />

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            {table.getHeaderGroups().map((hg) => (
              <TableRow key={hg.id}>
                {hg.headers.map((header) => (
                  <TableHead key={header.id}>{header.isPlaceholder ? null : flexRender(header.column.columnDef.header, header.getContext())}</TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {table.getRowModel().rows.length === 0 ? (
              <TableRow>
                <TableCell colSpan={columnDefs.length} className="h-24 text-center text-muted-foreground">
                  Нет данных.
                </TableCell>
              </TableRow>
            ) : (
              table.getRowModel().rows.map((row) => (
                <TableRow
                  key={row.id}
                  data-state={row.getIsSelected() ? "selected" : undefined}
                  className={rowClickable ? "cursor-pointer hover:bg-accent/50" : undefined}
                  onClick={rowClickable ? (e) => onRowClickEdit(row.original, e) : undefined}
                >
                  {row.getVisibleCells().map((cell) => (
                    <TableCell key={cell.id}>{flexRender(cell.column.columnDef.cell, cell.getContext())}</TableCell>
                  ))}
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </div>

      {/* pagination */}
      <div className="flex items-center justify-between">
        <div className="text-sm text-muted-foreground">
          {records.from ?? 0}–{records.to ?? 0} из {records.total ?? 0}
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" disabled={query.page <= 1} onClick={() => gotoPage(query.page - 1)}>
            Назад
          </Button>
          <span className="text-sm">
            {query.page} / {records.lastPage ?? 1}
          </span>
          <Button variant="outline" size="sm" disabled={query.page >= (records.lastPage ?? 1)} onClick={() => gotoPage(query.page + 1)}>
            Вперёд
          </Button>
        </div>
      </div>
    </div>
  );
}

function navigateTo(url: string, mock?: boolean, onNavigate?: (u: string) => void): void {
  if (onNavigate) onNavigate(url);
  else if (!mock) router.visit(url);
  else window.location.href = url;
}

function renderCell(value: unknown, col: ColumnSchema, record: ResourceRecord): React.ReactNode {
  // Open/Closed: custom renderer registered by `column.renderer` (or type).
  const custom = columnRendererRegistry.resolve(col);
  if (custom) return custom(value, col, record);
  switch (col.type) {
    case "switch":
    case "boolean":
      return <Switch checked={truthy(value)} disabled aria-label={col.label ?? col.name} />;
    case "badge":
      return value == null || value === "" ? "—" : <Badge variant="secondary">{String(value)}</Badge>;
    case "number":
      return <span className="tabular-nums">{formatCellValue(value, "number")}</span>;
    case "relation":
      return formatCellValue(value, "relation");
    default:
      return formatCellValue(value, col.type);
  }
}
