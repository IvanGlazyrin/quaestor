/**
 * ListEngine — schema-driven data table (SOLID-split).
 * useServerTable + ListTable + ListToolbar + BulkActions + ListPagination + list-navigation.
 */
import { useCallback, useMemo, useState } from "react";
import type { ListProps, ResourceRecord, SelectOption } from "@quaestor/spec";
import { normalizeResource } from "@quaestor/spec/normalize-resource";
import { toast } from "sonner";
import { ListTable } from "./ListTable";
import { ListToolbar } from "./ListToolbar";
import { ListPagination } from "./ListPagination";
import { useServerTable } from "./useServerTable";
import { toggleSort, buildListParams } from "./list-query";
import { makeNavigate, navigateTo, bulkDeleteUrl } from "./list-navigation";
import { xsrfHeaders, jsonMutationHeaders } from "@/lib/http";
import { useT } from "@/lib/i18n";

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

export function ListEngine(props: ListEngineProps) {
  const {
    resource,
    records,
    query,
    baseUrl,
    onBulkDelete,
    onNavigate,
    createUrl,
    mock,
    relationOptions,
    onRowClick,
    editUrl,
    onImportFile,
    onExport,
  } = props;
  const normalized = useMemo(() => normalizeResource(resource), [resource]);
  const list = normalized.list ?? {};
  const columns = useMemo(() => (list.columns ?? []).filter((c) => !c.invisible), [list.columns]);
  const filters = list.filters ?? [];
  const searchable = list.searchable ?? [];
  const showCheckboxes = list.showCheckboxes !== false;
  const showSorting = list.showSorting !== false;

  const [search, setSearch] = useState(query.search ?? "");
  const navigate = useMemo(() => makeNavigate(baseUrl, mock, onNavigate), [baseUrl, mock, onNavigate]);
  const t = useT();

  const canManage = props.canManage ?? true;
  const canCreate = props.canCreate ?? canManage;
  const canUpdate = props.canUpdate ?? canManage;
  const canDelete = props.canDelete ?? canManage;

  // Reorder (list.reorder): the local id order is applied optimistically, the
  // server response (or a failure) settles it. An override is only applied
  // while it still covers exactly the records on screen, so navigating to
  // another page/filter never inherits the old order. The controls need the
  // endpoint's permissions (manage + update) and a list ordered by the reorder
  // column: moving rows of an arbitrarily sorted page would not change what
  // the user sees.
  const reorderColumn = list.reorderColumn ?? "sort_order";
  const sortedByReorderColumn = !query.sort || query.sort === reorderColumn;
  const reorderEnabled = list.reorder === true && canManage && canUpdate && sortedByReorderColumn;
  const [orderOverride, setOrderOverride] = useState<string[] | null>(null);
  const [reorderPending, setReorderPending] = useState(false);
  const orderedData = useMemo(
    () => applyOrderOverride(records.data ?? [], orderOverride),
    [records.data, orderOverride],
  );
  const orderedRecords = useMemo(() => ({ ...records, data: orderedData }), [records, orderedData]);

  const moveRow = useCallback(
    async (index: number, direction: -1 | 1) => {
      const target = index + direction;
      if (target < 0 || target >= orderedData.length || reorderPending) return;
      const before = orderedData.map((row) => String(row.id));
      const next = [...before];
      [next[index], next[target]] = [next[target], next[index]];
      setOrderOverride(next);
      if (mock) return;
      setReorderPending(true);
      try {
        const response = await fetch(`${baseUrl}/reorder`, {
          method: "POST",
          headers: jsonMutationHeaders(),
          body: JSON.stringify({ ids: next }),
        });
        if (!response.ok) throw new Error(String(response.status));
      } catch {
        setOrderOverride(before);
        toast.error(t("action.failed"));
      } finally {
        setReorderPending(false);
      }
    },
    [orderedData, reorderPending, mock, baseUrl, t],
  );

  // Depends on the current query: after a filter/search/page change the header
  // must navigate from the new query, not the one captured when it was built.
  const onSort = useCallback(
    (field: string) => {
      const next = toggleSort({ sort: query.sort, dir: query.dir }, field);
      navigate({ ...query, sort: next.sort, dir: next.dir, page: 1 });
    },
    [query, navigate],
  );

  const { table, setRowSelection, selectedIds, columnCount } = useServerTable({
    columns,
    records: orderedRecords,
    query,
    onSort,
    showCheckboxes,
    showSorting,
    reorder: reorderEnabled ? { onMove: moveRow, pending: reorderPending } : undefined,
  });
  // Rows open the edit page by default when the user may update; recordUrl /
  // recordOnClick / onRowClick still take precedence in the click handler.
  const rowClickToEdit = props.rowClickToEdit ?? canUpdate;
  const rowClickable = !props.mock && Boolean(onRowClick || list.recordUrl || list.recordOnClick || rowClickToEdit);
  const canBulkDelete = canDelete && (list.bulkActions ?? ["delete"]).includes("delete");

  const onRowClickEdit = (record: ResourceRecord, e: React.MouseEvent | React.KeyboardEvent) => {
    const target = e.target as HTMLElement;
    if (target.closest("button, a, input, label, [role='checkbox'], [data-no-row-click]")) return;
    if (onRowClick) {
      onRowClick(record);
      return;
    }
    if (list.recordUrl) {
      navigateTo(resolveRecordUrl(list.recordUrl, record, props.adminUrl, baseUrl), mock, onNavigate);
      return;
    }
    if (list.recordOnClick) {
      if (isUrlTemplate(list.recordOnClick)) {
        navigateTo(resolveRecordUrl(list.recordOnClick, record, props.adminUrl, baseUrl), mock, onNavigate);
      } else {
        window.dispatchEvent(
          new CustomEvent("quaestor:record-click", {
            detail: { record, expression: list.recordOnClick },
          }),
        );
      }
      return;
    }
    if (rowClickToEdit && canUpdate) {
      const id = (record.id as string | number) ?? "";
      navigateTo(editUrl ? editUrl(record) : `${baseUrl}/${encodeURIComponent(String(id))}/edit`, mock, onNavigate);
    }
  };

  const runBulkDelete = async () => {
    if (onBulkDelete) {
      // A rejection propagates to BulkActions (error toast, dialog stays open)
      // and leaves the selection intact so the user can retry.
      await onBulkDelete(selectedIds);
      setRowSelection({});
      return;
    }
    // Inertia visit: the server response re-renders the list, so keep the
    // selection until it does - a failed request must not silently drop it.
    // The promise rejects on failure, which keeps the confirm dialog open.
    await bulkDeleteUrl(baseUrl, selectedIds, mock);
    setRowSelection({});
  };

  const exportable = list.exportable === true;
  const importable = list.importable === true;

  const handleExport =
    onExport ??
    (() => {
      const params = new URLSearchParams(buildListParams({ ...query, search })).toString();
      if (mock) return;
      window.location.assign(`${baseUrl}/export${params ? `?${params}` : ""}`);
    });

  const handleImport =
    onImportFile ??
    (async (file: File) => {
      if (mock) return;
      const body = new FormData();
      body.append("file", file);
      const res = await fetch(`${baseUrl}/import`, {
        method: "POST",
        body,
        headers: xsrfHeaders(),
      });
      if (!res.ok) throw new Error(String(res.status));
      window.location.reload();
    });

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
        canCreate={canCreate}
        canBulkDelete={canBulkDelete}
        selectedCount={selectedIds.length}
        onBulkDelete={runBulkDelete}
        onCreate={() => navigateTo(createUrl ?? `${baseUrl}/create`, mock, onNavigate)}
        exportable={exportable}
        importable={importable && canCreate}
        onExport={handleExport}
        onImport={handleImport}
      />

      <ListTable
        table={table}
        columnCount={columnCount}
        rowClickable={rowClickable}
        onRowClick={onRowClickEdit}
        noRecordsMessage={list.noRecordsMessage}
      />

      <ListPagination
        records={records}
        page={query.page}
        perPage={query.perPage}
        perPageOptions={list.perPageOptions}
        onPage={(p) => navigate({ ...query, page: p })}
        onPerPage={(n) => navigate({ ...query, perPage: n, page: 1 })}
      />
    </div>
  );
}

