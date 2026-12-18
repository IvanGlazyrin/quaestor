import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { I18nProvider } from "@/lib/i18n";
import { widgetRegistry } from "@/widgets/widget-registry";
import { FormEngine } from "./FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

const requiredResource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      serial: { label: "Серийный номер", type: "text", rules: "required" },
    },
  },
};

const hintResource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      serial: { label: "Серийный номер", type: "text", hint: "Подсказка по формату" },
    },
  },
};

const sliderResource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      volume: { label: "Громкость", type: "slider", min: 0, max: 10 },
    },
  },
};

const unknownWidgetResource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      mystery: { label: "Загадка", type: "bogus" as never },
    },
  },
};

/** Errors must be tied to the actual control, not only painted next to it. */
describe("FieldRenderer a11y wiring", () => {
  it("ties a validation error to the control with aria-invalid + aria-describedby", async () => {
    const user = userEvent.setup();
    render(<FormEngine resource={requiredResource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={() => {}} />);

    await user.click(screen.getByRole("button", { name: "Создать" }));

    const input = await screen.findByLabelText(/Серийный номер/);
    await waitFor(() => expect(input).toHaveAttribute("aria-invalid", "true"));
    const describedBy = input.getAttribute("aria-describedby");
    expect(describedBy).toBeTruthy();
    expect(document.getElementById(describedBy as string)).toHaveTextContent(/обязательно/);
  });

  it("describes the control by the hint", () => {
    render(<FormEngine resource={hintResource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={() => {}} />);

    const input = screen.getByLabelText(/Серийный номер/);
    expect(input).toHaveAttribute("aria-describedby", "serial-description");
    expect(screen.getByText("Подсказка по формату")).toHaveAttribute("id", "serial-description");
  });

  it("wires the slider thumb (no id of its own) to its label and server error", async () => {
    render(
      <FormEngine
        resource={sliderResource}
        mode="create"
        submitUrl="/x"
        baseUrl="/x"
        errors={{ volume: "Слишком громко" }}
        onSubmit={() => {}}
      />,
    );

    const thumb = await screen.findByRole("slider", { name: "Громкость" });
    await waitFor(() => expect(thumb).toHaveAttribute("aria-invalid", "true"));
    expect(thumb).toHaveAttribute("id", "volume");
    const describedBy = thumb.getAttribute("aria-describedby");
    expect(describedBy).toBeTruthy();
    expect(document.getElementById(describedBy as string)).toHaveTextContent("Слишком громко");
  });

  it("localizes the unknown-widget fallback instead of always showing English", () => {
    // The registry normally falls back to the `custom` widget; remove it so the
    // FieldRenderer's own unknown-widget branch is the one under test.
    const custom = widgetRegistry.get("custom");
    widgetRegistry.unregister("custom");
    try {
      const ru = render(
        <FormEngine resource={unknownWidgetResource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={() => {}} />,
      );
      expect(screen.getByText("Неизвестный виджет: bogus")).toBeInTheDocument();
      ru.unmount();

      render(
        <I18nProvider locale="en">
          <FormEngine resource={unknownWidgetResource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={() => {}} />
        </I18nProvider>,
      );
      expect(screen.getByText("Unknown widget: bogus")).toBeInTheDocument();
    } finally {
      if (custom) widgetRegistry.register("custom", custom);
    }
  });
});
