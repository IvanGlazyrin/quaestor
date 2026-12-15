import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { ListEngine } from "./ListEngine";
import type { ResourceSchema } from "@quaestor/spec";

const { post } = vi.hoisted(() => ({ post: vi.fn() }));
vi.mock("@inertiajs/react", () => ({ router: { post, visit: vi.fn() } }));

interface VisitOptions {
  onSuccess?: () => void;
  onError?: (errors: Record<string, string>) => void;
}

const resource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  list: {
    columns: [{ name: "id", label: "ID", type: "number" }],
    filters: [],
  },
};

const records = {
  data: [{ id: 1 }, { id: 2 }],
  total: 2,
  perPage: 15,
  currentPage: 1,
  lastPage: 1,
  from: 1,
  to: 2,
};

function renderList(onBulkDelete: (ids: Array<string | number>) => Promise<void>) {
  return render(
    <ListEngine
      resource={resource}
      records={records}
      query={{ page: 1, perPage: 15, filters: {} }}
      baseUrl="/admin/todos"
      mock
      onBulkDelete={onBulkDelete}
    />,
  );
}

async function selectFirstRowAndConfirm() {
  fireEvent.click(screen.getAllByRole("checkbox", { name: "Выбрать строку" })[0]);
  fireEvent.click(screen.getByRole("button", { name: /Удалить выбранные/ }));
  const dialog = await screen.findByRole("alertdialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Удалить" }));
  return dialog;
}

describe("ListEngine bulk delete selection", () => {
  it("keeps the selection and dialog when the delete fails, clears both on success", async () => {
    const onBulkDelete = vi
      .fn<(ids: Array<string | number>) => Promise<void>>()
      .mockRejectedValueOnce(new Error("500"))
      .mockResolvedValueOnce(undefined);
    renderList(onBulkDelete);

    const dialog = await selectFirstRowAndConfirm();

    // Failure: selection survives, dialog stays open for a retry.
    await waitFor(() => expect(within(dialog).getByRole("button", { name: /Удалить/ })).not.toBeDisabled());
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    // The table is aria-hidden behind the modal, so read the row state directly.
    expect(document.querySelector('tr[data-state="selected"]')).not.toBeNull();
    expect(onBulkDelete).toHaveBeenCalledWith([1]);

    // Retry succeeds: dialog closes and the selection is cleared.
    fireEvent.click(within(dialog).getByRole("button", { name: /Удалить/ }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    expect(screen.getAllByRole("checkbox", { name: "Выбрать строку" })[0]).not.toBeChecked();
    expect(onBulkDelete).toHaveBeenCalledTimes(2);
  });

  it("keeps the dialog and selection when the default Inertia delete fails, clears them on success", async () => {
    post.mockImplementation((_url: string, _data: unknown, options: VisitOptions) => options.onError?.({}));
    render(
      <ListEngine
        resource={resource}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
      />,
    );

    const dialog = await selectFirstRowAndConfirm();
    // Failure: the visit rejected, so the dialog stays open and the selection survives.
    await waitFor(() => expect(within(dialog).getByRole("button", { name: /Удалить/ })).not.toBeDisabled());
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    expect(document.querySelector('tr[data-state="selected"]')).not.toBeNull();
    expect(post).toHaveBeenCalledWith("/admin/todos/bulk-delete", { ids: [1] }, expect.anything());

    // Retry succeeds: dialog closes and the selection is cleared.
    post.mockImplementation((_url: string, _data: unknown, options: VisitOptions) => options.onSuccess?.());
    fireEvent.click(within(dialog).getByRole("button", { name: /Удалить/ }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    expect(screen.getAllByRole("checkbox", { name: "Выбрать строку" })[0]).not.toBeChecked();
  });
});
