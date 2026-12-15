import { describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormEngine } from "./FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

/**
 * Schema contract exercised here:
 * - `{ type: "section", collapsible: true }` groups the fields that follow it.
 * - `{ type: "section", props: { collapsible: true, collapsed: true } }` is the
 *   alternative spelling and starts collapsed.
 */
const resource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      basics: { label: "Основное", type: "section", collapsible: true },
      title: { label: "Заголовок", type: "text" },
      notes: { label: "Заметки", type: "text" },
      plain: { label: "Обычная секция", type: "section" },
      plainField: { label: "Поле после секции", type: "text" },
      advanced: { label: "Дополнительно", type: "section", props: { collapsible: true, collapsed: true } },
      extra: { label: "Доп. поле", type: "text" },
      conditionalSection: { label: "Условная", type: "section", collapsible: true, dependsOn: "title" },
      conditionalField: { label: "Условное поле", type: "text" },
      lonely: { label: "Одинокая секция", type: "section", collapsible: true },
    },
    tabs: {
      Настройки: {
        tabSection: { label: "Вкладка-секция", type: "section", collapsible: true },
        tabField: { label: "Поле вкладки", type: "text" },
      },
    },
  },
};

function renderForm() {
  return render(<FormEngine resource={resource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={() => {}} />);
}

describe("FormEngine collapsible sections", () => {
  it("groups the fields after a collapsible section and toggles them", async () => {
    const user = userEvent.setup();
    renderForm();

    const trigger = screen.getByRole("button", { name: "Основное" });
    expect(trigger).toHaveAttribute("aria-expanded", "true");
    const region = screen.getByRole("region", { name: "Основное" });
    expect(within(region).getByText("Заголовок")).toBeInTheDocument();
    expect(within(region).getByText("Заметки")).toBeInTheDocument();

    await user.click(trigger);
    expect(trigger).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByText("Заголовок")).not.toBeInTheDocument();
    expect(screen.queryByText("Заметки")).not.toBeInTheDocument();
  });

  it("supports props.collapsible with a collapsed default", async () => {
    const user = userEvent.setup();
    renderForm();

    const trigger = screen.getByRole("button", { name: "Дополнительно" });
    expect(trigger).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByText("Доп. поле")).not.toBeInTheDocument();

    await user.click(trigger);
    expect(await screen.findByText("Доп. поле")).toBeInTheDocument();
  });

  it("ends the group at the next section and leaves non-collapsible/empty sections plain", () => {
    renderForm();

    expect(screen.queryByRole("button", { name: "Обычная секция" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Одинокая секция" })).not.toBeInTheDocument();
    expect(screen.getAllByText("Обычная секция").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Одинокая секция").length).toBeGreaterThan(0);

    const region = screen.getByRole("region", { name: "Основное" });
    expect(within(region).queryByText("Поле после секции")).not.toBeInTheDocument();
    expect(screen.getByText("Поле после секции")).toBeInTheDocument();
  });

  it("groups collapsible sections inside form tabs too", () => {
    renderForm();

    expect(screen.getByRole("tab", { name: "Настройки" })).toBeInTheDocument();
    const region = screen.getByRole("region", { name: "Вкладка-секция" });
    expect(within(region).getByText("Поле вкладки")).toBeInTheDocument();
  });

  it("honours conditional visibility of the collapsible section", async () => {
    const user = userEvent.setup();
    renderForm();

    expect(screen.queryByRole("button", { name: "Условная" })).not.toBeInTheDocument();
    await user.type(screen.getByLabelText("Заголовок"), "x");
    expect(await screen.findByRole("button", { name: "Условная" })).toBeInTheDocument();
  });

  it("reveals a collapsed section when submit finds an error inside it", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    const withRequired: ResourceSchema = {
      resource: "todos",
      table: "todos",
      label: "Todos",
      form: {
        fields: {
          secret: { label: "Скрытое", type: "section", props: { collapsible: true, collapsed: true } },
          api_key: { label: "API key", type: "text", rules: "required" },
        },
      },
    };
    render(<FormEngine resource={withRequired} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={onSubmit} />);

    const trigger = screen.getByRole("button", { name: "Скрытое" });
    expect(trigger).toHaveAttribute("aria-expanded", "false");

    await user.click(screen.getByRole("button", { name: "Создать" }));

    expect(onSubmit).not.toHaveBeenCalled();
    expect(await screen.findByText("API key обязательно.")).toBeInTheDocument();
    expect(trigger).toHaveAttribute("aria-expanded", "true");
  });
});
