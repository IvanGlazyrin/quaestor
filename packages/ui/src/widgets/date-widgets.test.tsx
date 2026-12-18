import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { DateRangeWidget, DateTimeWidget } from "./date-widgets";

const pad = (n: number) => String(n).padStart(2, "0");

/** The local wall-clock value a datetime-local input should show for an instant. */
function localDateTime(iso: string): string {
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function inputValue(container: HTMLElement): string {
  return (container.querySelector("input") as HTMLInputElement).value;
}

describe("DateTimeWidget", () => {
  it("converts a UTC instant through local getters instead of slicing it", () => {
    const value = "2026-01-02T10:30:00Z";
    const { container } = render(
      <DateTimeWidget name="at" value={value} onChange={() => {}} schema={{ type: "datetime" }} />,
    );
    expect(inputValue(container)).toBe(localDateTime(value));
  });

  it("converts an offset-bearing instant instead of slicing it", () => {
    const value = "2026-01-02T10:30:00+14:00";
    const { container } = render(
      <DateTimeWidget name="at" value={value} onChange={() => {}} schema={{ type: "datetime" }} />,
    );
    expect(inputValue(container)).toBe(localDateTime(value));
  });

  it("keeps a plain local datetime string as-is", () => {
    const { container } = render(
      <DateTimeWidget name="at" value="2026-01-02T10:30" onChange={() => {}} schema={{ type: "datetime" }} />,
    );
    expect(inputValue(container)).toBe("2026-01-02T10:30");
  });

  it("truncates seconds on a plain local string without reinterpreting it", () => {
    const { container } = render(
      <DateTimeWidget name="at" value="2026-01-02T10:30:45" onChange={() => {}} schema={{ type: "datetime" }} />,
    );
    expect(inputValue(container)).toBe("2026-01-02T10:30");
  });

  it("treats a date-only value as local midnight", () => {
    const { container } = render(
      <DateTimeWidget name="at" value="2026-01-02" onChange={() => {}} schema={{ type: "datetime" }} />,
    );
    expect(inputValue(container)).toBe("2026-01-02T00:00");
  });

  it("emits the datetime-local string on change", () => {
    const onChange = vi.fn();
    const { container } = render(
      <DateTimeWidget name="at" value="" onChange={onChange} schema={{ type: "datetime" }} />,
    );
    fireEvent.change(container.querySelector("input") as HTMLInputElement, {
      target: { value: "2026-01-02T10:30" },
    });
    expect(onChange).toHaveBeenCalledWith("2026-01-02T10:30");
  });
});

function clickDay(day: number) {
  const calendar = document.querySelector('[data-slot="calendar"]');
  if (!calendar) throw new Error("calendar is not open");
  const button = Array.from(calendar.querySelectorAll("button")).find((b) => b.textContent?.trim() === String(day));
  if (!button) throw new Error(`day ${day} not found`);
  fireEvent.click(button);
}

describe("DateRangeWidget", () => {
  it("emits only a complete range, then closes the popover", () => {
    const onChange = vi.fn();
    render(<DateRangeWidget name="period" value="" onChange={onChange} schema={{ type: "daterange" }} />);

    fireEvent.click(screen.getByRole("button", { name: /Выберите дату/ }));

    clickDay(15);
    expect(onChange).toHaveBeenLastCalledWith("");
    expect(document.querySelector('[data-slot="calendar"]')).toBeInTheDocument();

    clickDay(20);
    const now = new Date();
    const ym = `${now.getFullYear()}-${pad(now.getMonth() + 1)}`;
    expect(onChange).toHaveBeenLastCalledWith(`${ym}-15|${ym}-20`);
    expect(document.querySelector('[data-slot="calendar"]')).not.toBeInTheDocument();
  });

  it("clears the range from the popover", () => {
    const onChange = vi.fn();
    render(
      <DateRangeWidget
        name="period"
        value="2026-01-01|2026-01-31"
        onChange={onChange}
        schema={{ type: "daterange" }}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /2026-01-01/ }));
    fireEvent.click(screen.getByRole("button", { name: "Удалить" }));
    expect(onChange).toHaveBeenCalledWith("");
    expect(document.querySelector('[data-slot="calendar"]')).not.toBeInTheDocument();
  });
});
