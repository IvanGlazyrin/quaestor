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
