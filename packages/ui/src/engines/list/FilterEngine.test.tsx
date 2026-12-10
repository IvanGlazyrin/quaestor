import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { FilterEngine } from "./FilterEngine";
import type { FilterSchema } from "@quaestor/spec";

const filters: FilterSchema[] = [
  { name: "period", label: "Период", type: "daterange" },
  { name: "qty", label: "Количество", type: "number" },
  {
    name: "meta",
    label: "Метаданные",
    type: "group",
    filters: [
      { name: "code", label: "Код", type: "text" },
      { name: "state", label: "Статус", type: "select", options: ["open", "done"] },
    ],
  },
];

describe("FilterEngine", () => {
  it("renders daterange, number and nested group filters", () => {
    render(<FilterEngine filters={filters} value={{}} onChange={() => {}} />);
    expect(screen.getByLabelText("Период: с")).toHaveAttribute("type", "date");
    expect(screen.getByLabelText("Период: по")).toHaveAttribute("type", "date");
    expect(screen.getByRole("spinbutton")).toBeInTheDocument();
    expect(screen.getByText("Метаданные")).toBeInTheDocument();
    expect(screen.getByText("Код")).toBeInTheDocument();
    expect(screen.getByText("Статус")).toBeInTheDocument();
  });

  it("emits number values", () => {
    const onChange = vi.fn();
    render(<FilterEngine filters={filters} value={{}} onChange={onChange} />);
    fireEvent.change(screen.getByRole("spinbutton"), { target: { value: "5" } });
    expect(onChange).toHaveBeenCalledWith({ qty: "5" });
  });

  it("emits a from|to date range object and clears it when both are empty", () => {
    const onChange = vi.fn();
    const { rerender } = render(<FilterEngine filters={filters} value={{}} onChange={onChange} />);
    fireEvent.change(screen.getByLabelText("Период: с"), { target: { value: "2024-01-01" } });
    expect(onChange).toHaveBeenCalledWith({ period: { from: "2024-01-01", to: "" } });
    expect(onChange).toHaveBeenCalledTimes(1);

    rerender(<FilterEngine filters={filters} value={{ period: { from: "2024-01-01", to: "" } }} onChange={onChange} />);
    fireEvent.change(screen.getByLabelText("Период: по"), { target: { value: "2024-01-31" } });
    expect(onChange).toHaveBeenLastCalledWith({ period: { from: "2024-01-01", to: "2024-01-31" } });

    onChange.mockClear();
    rerender(<FilterEngine filters={filters} value={{ period: { from: "2024-01-01", to: "" } }} onChange={onChange} />);
    fireEvent.change(screen.getByLabelText("Период: с"), { target: { value: "" } });
    expect(onChange).toHaveBeenCalledWith({});
  });
});
