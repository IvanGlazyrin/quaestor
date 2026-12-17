/**
 * Unsaved-changes guard (F01): a dirty form must block full-page unloads
 * (`beforeunload`) and ask before any Inertia navigation (breadcrumbs, cancel,
 * links). After a successful save the form is clean and navigation is free.
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { router } from "@inertiajs/react";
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

function renderForm(props: Partial<React.ComponentProps<typeof FormEngine>> = {}) {
  return render(
    <FormEngine
      resource={resource}
      mode="edit"
      record={{ id: 1, title: "" }}
      submitUrl="/admin/todos/1"
      baseUrl="/admin/todos"
      cancelUrl="/admin/todos"
      onSubmit={() => {}}
      {...props}
    />,
  );
}

/** Full page unload (tab close / reload). */
function fireBeforeUnload(): Event {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event;
}

/** Inertia client-side navigation, as dispatched by the router. */
function fireInertiaBefore(): CustomEvent {
  const event = new CustomEvent("inertia:before", { cancelable: true, detail: { visit: {} } });
  document.dispatchEvent(event);
  return event;
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("FormEngine unsaved-changes guard", () => {
  it("does not guard a clean form", async () => {
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(true);
    renderForm();

    expect(fireBeforeUnload().defaultPrevented).toBe(false);
    expect(fireInertiaBefore().defaultPrevented).toBe(false);
    expect(confirmSpy).not.toHaveBeenCalled();
  });

  it("blocks a full-page unload while the form is dirty", async () => {
    const user = userEvent.setup();
    renderForm();
    await user.type(screen.getByLabelText("Заголовок"), "Черновик");

    expect(fireBeforeUnload().defaultPrevented).toBe(true);
  });

  it("asks before an Inertia navigation and cancels it on decline", async () => {
    const user = userEvent.setup();
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    renderForm();
    await user.type(screen.getByLabelText("Заголовок"), "Черновик");

    const event = fireInertiaBefore();
    expect(confirmSpy).toHaveBeenCalledTimes(1);
    expect(event.defaultPrevented).toBe(true);
  });

  it("lets an Inertia navigation through when the user accepts", async () => {
    const user = userEvent.setup();
    vi.spyOn(window, "confirm").mockReturnValue(true);
    renderForm();
    await user.type(screen.getByLabelText("Заголовок"), "Черновик");

    expect(fireInertiaBefore().defaultPrevented).toBe(false);
  });

  it("routes the cancel button through the same confirmation", async () => {
    const user = userEvent.setup();
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    const visitSpy = vi.spyOn(router, "visit");
    renderForm();
    await user.type(screen.getByLabelText("Заголовок"), "Черновик");

    await user.click(screen.getByRole("button", { name: "Отмена" }));

    expect(visitSpy).toHaveBeenCalledWith("/admin/todos");
    expect(confirmSpy).toHaveBeenCalledTimes(1);
  });

  it("stops guarding after a successful submit", async () => {
    const user = userEvent.setup();
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    const onSubmit = vi.fn();
    renderForm({ onSubmit });
    await user.type(screen.getByLabelText("Заголовок"), "Сохранено");

    await user.click(screen.getByRole("button", { name: "Сохранить" }));
    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1));

    expect(fireBeforeUnload().defaultPrevented).toBe(false);
    expect(fireInertiaBefore().defaultPrevented).toBe(false);
    expect(confirmSpy).not.toHaveBeenCalled();
  });
});
