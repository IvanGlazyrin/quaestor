import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { ListTable } from "./ListTable";
import { useServerTable } from "./useServerTable";
import { buildListParams, toggleSort, withParams } from "./list-query";
import type { ColumnSchema, ListQuery, Paginated, ResourceRecord } from "@quaestor/spec";

// Stable identities across rerenders: the columns memo must not be rebuilt
// just because the parent rendered again.
const columns: ColumnSchema[] = [
  { name: "id", label: "ID", type: "number", sortable: true },
  { name: "title", label: "Title", type: "text", sortable: true },
];

const records: Paginated<ResourceRecord> = {
  data: [{ id: 1, title: "A-1" }],
  total: 1,
  perPage: 15,
  currentPage: 1,
  lastPage: 1,
  from: 1,
  to: 1,
};

function Harness({ query, onNavigate }: { query: ListQuery; onNavigate: (url: string) => void }) {
  // Same shape as ListEngine: the sort handler closes over the current query.
  const onSort = (field: string) => {
    const next = toggleSort({ sort: query.sort, dir: query.dir }, field);
    onNavigate(withParams("/admin/todos", buildListParams({ ...query, sort: next.sort, dir: next.dir, page: 1 })));
  };
  const { table, columnCount } = useServerTable({ columns, records, query, onSort, showCheckboxes: false });
  return <ListTable table={table} columnCount={columnCount} />;
}

function ColumnsHarness({ columns: cols, data }: { columns: ColumnSchema[]; data: ResourceRecord[] }) {
  const paginated: Paginated<ResourceRecord> = {
    data,
    total: data.length,
    perPage: 15,
    currentPage: 1,
    lastPage: 1,
    from: 1,
    to: data.length,
  };
  const { table, columnCount } = useServerTable({
    columns: cols,
    records: paginated,
    query: { page: 1, perPage: 15, filters: {} },
    onSort: () => {},
    showCheckboxes: false,
  });
  return <ListTable table={table} columnCount={columnCount} />;
}

describe("useServerTable column conditions", () => {
  it("renders a cell only when the column condition matches the record", () => {
    render(
      <ColumnsHarness
        columns={[
          { name: "title", label: "Title", type: "text" },
          { name: "secret", label: "Secret", type: "text", conditions: "is_active[1]" },
        ]}
        data={[
          { id: 1, title: "A", secret: "visible", is_active: 1 },
          { id: 2, title: "B", secret: "hidden", is_active: 0 },
        ]}
      />,
    );

    expect(screen.getByText("visible")).toBeInTheDocument();
    expect(screen.queryByText("hidden")).not.toBeInTheDocument();
    // The column itself stays: only the non-matching cell is empty.
    expect(screen.getByRole("columnheader", { name: "Secret" })).toBeInTheDocument();
  });

  it("supports several allowed values and map conditions", () => {
    render(
      <ColumnsHarness
        columns={[
          { name: "a", label: "A", type: "text", conditions: "status[draft,published]" },
          { name: "b", label: "B", type: "text", conditions: { is_active: 1, status: "published" } },
        ]}
        data={[
          { id: 1, a: "a-pub", b: "b-ok", status: "published", is_active: 1 },
          { id: 2, a: "a-arch", b: "b-no", status: "archived", is_active: 1 },
        ]}
      />,
    );

    expect(screen.getByText("a-pub")).toBeInTheDocument();
    expect(screen.queryByText("a-arch")).not.toBeInTheDocument();
    expect(screen.getByText("b-ok")).toBeInTheDocument();
    expect(screen.queryByText("b-no")).not.toBeInTheDocument();
  });

  it("keeps every cell when a column has no conditions", () => {
    render(
      <ColumnsHarness
        columns={[{ name: "title", label: "Title", type: "text" }]}
        data={[
          { id: 1, title: "one" },
          { id: 2, title: "two" },
        ]}
      />,
    );
    expect(screen.getByText("one")).toBeInTheDocument();
    expect(screen.getByText("two")).toBeInTheDocument();
  });
});

describe("useServerTable sorting", () => {
  it("sorts with the query as of the click, not the one captured when the columns were built", () => {
    const onNavigate = vi.fn();
    const { rerender } = render(<Harness query={{ page: 1, perPage: 15, filters: {} }} onNavigate={onNavigate} />);
    // A filter was applied in between: sort/dir did not change, filters and page did.
    rerender(<Harness query={{ page: 2, perPage: 15, filters: { q: "abc" } }} onNavigate={onNavigate} />);

    fireEvent.click(screen.getByRole("button", { name: /Title/ }));

    expect(onNavigate).toHaveBeenCalledTimes(1);
    const url = decodeURIComponent(onNavigate.mock.calls[0][0] as string);
    expect(url).toContain("filters[q]=abc");
    expect(url).toContain("sort=title");
    expect(url).toContain("dir=asc");
    // Sorting starts from page 1, and the filter page does not leak through.
    expect(url).toContain("page=1");
    expect(url).not.toContain("page=2");
  });

  it("shows the active sort direction and toggles it on click", () => {
    const onNavigate = vi.fn();
    render(
      <Harness query={{ page: 1, perPage: 15, filters: {}, sort: "title", dir: "asc" }} onNavigate={onNavigate} />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Title/ }));

    const url = decodeURIComponent(onNavigate.mock.calls[0][0] as string);
    expect(url).toContain("sort=title");
    expect(url).toContain("dir=desc");
  });
});
