import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { EmailWidget, SelectWidget, TextWidget } from "./basic-widgets";

describe("EmailWidget", () => {
  it("renders a real email input", () => {
    render(<EmailWidget name="email" value="" onChange={() => {}} schema={{ type: "email" }} />);
    const input = screen.getByRole("textbox") as HTMLInputElement;
    expect(input.type).toBe("email");
  });

  it("emits the typed address", () => {
    const onChange = vi.fn();
    render(<EmailWidget name="email" value="" onChange={onChange} schema={{ type: "email" }} />);
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "a@b.co" } });
    expect(onChange).toHaveBeenCalledWith("a@b.co");
  });
});

describe("TextWidget", () => {
  it("stays a plain text input", () => {
    render(<TextWidget name="title" value="" onChange={() => {}} schema={{ type: "text" }} />);
    expect((screen.getByRole("textbox") as HTMLInputElement).type).toBe("text");
  });
});

describe("SelectWidget clear affordance", () => {
  it("renders the configured empty option and maps it back to an empty value", async () => {
    const onChange = vi.fn();
    render(
      <SelectWidget
        name="status"
        value="a"
        onChange={onChange}
        schema={{ type: "select", options: { a: "Alpha" }, emptyOption: "None" }}
      />,
    );

    fireEvent.keyDown(screen.getByRole("combobox"), { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: "None" }));
    expect(onChange).toHaveBeenCalledWith("");
  });

  it("shows a clear button once a value is set and clears it", () => {
    const onChange = vi.fn();
    render(
      <SelectWidget
        name="status"
        value="a"
        onChange={onChange}
        schema={{ type: "select", options: { a: "Alpha" } }}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Удалить" }));
    expect(onChange).toHaveBeenCalledWith("");
  });

  it("hides the clear button while empty", () => {
    render(
      <SelectWidget name="status" value="" onChange={() => {}} schema={{ type: "select", options: { a: "Alpha" } }} />,
    );
    expect(screen.queryByRole("button", { name: "Удалить" })).not.toBeInTheDocument();
  });
});
