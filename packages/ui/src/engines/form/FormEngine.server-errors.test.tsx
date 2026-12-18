/**
 * Server errors that no field can display (F05): a 422 key like `message`
 * belongs to no schema field, yet the user must see why the save failed.
 * Errors bound to a tab field stay in that tab's badge/switch logic.
 */
import { describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormEngine } from "./FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

const tabbedResource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    tabs: {
      General: {
        title: { label: "Заголовок", type: "text" },
      },
      Advanced: {
        secret: { label: "Секрет", type: "text" },
      },
    },
  },
};

function summary(): Element | null {
  return document.querySelector('[data-slot="form-error-summary"]');
}

function renderTabbed(errors: Record<string, string | string[]>) {
  return render(
    <FormEngine
      resource={tabbedResource}
      mode="create"
      submitUrl="/x"
      baseUrl="/x"
      errors={errors}
      onSubmit={() => {}}
    />,
  );
}

describe("FormEngine server error summary", () => {
  it("shows an error with no matching schema field in a summary above the form", () => {
    renderTabbed({ message: "Общая ошибка сервера" });

    expect(summary()).not.toBeNull();
    expect(within(summary() as HTMLElement).getByText("Общая ошибка сервера")).toBeInTheDocument();
    // Not tied to a tab: the summary is the only reaction, no tab switch.
    expect(screen.getByRole("tab", { name: /General/ })).toHaveAttribute("aria-selected", "true");
  });

  it("keeps field-bound errors out of the summary and in the tab badge", async () => {
    renderTabbed({ secret: "Секрет неверный" });

    const advanced = screen.getByRole("tab", { name: /Advanced/ });
    await waitFor(() => expect(advanced).toHaveAttribute("aria-selected", "true"));
    expect(within(advanced).getByText("1")).toBeInTheDocument();
    expect(screen.getByText("Секрет неверный")).toBeInTheDocument();
    expect(summary()).toBeNull();
  });

  it("summarizes errors for fields hidden by the current mode (nothing renders them)", () => {
    const resource: ResourceSchema = {
      resource: "todos",
      table: "todos",
      label: "Todos",
      form: {
        fields: {
          title: { label: "Заголовок", type: "text" },
          legacy: { label: "Legacy", type: "text", hiddenOnCreate: true },
        },
      },
    };
    render(
      <FormEngine
        resource={resource}
        mode="create"
        submitUrl="/x"
        baseUrl="/x"
        errors={{ legacy: "Поле устарело" }}
        onSubmit={() => {}}
      />,
    );

    expect(summary()).not.toBeNull();
    expect(within(summary() as HTMLElement).getByText("Поле устарело")).toBeInTheDocument();
  });

  it("summarizes an error for a field hidden by dependsOn, then shows it next to the field once visible", async () => {
    const user = userEvent.setup();
    const resource: ResourceSchema = {
      resource: "todos",
      table: "todos",
      label: "Todos",
      form: {
        fields: {
          serial: { label: "Серийный номер", type: "text" },
          advanced: { label: "Advanced", type: "text", dependsOn: "serial" },
        },
      },
    };
    render(
      <FormEngine
        resource={resource}
        mode="create"
        submitUrl="/x"
        baseUrl="/x"
        errors={{ advanced: "Advanced неверный" }}
        onSubmit={() => {}}
      />,
    );

    // dependsOn hides the field, so nothing could render its RHF error.
    expect(screen.queryByLabelText("Advanced")).not.toBeInTheDocument();
    expect(summary()).not.toBeNull();
    expect(within(summary() as HTMLElement).getByText("Advanced неверный")).toBeInTheDocument();

    // Once the dependency makes it visible, the error moves next to the field.
    await user.type(screen.getByLabelText("Серийный номер"), "x");
    await waitFor(() => expect(screen.getByLabelText("Advanced")).toBeInTheDocument());
    expect(screen.getByText("Advanced неверный")).toBeInTheDocument();
    expect(summary()).toBeNull();
  });

  it("normalizes array messages and clears the summary when errors go away", () => {
    const { rerender } = renderTabbed({ message: ["Первая ошибка", "Вторая"] });
    expect(within(summary() as HTMLElement).getByText("Первая ошибка")).toBeInTheDocument();

    rerender(
      <FormEngine
        resource={tabbedResource}
        mode="create"
        submitUrl="/x"
        baseUrl="/x"
        errors={{}}
        onSubmit={() => {}}
      />,
    );
    expect(summary()).toBeNull();
  });
});
