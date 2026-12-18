import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { FormEngine } from "./FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

const resource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      serial: { label: "Серийный номер", type: "text", span: "left", rules: "required|max:64" },
    },
    tabs: {
      Настройки: {
        calibration: {
          label: "Калибровка",
          type: "repeater",
          form: { key: { type: "text" }, value: { type: "number" } },
        },
      },
    },
    secondaryTabs: {
      Статус: {
        is_active: { label: "Активен", type: "switch", default: true },
      },
    },
  },
};

describe("FormEngine (mock data)", () => {
  it("renders fields, tabs, secondaryTabs, repeater + submit", () => {
    render(
      <FormEngine
        resource={resource}
        mode="create"
        submitUrl="/admin/todos"
        baseUrl="/admin/todos"
        onSubmit={() => {}}
      />,
    );
    expect(screen.getByText("Серийный номер")).toBeInTheDocument();
    expect(screen.getByText("Настройки")).toBeInTheDocument();
    expect(screen.getByText("Калибровка")).toBeInTheDocument();
    expect(screen.getAllByText("Статус").length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: /Создать/ })).toBeInTheDocument();
  });

  it("renders the submit bar after secondary-tab content so mobile stacking keeps it last", () => {
    render(
      <FormEngine
        resource={resource}
        mode="create"
        submitUrl="/admin/todos"
        baseUrl="/admin/todos"
        onSubmit={() => {}}
      />,
    );
    const submit = screen.getByRole("button", { name: /Создать/ });
    const secondaryTab = screen.getByRole("tab", { name: "Статус" });
    // DOCUMENT_POSITION_FOLLOWING on the submit button means the secondary content comes first.
    expect(secondaryTab.compareDocumentPosition(submit) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});
