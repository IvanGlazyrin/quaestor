import { describe, it, expect } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { useForm, Controller, type Control } from "react-hook-form";
import { RepeaterWidget } from "./repeater-widget";
import { NestedFormWidget } from "./nested-form-widget";
import { registerBuiltinWidgets } from "./register-builtins";

registerBuiltinWidgets();

function Harness({ prompt }: { prompt?: string }) {
  const rhf = useForm({
    defaultValues: { items: [{ name: "First", qty: 1 }], address: { city: "Rome" } },
  });
  return (
    <form>
      <Controller
        control={rhf.control as unknown as Control}
        name="items"
        render={({ field }) => (
          <RepeaterWidget
            name="items"
            control={rhf.control as unknown as Control}
            value={field.value}
            onChange={field.onChange}
            schema={{
              type: "repeater",
              ...(prompt === undefined ? {} : { prompt }),
              form: { name: { type: "text", label: "Name" }, qty: { type: "number", label: "Qty" } },
            }}
          />
        )}
      />
      <Controller
        control={rhf.control as unknown as Control}
        name="address"
        render={({ field }) => (
          <NestedFormWidget
            name="address"
            control={rhf.control as unknown as Control}
            value={field.value}
            onChange={field.onChange}
            schema={{ type: "nestedform", form: { city: { type: "text", label: "City" } } }}
          />
        )}
      />
    </form>
  );
}

/** R15: repeater rows and nested forms share the same FieldRenderer wiring. */
function ConditionalHarness() {
  const rhf = useForm({ defaultValues: { items: [{ name: "", qty: 1 }] } });
  return (
    <Controller
      control={rhf.control as unknown as Control}
      name="items"
      render={({ field }) => (
        <RepeaterWidget
          name="items"
          control={rhf.control as unknown as Control}
          value={field.value}
          onChange={field.onChange}
          schema={{
            type: "repeater",
            form: {
              name: { type: "text", label: "Name" },
              qty: { type: "number", label: "Qty", dependsOn: "name" },
            },
          }}
        />
      )}
    />
  );
}

describe("repeater and nestedform widgets", () => {
  it("renders nested rows and appends a new item", () => {
    const { container } = render(<Harness />);
    expect(screen.getByDisplayValue("First")).toBeInTheDocument();
    expect(screen.getByDisplayValue("Rome")).toBeInTheDocument();
    expect(container.querySelectorAll('[name^="items."]')).toHaveLength(2);

    fireEvent.click(screen.getByRole("button", { name: /Добавить/ }));
    expect(container.querySelectorAll('[name^="items."]')).toHaveLength(4);
  });

  it("uses schema.prompt as the add button label", () => {
    render(<Harness prompt="Добавить строку" />);
    expect(screen.getByRole("button", { name: /Добавить строку/ })).toBeInTheDocument();
  });

  it("falls back to the localized label when prompt is empty", () => {
    render(<Harness prompt="" />);
    expect(screen.getByRole("button", { name: /^Добавить$/ })).toBeInTheDocument();
  });

  it("falls back to the localized label when prompt is only whitespace", () => {
    render(<Harness prompt="  " />);
    expect(screen.getByRole("button", { name: /^Добавить$/ })).toBeInTheDocument();
  });

  it("renders a row field conditionally on its row sibling", async () => {
    render(<ConditionalHarness />);
    expect(screen.queryByLabelText(/Qty/)).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText(/Name/), { target: { value: "x" } });
    expect(await screen.findByLabelText(/Qty/)).toBeInTheDocument();
  });
});
