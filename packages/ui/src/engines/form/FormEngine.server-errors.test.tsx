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

/**
 * R19: a server error is transient. When its key disappears from the errors
 * prop, the RHF error written next to the field must go too - otherwise the
 * field keeps showing a message the server no longer reports. Client
 * validation errors are not the server's to erase.
 */
describe("FormEngine stale server errors", () => {
  it("clears a field server error when it disappears from the errors prop", async () => {
    const { rerender } = renderTabbed({ title: "Заголовок занят" });
    expect(screen.getByText("Заголовок занят")).toBeInTheDocument();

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

    await waitFor(() => expect(screen.queryByText("Заголовок занят")).not.toBeInTheDocument());
  });

  const containerResource: ResourceSchema = {
    resource: "todos",
    table: "todos",
    label: "Todos",
    form: {
      fields: {
        serial: { label: "Серийный номер", type: "text" },
        address: {
          label: "Адрес",
          type: "nestedform",
          dependsOn: "serial",
          form: { city: { label: "Город", type: "text" } },
        },
      },
    },
  };

  it("clears a container error that moved to the summary, so it does not come back with the field", async () => {
    const user = userEvent.setup();
    const record = { id: 1, serial: "a", address: { city: "Москва" } };
    const { rerender } = render(
      <FormEngine
        resource={containerResource}
        record={record}
        mode="edit"
        submitUrl="/x/1"
        baseUrl="/x"
        errors={{ "address.city": "Город занят" }}
        onSubmit={() => {}}
      />,
    );

    // Container matching routes the nested key to the nestedform, which
    // renders it next to the city field.
    expect(screen.getByLabelText("Город")).toBeInTheDocument();
    expect(screen.getByText("Город занят")).toBeInTheDocument();
    expect(summary()).toBeNull();

    // dependsOn hides the container: nothing renders the RHF error anymore,
    // so the message moves to the summary.
    await user.clear(screen.getByLabelText("Серийный номер"));
    await waitFor(() => expect(screen.queryByLabelText("Город")).not.toBeInTheDocument());
    expect(within(summary() as HTMLElement).getByText("Город занят")).toBeInTheDocument();

    // Server error resolved while the field is hidden.
    rerender(
      <FormEngine
        resource={containerResource}
        record={record}
        mode="edit"
        submitUrl="/x/1"
        baseUrl="/x"
        errors={{}}
        onSubmit={() => {}}
      />,
    );
    expect(summary()).toBeNull();

    // Field comes back: no stale message may reappear next to it.
    await user.type(screen.getByLabelText("Серийный номер"), "b");
    await waitFor(() => expect(screen.getByLabelText("Город")).toBeInTheDocument());
    expect(screen.queryByText("Город занят")).not.toBeInTheDocument();
  });

  it("keeps a fresh client error when a 422 error is re-applied on the next keystroke", async () => {
    const user = userEvent.setup();
    const resource: ResourceSchema = {
      resource: "todos",
      table: "todos",
      label: "Todos",
      form: {
        fields: { title: { label: "Заголовок", type: "text", rules: "required|min:5" } },
      },
    };
    const form = (errors: Record<string, string>) => (
      <FormEngine resource={resource} mode="create" submitUrl="/x" baseUrl="/x" errors={errors} onSubmit={() => {}} />
    );
    const { rerender } = render(form({ title: "Серверная ошибка" }));
    expect(screen.getByText("Серверная ошибка")).toBeInTheDocument();

    // A submit attempt switches RHF into re-validation on change (reValidateMode).
    await user.click(screen.getByRole("button", { name: /Создать/ }));

    // Typing re-validates the field and writes a client error at the same path.
    await user.type(screen.getByLabelText(/Заголовок/), "abc");
    expect(await screen.findByText(/не менее 5/)).toBeInTheDocument();

    // The page props arrive again (fresh object, same content) while typing:
    // the stale server message must not overwrite the fresh client error.
    rerender(form({ title: "Серверная ошибка" }));

    expect(screen.getByText(/не менее 5/)).toBeInTheDocument();
    expect(screen.queryByText("Серверная ошибка")).not.toBeInTheDocument();
  });

  it("keeps a client validation error when a server error at the same field disappears", async () => {
    const user = userEvent.setup();
    const resource: ResourceSchema = {
      resource: "todos",
      table: "todos",
      label: "Todos",
      form: {
        fields: { title: { label: "Заголовок", type: "text", rules: "required" } },
      },
    };
    const { rerender } = render(
      <FormEngine
        resource={resource}
        mode="create"
        submitUrl="/x"
        baseUrl="/x"
        errors={{ title: "Серверная ошибка" }}
        onSubmit={() => {}}
      />,
    );
    expect(screen.getByText("Серверная ошибка")).toBeInTheDocument();

    // Submitting re-validates: the resolver error replaces the server one.
    await user.click(screen.getByRole("button", { name: /Создать/ }));
    const clientError = await screen.findByText(/обязательно/);

    // The server error is gone now; the client error must survive the cleanup.
    rerender(
      <FormEngine resource={resource} mode="create" submitUrl="/x" baseUrl="/x" errors={{}} onSubmit={() => {}} />,
    );
    expect(screen.getByText(/обязательно/)).toBe(clientError);
    expect(screen.queryByText("Серверная ошибка")).not.toBeInTheDocument();
  });
});
