/**
 * A sort header must navigate from the query as of the click, not the one
 * captured when the header was built.
 *
 * Scope note (W8-TEST-02): this test covers the ListEngine side - a rerender
 * with a fresh query must reach the click handler. A *full* revert of the wave
 * would also restore the old ListEngine, which rebuilt `columns` on every
 * render and thereby refreshed the header closures: no ListEngine-level test
 * can observe the stale closure in that state. The complementary guard for the
 * useServerTable memo (stable columns + stale onSort) lives in
 * useServerTable.test.tsx.
 */
import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { ListEngine } from "./ListEngine";
import type { ResourceSchema } from "@quaestor/spec";

const resource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  list: {
    columns: [
      { name: "id", label: "ID", type: "number", sortable: true },
      { name: "title", label: "Title", type: "text", sortable: true },
    ],
  },
};

const records = {
  data: [{ id: 1, title: "A-1" }],
  total: 1,
  perPage: 15,
  currentPage: 1,
  lastPage: 1,
  from: 1,
  to: 1,
};

describe("ListEngine sorting after other query changes", () => {
  it("keeps the active filter when a sort header is clicked", () => {
    const onNavigate = vi.fn();
    const { rerender } = render(
      <ListEngine
        resource={resource}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        onNavigate={onNavigate}
      />,
    );
    // A filter was applied in between (server round-trip): sort/dir are unchanged,
    // so only the fresh query keeps the filter in the next URL.
    rerender(
      <ListEngine
        resource={resource}
        records={records}
        query={{ page: 2, perPage: 15, filters: { is_done: true } }}
        baseUrl="/admin/todos"
        onNavigate={onNavigate}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Title/ }));

    expect(onNavigate).toHaveBeenCalledTimes(1);
    const url = decodeURIComponent(onNavigate.mock.calls[0][0] as string);
    expect(url).toContain("filters[is_done]=1");
    expect(url).toContain("sort=title");
    expect(url).toContain("dir=asc");
    // Sorting starts from page 1: the stale page must not leak through.
    expect(url).toContain("page=1");
    expect(url).not.toContain("page=2");
  });
});
