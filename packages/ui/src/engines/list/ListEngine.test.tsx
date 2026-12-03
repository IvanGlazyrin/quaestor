import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { ListEngine } from "./ListEngine";
import type { ResourceSchema } from "@quaestor/spec";

const resource: ResourceSchema = {
  resource: "sensors",
  table: "sensors",
  label: "Датчики",
  list: {
    searchable: ["serial"],
    columns: [
      { name: "id", label: "ID", type: "number", sortable: true },
      { name: "serial", label: "Серийный номер", type: "text", sortable: true },
      { name: "farm.name", label: "Ферма", type: "relation" },
      { name: "is_active", label: "Активен", type: "switch" },
    ],
    filters: [{ name: "is_active", label: "Только активные", type: "checkbox" }],
  },
};

const records = {
  data: [
    { id: 1, serial: "A-1", is_active: true, farm: { name: "Farm One" } },
    { id: 2, serial: "B-2", is_active: false, farm: { name: "Farm Two" } },
  ],
  total: 2,
  perPage: 15,
  currentPage: 1,
  lastPage: 1,
  from: 1,
  to: 2,
};

describe("ListEngine (mock data)", () => {
  it("renders columns, relation dot-path, filters, pagination", () => {
    render(
      <ListEngine
        resource={resource}
        records={records}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/sensors"
        mock
      />,
    );
    expect(screen.getByText("Серийный номер")).toBeInTheDocument();
    expect(screen.getByText("A-1")).toBeInTheDocument();
    expect(screen.getByText("Farm One")).toBeInTheDocument();
    expect(screen.getByText("Только активные")).toBeInTheDocument();
    expect(screen.getByText(/из 2/)).toBeInTheDocument();
  });
});
