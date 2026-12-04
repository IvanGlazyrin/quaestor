/**
 * ListEngine — schema-driven data table (SOLID-split).
 * useServerTable + ListTable + ListToolbar + BulkActions + ListPagination + list-navigation.
 */
import { useState } from "react";
import type { ListProps, ResourceRecord, SelectOption } from "@quaestor/spec";
import { FilterEngine } from "./FilterEngine";
import { ListTable } from "./ListTable";
import { ListToolbar } from "./ListToolbar";
import { ListPagination } from "./ListPagination";
import { useServerTable } from "./useServerTable";
import { toggleSort } from "./list-query";
import { makeNavigate, navigateTo, bulkDeleteUrl } from "./list-navigation";

export interface ListEngineProps extends ListProps {
  onBulkDelete?: (ids: Array<string | number>) => void | Promise<void>;
  onNavigate?: (url: string) => void;
  createUrl?: string;
  mock?: boolean;
  relationOptions?: Record<string, SelectOption[]>;
  rowClickToEdit?: boolean;
  onRowClick?: (record: ResourceRecord) => void;
  editUrl?: (record: ResourceRecord) => string;
}

export function ListEngine(props: ListEngineProps) {
  const { resource, records, query, baseUrl, onBulkDelete, onNavigate, createUrl, mock, relationOptions, onRowClick, editUrl } = props;
  const list = resource.list ?? {};
  const columns = list.columns ?? [];
  const filters = list.filters ?? [];
  const searchable = list.searchable ?? [];

  const [search, setSearch] = useState(query.search ?? "");
  const navigate = makeNavigate(baseUrl, mock, onNavigate);

  const onSort = (field: string) => {
    const next = toggleSort({ sort: query.sort, dir: query.dir }, field);
    navigate({ ...query, sort: next.sort, dir: next.dir, page: 1 });
  };

  const { table, setRowSelection, selectedIds, columnCount } = useServerTable({ columns, records, query, onSort });

  const canManage = props.canManage ?? true;
  const rowClickable = (props.rowClickToEdit ?? canManage) && !props.mock;
  const canBulkDelete = (list.bulkActions ?? ["delete"]).includes("delete");

  const onRowClickEdit = (record: ResourceRecord, e: React.MouseEvent) => {
    const target = e.target as HTMLElement;
    if (target.closest("button, a, input, label, [role='checkbox'], [data-no-row-click]")) return;
    if (onRowClick) { onRowClick(record); return; }
    const id = (record.id as string | number) ?? "";
    navigateTo(editUrl ? editUrl(record) : `${baseUrl}/${encodeURIComponent(String(id))}/edit`, mock, onNavigate);
  };

  const runBulkDelete = async () => {
    if (onBulkDelete) await onBulkDelete(selectedIds);
    else bulkDeleteUrl(baseUrl, selectedIds, mock);
    setRowSelection({});
  };

  return (
    <div className="space-y-4">
      <ListToolbar
        searchable={searchable}
        search={search}
        onSearchChange={setSearch}
        onSearch={() => navigate({ ...query, search, page: 1 })}
        filters={filters}
        filtersValue={query.filters ?? {}}
        onFilters={(f) => navigate({ ...query, filters: f, page: 1 })}
        relationOptions={relationOptions}
        canManage={canManage}
        canBulkDelete={canBulkDelete}
        selectedCount={selectedIds.length}
        onBulkDelete={runBulkDelete}
        onCreate={() => navigateTo(createUrl ?? `${baseUrl}/create`, mock, onNavigate)}
      />

      <ListTable table={table} columnCount={columnCount} rowClickable={rowClickable} onRowClick={onRowClickEdit} />

      <ListPagination records={records} page={query.page} onPage={(p) => navigate({ ...query, page: p })} />
    </div>
  );
}
