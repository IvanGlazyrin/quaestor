import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { toast } from "sonner";
import { AppLayout } from "./layout/AppLayout";
import { FormEngine } from "./engines/form/FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

describe("AppLayout flash & FormEngine RelationManager wiring", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("displays flash success and error via sonner toast", async () => {
    const okSpy = vi.spyOn(toast, "success");
    const errSpy = vi.spyOn(toast, "error");
    render(
      <AppLayout flash={{ success: "Сохранено", error: "Ошибка" }}>
        <div>body</div>
      </AppLayout>,
    );
    await waitFor(() => {
      expect(okSpy).toHaveBeenCalledWith("Сохранено");
      expect(errSpy).toHaveBeenCalledWith("Ошибка");
    });
  });

  it("forwards relationManagers data and callbacks into RelationManager", async () => {
    const onCreate = vi.fn();
    const onDelete = vi.fn();
    const res: ResourceSchema = {
      resource: "todos",
      table: "todos",
      label: "Todos",
      form: {
        fields: {
          sensors: {
            label: "Sensors",
            type: "relation",
            relation: "sensors",
            relationManager: { kind: "hasMany", allowCreate: true },
          },
        },
      },
    };
    render(
      <FormEngine
        resource={res}
        mode="edit"
        submitUrl="/admin/todos/1"
        baseUrl="/admin/todos"
        onSubmit={() => {}}
        relationManagers={{
          sensors: {
            attached: [{ id: 10, name: "Sensor A" }],
            available: [{ value: 11, label: "Sensor B" }],
          },
        }}
        onRelationCreate={onCreate}
        onRelationDelete={onDelete}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Управлять связями" }));
    expect(screen.getByText("Sensor A")).toBeInTheDocument();

    fireEvent.change(screen.getByPlaceholderText("Название"), { target: { value: "Sensor C" } });
    fireEvent.click(screen.getByRole("button", { name: /Создать/ }));
    expect(onCreate).toHaveBeenCalledWith("sensors", { name: "Sensor C" });

    fireEvent.click(screen.getByRole("button", { name: "Удалить" }));
    const confirm = await screen.findByRole("alertdialog");
    fireEvent.click(within(confirm).getByRole("button", { name: "Удалить" }));
    await waitFor(() => expect(onDelete).toHaveBeenCalledWith("sensors", 10));
  });
});
