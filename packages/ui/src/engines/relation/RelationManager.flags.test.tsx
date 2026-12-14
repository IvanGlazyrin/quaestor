import { afterEach, describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { toast } from "sonner";
import { RelationManager } from "./RelationManager";
import type { RelationManagerSchema } from "@quaestor/spec";

const base: RelationManagerSchema = { kind: "morphToMany", columns: [{ name: "name" }] };

function renderManager(schema: RelationManagerSchema) {
  return render(
    <RelationManager
      schema={schema}
      relation="tags"
      attached={[{ id: 1, name: "Tag" }]}
      available={[{ value: 2, label: "Other" }]}
      onAttach={vi.fn()}
      onDetach={vi.fn()}
      onDelete={vi.fn()}
    />,
  );
}

describe("RelationManager flags", () => {
  it("offers attach and detach for morphToMany", () => {
    renderManager(base);
    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    expect(screen.getByRole("button", { name: "Привязать" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Отвязать" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Удалить" })).toBeInTheDocument();
  });

  it("hides detach and delete when allowDetach is false", () => {
    renderManager({ ...base, allowDetach: false });
    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    expect(screen.queryByRole("button", { name: "Отвязать" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Удалить" })).not.toBeInTheDocument();
  });
});

describe("RelationManager async failures", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("surfaces a failed attach with an error toast instead of an unhandled rejection", async () => {
    const errorSpy = vi.spyOn(toast, "error");
    const onAttach = vi.fn(() => Promise.reject(new Error("attach failed")));
    render(
      <RelationManager
        schema={base}
        relation="tags"
        attached={[]}
        available={[{ value: 2, label: "Other" }]}
        onAttach={onAttach}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.keyDown(screen.getByRole("combobox"), { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: "Other" }));
    fireEvent.click(screen.getByRole("button", { name: "Привязать" }));

    await waitFor(() => expect(errorSpy).toHaveBeenCalledWith("Не удалось обновить связи"));
  });

  it("surfaces a failed detach with an error toast instead of an unhandled rejection", async () => {
    const errorSpy = vi.spyOn(toast, "error");
    const onDetach = vi.fn(() => Promise.reject(new Error("detach failed")));
    render(
      <RelationManager
        schema={base}
        relation="tags"
        attached={[{ id: 1, name: "Tag" }]}
        onDetach={onDetach}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.click(screen.getByRole("button", { name: "Отвязать" }));

    await waitFor(() => expect(errorSpy).toHaveBeenCalledWith("Не удалось обновить связи"));
  });

  it("surfaces a failed delete with an error toast instead of an unhandled rejection", async () => {
    const errorSpy = vi.spyOn(toast, "error");
    const onDelete = vi.fn(() => Promise.reject(new Error("delete failed")));
    render(
      <RelationManager
        schema={base}
        relation="tags"
        attached={[{ id: 1, name: "Tag" }]}
        onDelete={onDelete}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.click(screen.getByRole("button", { name: "Удалить" }));

    await waitFor(() => expect(errorSpy).toHaveBeenCalledWith("Не удалось обновить связи"));
  });

  it("surfaces a failed create with an error toast instead of an unhandled rejection", async () => {
    const errorSpy = vi.spyOn(toast, "error");
    const onCreate = vi.fn(() => Promise.reject(new Error("create failed")));
    render(
      <RelationManager
        schema={base}
        relation="tags"
        attached={[]}
        onCreate={onCreate}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.change(screen.getByPlaceholderText("Название"), { target: { value: "Broken tag" } });
    fireEvent.click(screen.getByRole("button", { name: /Создать/ }));

    await waitFor(() => expect(errorSpy).toHaveBeenCalledWith("Не удалось обновить связи"));
  });

  it("surfaces a failed pivot save with an error toast and keeps the dialog open", async () => {
    const errorSpy = vi.spyOn(toast, "error");
    const onUpdatePivot = vi.fn(() => Promise.reject(new Error("save failed")));
    render(
      <RelationManager
        schema={{ ...base, pivotFields: [{ name: "role", type: "text", label: "Role" }] }}
        relation="tags"
        attached={[{ id: 1, name: "Tag", _pivot: { role: "lead" } }]}
        onUpdatePivot={onUpdatePivot}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.click(screen.getByRole("button", { name: "Изменить pivot-поля" }));
    fireEvent.click(screen.getByRole("button", { name: "Сохранить" }));

    await waitFor(() => expect(errorSpy).toHaveBeenCalledWith("Не удалось обновить связи"));
    expect(screen.getByText("Pivot-поля")).toBeInTheDocument();
  });
});