/**
 * Apply a local id order over the records, but only while it covers exactly
 * the same ids: after a navigation (page, filter, search) the incoming order
 * wins, and a record removed elsewhere drops the stale override.
 */
function applyOrderOverride(data: ResourceRecord[], order: string[] | null): ResourceRecord[] {
  if (!order || order.length !== data.length) return data;
  const byId = new Map(data.map((row) => [String(row.id), row]));
  if (order.some((id) => !byId.has(id))) return data;
  return order.map((id) => byId.get(id) as ResourceRecord);
}

/** Resolve an October-style record URL relative to the admin base. */
function resolveRecordUrl(template: string, record: ResourceRecord, adminUrl?: string, baseUrl?: string): string {
  const id = record.id as string | number | undefined;
  const replaced = template.replace(/:id\b/g, encodeURIComponent(String(id ?? "")));
  if (/^(?:[a-z]+:)?\/\//i.test(replaced) || replaced.startsWith("/")) return replaced;
  const root = (adminUrl ?? baseUrl ?? "").replace(/\/+$/, "");
  return `${root}/${replaced.replace(/^\/+/, "")}`;
}

function isUrlTemplate(value: string): boolean {
  return /^(?:[a-z]+:)?\/\//i.test(value) || value.startsWith("/") || value.includes(":id");
}
