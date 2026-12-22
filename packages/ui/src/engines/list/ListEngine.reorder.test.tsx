import { describe, it, expect, vi, beforeEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { toast } from "sonner";
import { ListEngine } from "./ListEngine";
import type { ResourceSchema } from "@quaestor/spec";

const fetchMock = vi.fn();

const resource: ResourceSchema = {
  resource: "sheds",
  table: "sheds",
  label: "Sheds",
  list: {
    reorder: true,
    columns: [
      { name: "id", label: "ID", type: "number" },
      { name: "name", label: "Name", type: "text" },
    ],
  },
};

const records = {
  data: [
    { id: 1, name: "A-1" },
    { id: 2, name: "B-2" },
  ],
  total: 2,
  perPage: 15,
  currentPage: 1,
  lastPage: 1,
  from: 1,
  to: 2,
};

function renderList(overrides: Partial<React.ComponentProps<typeof ListEngine>> = {}) {
  return render(
    <ListEngine
      resource={resource}
      records={records}
      query={{ page: 1, perPage: 15, filters: {} }}
      baseUrl="/admin/sheds"
      {...overrides}
    />,
  );
}

/** Names in the order the table body currently shows them. */
function renderedNames(): string[] {
  return Array.from(document.querySelectorAll("tbody tr")).map((row) => row.textContent ?? "");
}

beforeEach(() => {
  fetchMock.mockReset();
  fetchMock.mockResolvedValue({ ok: true, json: async () => ({ ok: true }) });
  vi.stubGlobal("fetch", fetchMock);
});

describe("ListEngine reorder controls", () => {
  it("shows up/down controls when list.reorder is enabled", () => {
    renderList();
    expect(screen.getAllByRole("button", { name: "Вверх" })).toHaveLength(2);
    expect(screen.getAllByRole("button", { name: "Вниз" })).toHaveLength(2);
    // First row cannot move up, last row cannot move down.
    expect(screen.getAllByRole("button", { name: "Вверх" })[0]).toBeDisabled();
    expect(screen.getAllByRole("button", { name: "Вниз" })[1]).toBeDisabled();
  });

  it("hides the controls without list.reorder", () => {
    renderList({ resource: { ...resource, list: { ...resource.list, reorder: undefined } } });
    expect(screen.queryByRole("button", { name: "Вверх" })).not.toBeInTheDocument();
  });

  it("hides the controls when the user cannot update", () => {
    renderList({ canUpdate: false });
    expect(screen.queryByRole("button", { name: "Вверх" })).not.toBeInTheDocument();
  });

  it("posts the new id order and moves the row optimistically", async () => {
    renderList();
    expect(renderedNames()[0]).toContain("A-1");

    fireEvent.click(screen.getAllByRole("button", { name: "Вниз" })[0]);

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/admin/sheds/reorder");
    expect(init.method).toBe("POST");
    expect(JSON.parse(String(init.body))).toEqual({ ids: ["2", "1"] });
    expect((init.headers as Record<string, string>)["Content-Type"]).toBe("application/json");

    await waitFor(() => expect(renderedNames()[0]).toContain("B-2"));
    expect(renderedNames()[1]).toContain("A-1");
  });

  it("reverts the optimistic order and reports a failed request", async () => {
    const errorSpy = vi.spyOn(toast, "error");
    fetchMock.mockResolvedValue({ ok: false, status: 500, json: async () => ({ ok: false }) });
    renderList();

    fireEvent.click(screen.getAllByRole("button", { name: "Вниз" })[0]);

    await waitFor(() => expect(errorSpy).toHaveBeenCalled());
    expect(renderedNames()[0]).toContain("A-1");
    expect(renderedNames()[1]).toContain("B-2");
    errorSpy.mockRestore();
  });

  it("disables the controls while the request is pending", async () => {
    let resolveFetch!: (value: unknown) => void;
    fetchMock.mockReturnValue(new Promise((resolve) => (resolveFetch = resolve)));
    renderList();

    fireEvent.click(screen.getAllByRole("button", { name: "Вниз" })[0]);
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(screen.getAllByRole("button", { name: "Вниз" })[0]).toBeDisabled();

    resolveFetch({ ok: true, json: async () => ({ ok: true }) });
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Вниз" })[0]).not.toBeDisabled());
  });

  it("moves the row up and posts the swapped order", async () => {
    renderList();
    expect(renderedNames()[1]).toContain("B-2");

    fireEvent.click(screen.getAllByRole("button", { name: "Вверх" })[1]);

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(JSON.parse(String(init.body))).toEqual({ ids: ["2", "1"] });
    await waitFor(() => expect(renderedNames()[0]).toContain("B-2"));
    expect(renderedNames()[1]).toContain("A-1");
  });

  it("drops the optimistic order when the record set changes", async () => {
    const view = renderList();
    fireEvent.click(screen.getAllByRole("button", { name: "Вниз" })[0]);
    await waitFor(() => expect(renderedNames()[0]).toContain("B-2"));

    // Another page/filter: the override covers different ids and must not leak.
    view.rerender(
      <ListEngine
        resource={resource}
        records={{
          ...records,
          data: [
            { id: 3, name: "C-3" },
            { id: 4, name: "D-4" },
          ],
        }}
        query={{ page: 2, perPage: 15, filters: {} }}
        baseUrl="/admin/sheds"
      />,
    );
    expect(renderedNames()[0]).toContain("C-3");
    expect(renderedNames()[1]).toContain("D-4");
  });

  it("ignores a second click while the first request is pending", async () => {
    fetchMock.mockReturnValue(new Promise(() => {}));
    renderList();

    fireEvent.click(screen.getAllByRole("button", { name: "Вниз" })[0]);
    // The other row's arrow is disabled too: no second request, no race.
    fireEvent.click(screen.getAllByRole("button", { name: "Вниз" })[1]);
    fireEvent.click(screen.getAllByRole("button", { name: "Вверх" })[1]);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(JSON.parse(String((fetchMock.mock.calls[0] as [string, RequestInit])[1].body))).toEqual({ ids: ["2", "1"] });
  });

  it("reorders locally without a request in mock mode", () => {
    renderList({ mock: true });
    fireEvent.click(screen.getAllByRole("button", { name: "Вниз" })[0]);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(renderedNames()[0]).toContain("B-2");
    expect(renderedNames()[1]).toContain("A-1");
  });

  it("does not open the row when an arrow is clicked", () => {
    const onNavigate = vi.fn();
    renderList({ onNavigate });

    fireEvent.click(screen.getAllByRole("button", { name: "Вниз" })[0]);
    expect(onNavigate).not.toHaveBeenCalled();

    // The row itself still navigates (proves the test observes the click).
    fireEvent.click(screen.getByText("A-1"));
    expect(onNavigate).toHaveBeenCalledWith("/admin/sheds/1/edit");
  });

  it("hides the controls without the manage permission, even when update is granted", () => {
    renderList({ canManage: false, canUpdate: true });
    expect(screen.queryByRole("button", { name: "Вверх" })).not.toBeInTheDocument();
  });

  it("hides the controls when the list is sorted by another column", () => {
    const view = renderList({ query: { page: 1, perPage: 15, filters: {}, sort: "name", dir: "asc" } });
    expect(screen.queryByRole("button", { name: "Вверх" })).not.toBeInTheDocument();

    view.rerender(
      <ListEngine
        resource={resource}
        records={records}
        query={{ page: 1, perPage: 15, filters: {}, sort: "sort_order", dir: "asc" }}
        baseUrl="/admin/sheds"
      />,
    );
    expect(screen.getAllByRole("button", { name: "Вверх" })).toHaveLength(2);
  });
});
