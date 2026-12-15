import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormEngine } from "./FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

const resource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    tabs: {
      General: {
        title: { label: "Заголовок", type: "text" },
      },
      Advanced: {
        secret: { label: "Секрет", type: "text", rules: "required" },
      },
    },
  },
};

/**
 * Radix unmounts inactive tab content, so an error in another tab is invisible:
 * the submit looks like it did nothing. Tabs must surface an error count and
 * jump to the first tab with an error.
 */
describe("FormTabs error feedback", () => {
  it("badges the tab with an error and switches to it after a failed submit", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<FormEngine resource={resource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={onSubmit} />);

    expect(screen.getByRole("tab", { name: /General/ })).toHaveAttribute("aria-selected", "true");
    const advanced = screen.getByRole("tab", { name: /Advanced/ });
    expect(within(advanced).queryByText("1")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Создать" }));

    await waitFor(() => expect(onSubmit).not.toHaveBeenCalled());
    await waitFor(() => expect(within(advanced).getByText("1")).toBeInTheDocument());
    await waitFor(() => expect(advanced).toHaveAttribute("aria-selected", "true"));
    expect(await screen.findByText(/Секрет обязательно/)).toBeInTheDocument();
  });

  it("surfaces server errors that land in another tab", async () => {
    render(
      <FormEngine
        resource={resource}
        mode="create"
        submitUrl="/x"
        baseUrl="/x"
        errors={{ secret: "Сервер: секрет неверный" }}
        onSubmit={() => {}}
      />,
    );

    const advanced = screen.getByRole("tab", { name: /Advanced/ });
    await waitFor(() => expect(advanced).toHaveAttribute("aria-selected", "true"));
    expect(await screen.findByText("Сервер: секрет неверный")).toBeInTheDocument();
  });
});
