/**
 * Regression: resolver errors for fields nested inside a repeater row or a
 * nestedform must be rendered next to those fields, otherwise submit is
 * blocked with no visible message.
 */
import { describe, it, expect, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormEngine } from "@/engines/form/FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

const repeaterResource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      items: {
        label: "Позиции",
        type: "repeater",
        form: { name: { label: "Имя", type: "text", rules: "required" } },
      },
    },
  },
};

const nestedFormResource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      address: {
        label: "Адрес",
        type: "nestedform",
        form: { city: { label: "Город", type: "text", rules: "required" } },
      },
    },
  },
};

describe("nested validation errors", () => {
  it("shows a required error inside a repeater row", async () => {
    const onSubmit = vi.fn();
    const user = userEvent.setup();
    render(<FormEngine resource={repeaterResource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={onSubmit} />);

    await user.click(screen.getByRole("button", { name: /Добавить/ }));
    await user.click(screen.getByRole("button", { name: /Создать/ }));

    await waitFor(() => expect(onSubmit).not.toHaveBeenCalled());
    const input = screen.getByLabelText(/Имя/);
    const row = input.closest('[data-slot="card"]');
    expect(row).not.toBeNull();
    expect(await within(row as HTMLElement).findByText("Имя обязательно.")).toBeInTheDocument();
  });

  it("shows a required error inside a nestedform section", async () => {
    const onSubmit = vi.fn();
    const user = userEvent.setup();
    render(<FormEngine resource={nestedFormResource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={onSubmit} />);

    await user.click(screen.getByRole("button", { name: /Создать/ }));

    await waitFor(() => expect(onSubmit).not.toHaveBeenCalled());
    const input = screen.getByLabelText(/Город/);
    const section = input.closest('[data-slot="card"]');
    expect(section).not.toBeNull();
    expect(await within(section as HTMLElement).findByText("Город обязательно.")).toBeInTheDocument();
  });
});
