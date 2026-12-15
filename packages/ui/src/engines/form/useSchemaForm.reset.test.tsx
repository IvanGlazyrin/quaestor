import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormEngine } from "./FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

const resource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      title: { label: "Заголовок", type: "text" },
    },
  },
};

function renderForm(record: Record<string, unknown>) {
  return render(
    <FormEngine
      resource={resource}
      record={record}
      mode="edit"
      submitUrl="/admin/todos/1"
      baseUrl="/admin/todos"
      onSubmit={() => {}}
    />,
  );
}

/**
 * A 422 redirect re-sends the same page props as fresh objects. Resetting the
 * form whenever `defaults` changes identity wipes everything the user typed.
 */
describe("useSchemaForm defaults reset", () => {
  it("keeps typed values when form/record objects are re-created with equal content", async () => {
    const user = userEvent.setup();
    const { rerender } = renderForm({ id: 1, title: "Исходное" });

    const input = screen.getByLabelText("Заголовок");
    expect(input).toHaveValue("Исходное");
    await user.clear(input);
    await user.type(input, "Напечатано");

    // Same semantic content, brand-new object identities (like an Inertia 422).
    rerender(
      <FormEngine
        resource={{ ...resource }}
        record={{ id: 1, title: "Исходное" }}
        mode="edit"
        submitUrl="/admin/todos/1"
        baseUrl="/admin/todos"
        onSubmit={() => {}}
      />,
    );

    expect(screen.getByLabelText("Заголовок")).toHaveValue("Напечатано");
  });

  it("resets when the record actually changes", async () => {
    const user = userEvent.setup();
    const { rerender } = renderForm({ id: 1, title: "Исходное" });

    const input = screen.getByLabelText("Заголовок");
    await user.clear(input);
    await user.type(input, "Напечатано");

    rerender(
      <FormEngine
        resource={resource}
        record={{ id: 1, title: "Другое" }}
        mode="edit"
        submitUrl="/admin/todos/1"
        baseUrl="/admin/todos"
        onSubmit={() => {}}
      />,
    );

    expect(screen.getByLabelText("Заголовок")).toHaveValue("Другое");
  });
});
