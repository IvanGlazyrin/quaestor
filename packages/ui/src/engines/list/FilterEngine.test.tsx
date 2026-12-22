import { describe, it, expect, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { I18nProvider } from "@/lib/i18n";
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

  it("emits number values after the debounce", () => {
    vi.useFakeTimers();
    try {
      const onChange = vi.fn();
      render(<FilterEngine filters={filters} value={{}} onChange={onChange} />);
      fireEvent.change(screen.getByRole("spinbutton"), { target: { value: "5" } });
      expect(onChange).not.toHaveBeenCalled();
      act(() => vi.advanceTimersByTime(300));
      expect(onChange).toHaveBeenCalledWith({ qty: "5" });
    } finally {
      vi.useRealTimers();
    }
  });

  it("debounces text typing into a single change", () => {
    vi.useFakeTimers();
    try {
      const onChange = vi.fn();
      const textFilters: FilterSchema[] = [{ name: "q", label: "Поиск", type: "text" }];
      render(<FilterEngine filters={textFilters} value={{}} onChange={onChange} />);
      const input = screen.getByRole("textbox");
      fireEvent.change(input, { target: { value: "a" } });
      fireEvent.change(input, { target: { value: "ab" } });
      fireEvent.change(input, { target: { value: "abc" } });
      expect(onChange).not.toHaveBeenCalled();
      act(() => vi.advanceTimersByTime(299));
      expect(onChange).not.toHaveBeenCalled();
      act(() => vi.advanceTimersByTime(1));
      expect(onChange).toHaveBeenCalledTimes(1);
      expect(onChange).toHaveBeenCalledWith({ q: "abc" });
    } finally {
      vi.useRealTimers();
    }
  });

  it("applies text input immediately on Enter and on blur", () => {
    vi.useFakeTimers();
    try {
      const onChange = vi.fn();
      const textFilters: FilterSchema[] = [{ name: "q", label: "Поиск", type: "text" }];
      render(<FilterEngine filters={textFilters} value={{}} onChange={onChange} />);
      const input = screen.getByRole("textbox");
      fireEvent.change(input, { target: { value: "abc" } });
      fireEvent.keyDown(input, { key: "Enter" });
      expect(onChange).toHaveBeenCalledTimes(1);
      expect(onChange).toHaveBeenCalledWith({ q: "abc" });

      fireEvent.change(input, { target: { value: "abcd" } });
      fireEvent.blur(input);
      expect(onChange).toHaveBeenCalledTimes(2);
      expect(onChange).toHaveBeenLastCalledWith({ q: "abcd" });
      // The flushed debounce must not fire a second time.
      act(() => vi.advanceTimersByTime(300));
      expect(onChange).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it("shows a pending hint while the debounce is running", () => {
    vi.useFakeTimers();
    try {
      const textFilters: FilterSchema[] = [{ name: "q", label: "Поиск", type: "text" }];
      render(<FilterEngine filters={textFilters} value={{}} onChange={() => {}} />);
      expect(screen.queryByRole("status")).not.toBeInTheDocument();
      fireEvent.change(screen.getByRole("textbox"), { target: { value: "a" } });
      expect(screen.getByRole("status")).toBeInTheDocument();
      act(() => vi.advanceTimersByTime(300));
      expect(screen.queryByRole("status")).not.toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it("applies date and checkbox filters immediately", () => {
    const onChange = vi.fn();
    const { rerender } = render(
      <FilterEngine filters={[{ name: "day", label: "День", type: "date" }]} value={{}} onChange={onChange} />,
    );
    fireEvent.change(screen.getByLabelText("День"), { target: { value: "2024-05-01" } });
    expect(onChange).toHaveBeenCalledWith({ day: "2024-05-01" });
    expect(onChange).toHaveBeenCalledTimes(1);

    onChange.mockClear();
    rerender(
      <FilterEngine
        filters={[{ name: "active", label: "Активен", type: "checkbox" }]}
        value={{}}
        onChange={onChange}
      />,
    );
    fireEvent.click(screen.getByRole("checkbox"));
    expect(onChange).toHaveBeenCalledWith({ active: true });
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it("absorbs a pending text draft when a sibling filter changes immediately", () => {
    vi.useFakeTimers();
    try {
      const onChange = vi.fn();
      const mixed: FilterSchema[] = [
        { name: "q", label: "Поиск", type: "text" },
        { name: "active", label: "Активен", type: "checkbox" },
      ];
      render(<FilterEngine filters={mixed} value={{}} onChange={onChange} />);
      fireEvent.change(screen.getByRole("textbox"), { target: { value: "abc" } });
      fireEvent.click(screen.getByRole("checkbox"));
      expect(onChange).toHaveBeenCalledTimes(1);
      expect(onChange).toHaveBeenCalledWith({ q: "abc", active: true });
      // The absorbed draft must not fire a second navigation.
      act(() => vi.advanceTimersByTime(300));
      expect(onChange).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("displays array, string and object daterange shapes", () => {
    const rangeFilters: FilterSchema[] = [{ name: "period", label: "Период", type: "daterange" }];
    const { rerender } = render(
      <FilterEngine filters={rangeFilters} value={{ period: ["2024-01-01", "2024-01-31"] }} onChange={() => {}} />,
    );
    expect(screen.getByLabelText("Период: с")).toHaveValue("2024-01-01");
    expect(screen.getByLabelText("Период: по")).toHaveValue("2024-01-31");

    rerender(<FilterEngine filters={rangeFilters} value={{ period: "2024-02-01|2024-02-29" }} onChange={() => {}} />);
    expect(screen.getByLabelText("Период: с")).toHaveValue("2024-02-01");
    expect(screen.getByLabelText("Период: по")).toHaveValue("2024-02-29");

    rerender(
      <FilterEngine
        filters={rangeFilters}
        value={{ period: { from: "2024-03-01", to: "2024-03-31" } }}
        onChange={() => {}}
      />,
    );
    expect(screen.getByLabelText("Период: с")).toHaveValue("2024-03-01");
    expect(screen.getByLabelText("Период: по")).toHaveValue("2024-03-31");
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

  it("clears select and relation filters back to all", async () => {
    const onChange = vi.fn();
    const selectFilters: FilterSchema[] = [
      { name: "state", label: "Статус", type: "select", options: ["open", "done"] },
      { name: "owner", label: "Владелец", type: "relation" },
    ];
    const view = (value: Record<string, unknown>) => (
      <FilterEngine
        filters={selectFilters}
        value={value}
        relationOptions={{ owner: [{ value: 7, label: "Семён" }] }}
        onChange={onChange}
      />
    );
    const { rerender } = render(view({ state: "open", owner: 7 }));

    const [state, owner] = screen.getAllByRole("combobox");
    fireEvent.keyDown(state!, { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: "Все" }));
    expect(onChange).toHaveBeenCalledWith({ owner: 7 });

    // Controlled parent: apply the emitted value before the next interaction.
    rerender(view({ owner: 7 }));
    fireEvent.keyDown(owner!, { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: "Все" }));
    expect(onChange).toHaveBeenLastCalledWith({});
  });

  it("gives every control an accessible name and localizes the pending hint (F06/R16)", () => {
    vi.useFakeTimers();
    try {
      const namedFilters: FilterSchema[] = [
        { name: "q", label: "Search", type: "text" },
        { name: "active", label: "Active", type: "checkbox" },
        { name: "visible", label: "Visible", type: "switch" },
        { name: "state", label: "Status", type: "select", options: ["open"] },
        { name: "owner", label: "Owner", type: "relation" },
        { name: "period", label: "Period", type: "daterange" },
      ];
      const { container } = render(
        <I18nProvider locale="en">
          <FilterEngine filters={namedFilters} value={{}} onChange={() => {}} />
        </I18nProvider>,
      );
      expect(screen.getByRole("textbox", { name: "Search" })).toBeInTheDocument();
      expect(screen.getByRole("checkbox", { name: "Active" })).toBeInTheDocument();
      expect(screen.getByRole("switch", { name: "Visible" })).toBeInTheDocument();
      expect(screen.getByRole("combobox", { name: "Status" })).toBeInTheDocument();
      expect(screen.getByRole("combobox", { name: "Owner" })).toBeInTheDocument();
      expect(screen.getByLabelText("Period: from")).toHaveAttribute("type", "date");
      expect(screen.getByLabelText("Period: to")).toHaveAttribute("type", "date");

      fireEvent.change(screen.getByRole("textbox"), { target: { value: "a" } });
      expect(screen.getByRole("status")).toHaveTextContent("Applying…");
      expect(container.textContent).not.toMatch(/[А-Яа-яЁё]/);
    } finally {
      vi.useRealTimers();
    }
  });

  it("pairs visible labels with their controls via htmlFor/id (N3)", async () => {
    const user = userEvent.setup();
    render(
      <FilterEngine
        filters={[
          { name: "q", label: "Поиск", type: "text" },
          { name: "period", label: "Период", type: "daterange" },
        ]}
        value={{}}
        onChange={() => {}}
      />,
    );
    const textbox = screen.getByRole("textbox");
    await user.click(screen.getByText("Поиск"));
    expect(textbox).toHaveFocus();

    // daterange labels the from/to inputs through the first one.
    const from = screen.getByLabelText("Период: с");
    await user.click(screen.getByText("Период"));
    expect(from).toHaveFocus();
  });

  it("labels nested filter groups with their heading (N3)", () => {
    render(
      <FilterEngine
        filters={[
          {
            name: "meta",
            label: "Метаданные",
            type: "group",
            filters: [{ name: "code", label: "Код", type: "text" }],
          },
        ]}
        value={{}}
        onChange={() => {}}
      />,
    );
    const group = screen.getByRole("group", { name: "Метаданные" });
    expect(group).toHaveAttribute("aria-labelledby");
    expect(group).toHaveAccessibleName("Метаданные");
    expect(screen.getByText("Метаданные")).toHaveAttribute("id", group.getAttribute("aria-labelledby"));
  });

  it("hides a filter whose conditions are not met by the current filter values", () => {
    const conditional: FilterSchema[] = [
      { name: "status", label: "Статус", type: "select", options: ["open", "done"] },
      { name: "reason", label: "Причина", type: "text", conditions: { status: "done" } },
    ];
    const { rerender } = render(<FilterEngine filters={conditional} value={{ status: "open" }} onChange={() => {}} />);
    expect(screen.queryByText("Причина")).not.toBeInTheDocument();

    rerender(<FilterEngine filters={conditional} value={{ status: "done" }} onChange={() => {}} />);
    expect(screen.getByText("Причина")).toBeInTheDocument();
  });

  it("supports field[value1,value2] and AND arrays in filter conditions", () => {
    const conditional: FilterSchema[] = [
      { name: "status", label: "Статус", type: "select", options: ["open", "done"] },
      { name: "kind", label: "Вид", type: "select", options: ["a", "b"] },
      { name: "extra", label: "Доп", type: "text", conditions: "status[open,done]" },
      { name: "both", label: "Оба", type: "text", conditions: ["status[done]", "kind[b]"] },
    ];
    const { rerender } = render(
      <FilterEngine filters={conditional} value={{ status: "open", kind: "a" }} onChange={() => {}} />,
    );
    expect(screen.getByText("Доп")).toBeInTheDocument();
    expect(screen.queryByText("Оба")).not.toBeInTheDocument();

    rerender(<FilterEngine filters={conditional} value={{ status: "done", kind: "b" }} onChange={() => {}} />);
    expect(screen.getByText("Доп")).toBeInTheDocument();
    expect(screen.getByText("Оба")).toBeInTheDocument();
  });

  it("hides a whole group when the group condition is not met", () => {
    const conditional: FilterSchema[] = [
      { name: "mode", label: "Режим", type: "select", options: ["simple", "advanced"] },
      {
        name: "advanced",
        label: "Расширенные",
        type: "group",
        conditions: "mode[advanced]",
        filters: [{ name: "code", label: "Код", type: "text" }],
      },
    ];
    const { rerender } = render(<FilterEngine filters={conditional} value={{ mode: "simple" }} onChange={() => {}} />);
    expect(screen.queryByText("Расширенные")).not.toBeInTheDocument();

    rerender(<FilterEngine filters={conditional} value={{ mode: "advanced" }} onChange={() => {}} />);
    expect(screen.getByText("Расширенные")).toBeInTheDocument();
    expect(screen.getByText("Код")).toBeInTheDocument();
  });

  it("keeps SQL-fragment conditions visible - the UI never parses SQL", () => {
    const sqlFilters: FilterSchema[] = [
      { name: "region_id", label: "Регион", type: "relation", conditions: "region_id in (:filtered)" },
      { name: "switch", label: "Переключатель", type: "switch", conditions: ["active <> 1", "active = 1"] },
    ];
    render(<FilterEngine filters={sqlFilters} value={{}} onChange={() => {}} />);
    expect(screen.getByText("Регион")).toBeInTheDocument();
    expect(screen.getByText("Переключатель")).toBeInTheDocument();
  });

  it("keeps control ids unique across two FilterEngine instances (N3)", async () => {
    const user = userEvent.setup();
    const single: FilterSchema[] = [{ name: "q", label: "Поиск", type: "text" }];
    render(
      <>
        <FilterEngine filters={single} value={{}} onChange={() => {}} />
        <FilterEngine filters={single} value={{}} onChange={() => {}} />
      </>,
    );
    const [first, second] = screen.getAllByRole("textbox");
    expect(first!.id).toBeTruthy();
    expect(first!.id).not.toBe(second!.id);

    const [firstLabel, secondLabel] = screen.getAllByText("Поиск");
    expect(firstLabel).toHaveAttribute("for", first!.id);
    expect(secondLabel).toHaveAttribute("for", second!.id);
    await user.click(secondLabel!);
    expect(second).toHaveFocus();
  });
});
