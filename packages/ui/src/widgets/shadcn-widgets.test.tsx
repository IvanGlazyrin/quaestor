import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { AutocompleteWidget, OtpWidget, ProgressWidget, SegmentedWidget, SliderWidget } from "./shadcn-widgets";
import { DateRangeWidget, formatDateRange, parseDateRange } from "./date-widgets";

describe("AutocompleteWidget", () => {
  it("shows the selected label and emits the option value on pick", () => {
    const onChange = vi.fn();
    render(
      <AutocompleteWidget
        name="owner"
        value="a"
        onChange={onChange}
        schema={{ type: "autocomplete", options: { a: "Alpha", b: "Beta" } }}
      />,
    );

    expect(screen.getByText("Alpha")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("combobox"));
    fireEvent.click(screen.getByText("Beta"));
    expect(onChange).toHaveBeenCalledWith("b");
  });

  it("is disabled when disabled or readonly", () => {
    render(<AutocompleteWidget name="owner" value="" onChange={() => {}} disabled schema={{ type: "autocomplete" }} />);
    expect(screen.getByRole("combobox")).toBeDisabled();
  });

  it("offers the configured empty option", () => {
    const onChange = vi.fn();
    render(
      <AutocompleteWidget
        name="owner"
        value="a"
        onChange={onChange}
        schema={{ type: "autocomplete", options: { a: "Alpha" }, emptyOption: "None" }}
      />,
    );

    fireEvent.click(screen.getByRole("combobox"));
    fireEvent.click(screen.getByText("None"));
    expect(onChange).toHaveBeenCalledWith("");
  });
});

describe("SliderWidget", () => {
  it("exposes the current value and emits a numeric change", () => {
    const onChange = vi.fn();
    render(
      <SliderWidget
        name="weight"
        value={5}
        onChange={onChange}
        schema={{ type: "slider", min: 0, max: 10, step: 1 }}
      />,
    );

    const thumb = screen.getByRole("slider");
    expect(thumb).toHaveAttribute("aria-valuenow", "5");
    fireEvent.keyDown(thumb, { key: "ArrowRight" });
    expect(onChange).toHaveBeenCalledWith(6);
  });
});

describe("ProgressWidget", () => {
  it("renders the value and a percentage readout (label is FieldRenderer's job)", () => {
    render(
      <ProgressWidget
        name="completion"
        value={42}
        onChange={() => {}}
        schema={{ type: "progress", label: "Completion" }}
      />,
    );

    expect(screen.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "42");
    expect(screen.queryByText("Completion")).not.toBeInTheDocument();
    expect(screen.getByText("42%")).toBeInTheDocument();
  });

  it("clamps out-of-range values to 0-100", () => {
    const { rerender } = render(
      <ProgressWidget name="completion" value={-10} onChange={() => {}} schema={{ type: "progress" }} />,
    );
    expect(screen.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "0");
    expect(screen.getByText("0%")).toBeInTheDocument();

    rerender(<ProgressWidget name="completion" value={150} onChange={() => {}} schema={{ type: "progress" }} />);
    expect(screen.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "100");
    expect(screen.getByText("100%")).toBeInTheDocument();
  });
});

describe("OtpWidget", () => {
  it("limits input to the configured length and emits the typed code", () => {
    const onChange = vi.fn();
    const { container } = render(
      <OtpWidget name="code" value="" onChange={onChange} schema={{ type: "otp", props: { length: 4 } }} />,
    );

    const input = container.querySelector("input") as HTMLInputElement;
    expect(input).toHaveAttribute("maxlength", "4");
    fireEvent.change(input, { target: { value: "12" } });
    expect(onChange).toHaveBeenCalledWith("12");
  });
});

describe("SegmentedWidget", () => {
  it("renders one toggle per option and emits the picked value", () => {
    const onChange = vi.fn();
    render(
      <SegmentedWidget
        name="mode"
        value="on"
        onChange={onChange}
        schema={{
          type: "segmented",
          options: [
            { value: "on", label: "On" },
            { value: "off", label: "Off" },
          ],
        }}
      />,
    );

    fireEvent.click(screen.getByText("Off"));
    expect(onChange).toHaveBeenCalledWith("off");
  });

  it("clears the selection when the active segment is toggled off", () => {
    const onChange = vi.fn();
    render(
      <SegmentedWidget
        name="mode"
        value="on"
        onChange={onChange}
        schema={{
          type: "segmented",
          options: [
            { value: "on", label: "On" },
            { value: "off", label: "Off" },
          ],
        }}
      />,
    );

    fireEvent.click(screen.getByText("On"));
    expect(onChange).toHaveBeenCalledWith("");
  });
});

describe("DateRangeWidget", () => {
  it("parses string, object and array values", () => {
    expect(parseDateRange("2026-01-01|2026-01-31")).toEqual({ from: "2026-01-01", to: "2026-01-31" });
    expect(parseDateRange({ from: "a", to: "b" })).toEqual({ from: "a", to: "b" });
    expect(parseDateRange(["x", "y"])).toEqual({ from: "x", to: "y" });
    expect(parseDateRange(undefined)).toEqual({ from: "", to: "" });
  });

  it("formats a range for display", () => {
    expect(formatDateRange({ from: "2026-01-01", to: "2026-01-31" })).toBe("2026-01-01 – 2026-01-31");
    expect(formatDateRange({ from: "2026-01-01", to: "" })).toBe("2026-01-01");
    expect(formatDateRange({ from: "", to: "" })).toBe("");
  });

  it("shows the current range in the trigger", () => {
    render(
      <DateRangeWidget
        name="period"
        value="2026-01-01|2026-01-31"
        onChange={() => {}}
        schema={{ type: "daterange" }}
      />,
    );
    expect(screen.getByText("2026-01-01 – 2026-01-31")).toBeInTheDocument();
  });
});
