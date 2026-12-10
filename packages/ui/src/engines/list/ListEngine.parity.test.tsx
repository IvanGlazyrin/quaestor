import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { ListEngine } from "./ListEngine";
import type { ResourceSchema } from "@quaestor/spec";

const records = {
  data: [{ id: 1, serial: "A-1", price: 10 }],
  total: 1,
  perPage: 15,
  currentPage: 1,
  lastPage: 1,
  from: 1,
  to: 1,
};

function makeResource(overrides: ResourceSchema["list"] = {}): ResourceSchema {
  return {
    resource: "todos",
    table: "todos",
    label: "Todos",
    list: {
      columns: [
        { name: "id", label: "ID", type: "number", sortable: true },
        { name: "serial", label: "Серийный номер", type: "text", sortable: true },
        { name: "secret", label: "Секретное поле", invisible: true },
      ],
      perPageOptions: [10, 25, 50],
      noRecordsMessage: "Записей пока нет",
      ...overrides,
    },
  };
}

describe("ListEngine October list options", () => {
  it("hides invisible columns and honors showCheckboxes/showSorting/perPageOptions", () => {
    render(
      <ListEngine
        resource={makeResource({ showCheckboxes: false, showSorting: false })}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        mock
      />,
    );
    expect(screen.queryByText("Секретное поле")).not.toBeInTheDocument();
    expect(screen.queryAllByRole("checkbox")).toHaveLength(0);
    expect(screen.queryByRole("button", { name: /Серийный номер/ })).not.toBeInTheDocument();
    expect(screen.getByText("На странице")).toBeInTheDocument();
  });

  it("keeps checkboxes and sorting by default", () => {
    render(
      <ListEngine
        resource={makeResource()}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        mock
      />,
    );
    expect(screen.getAllByRole("checkbox").length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: /Серийный номер/ })).toBeInTheDocument();
    expect(screen.getByText("На странице")).toBeInTheDocument();
  });

  it("renders noRecordsMessage for an empty page", () => {
    render(
      <ListEngine
        resource={makeResource()}
        records={{ ...records, data: [], total: 0, from: 0, to: 0 }}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        mock
      />,
    );
    expect(screen.getByText("Записей пока нет")).toBeInTheDocument();
  });

  it("clicking a row follows recordUrl resolved against adminUrl", () => {
    const onNavigate = vi.fn();
    render(
      <ListEngine
        resource={makeResource({ recordUrl: "todos/todo/update/:id" })}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        adminUrl="/admin"
        onNavigate={onNavigate}
      />,
    );
    fireEvent.click(screen.getByText("A-1"));
    expect(onNavigate).toHaveBeenCalledWith("/admin/todos/todo/update/1");
  });

  it("does not navigate on row click unless recordUrl or rowClickToEdit is set", () => {
    const onNavigate = vi.fn();
    render(
      <ListEngine
        resource={makeResource()}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        canUpdate
        onNavigate={onNavigate}
      />,
    );
    fireEvent.click(screen.getByText("A-1"));
    expect(onNavigate).not.toHaveBeenCalled();
  });

  it("hides create when canCreate is false and shows it otherwise", () => {
    const { rerender } = render(
      <ListEngine
        resource={makeResource()}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        canCreate={false}
        mock
      />,
    );
    expect(screen.queryByRole("button", { name: /Создать/ })).not.toBeInTheDocument();

    rerender(
      <ListEngine
        resource={makeResource()}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        canCreate
        mock
      />,
    );
    expect(screen.getByRole("button", { name: /Создать/ })).toBeInTheDocument();
  });

  it("dispatches a custom event for expression-style recordOnClick", () => {
    const onNavigate = vi.fn();
    const listener = vi.fn();
    window.addEventListener("quaestor:record-click", listener);
    render(
      <ListEngine
        resource={makeResource({ recordOnClick: "console.log(record.id)" })}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        onNavigate={onNavigate}
      />,
    );
    fireEvent.click(screen.getByText("A-1"));
    expect(onNavigate).not.toHaveBeenCalled();
    expect(listener).toHaveBeenCalled();
    const detail = (listener.mock.calls[0][0] as CustomEvent).detail;
    expect(detail.expression).toBe("console.log(record.id)");
    expect(detail.record.id).toBe(1);
    window.removeEventListener("quaestor:record-click", listener);
  });

  it("fires import/export handlers when the list enables them", () => {
    const onExport = vi.fn();
    const onImportFile = vi.fn();
    const { container } = render(
      <ListEngine
        resource={makeResource({ exportable: true, importable: true })}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
        mock
        onExport={onExport}
        onImportFile={onImportFile}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Экспорт CSV/ }));
    expect(onExport).toHaveBeenCalledTimes(1);

    const input = container.querySelector('input[type="file"]') as HTMLInputElement;
    fireEvent.change(input, { target: { files: [new File(["title"], "rows.csv", { type: "text/csv" })] } });
    expect(onImportFile).toHaveBeenCalledTimes(1);
  });
});
