/**
 * Inertia submit path (no `onSubmit` prop): bypassNext + onSuccess reset, the
 * 422 that comes back after a bypass, and repeated exits. The router is
 * mocked: a visit dispatches the cancelable `inertia:before` event exactly
 * like Inertia does, so the dirty guard reacts to it.
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormEngine } from "./FormEngine";
import { UNSAVED_CHANGES_MESSAGE } from "./useDirtyGuard";
import type { ResourceSchema } from "@quaestor/spec";

const { postSpy, putSpy, patchSpy, visitSpy } = vi.hoisted(() => ({
  postSpy: vi.fn(),
  putSpy: vi.fn(),
  patchSpy: vi.fn(),
  visitSpy: vi.fn(),
}));

vi.mock("@inertiajs/react", () => {
  const fireBefore = (url: string) => {
    const event = new CustomEvent("inertia:before", { cancelable: true, detail: { visit: { url } } });
    document.dispatchEvent(event);
    return !event.defaultPrevented;
  };
  const submit = (spy: typeof postSpy) => (url: string, opts?: { onSuccess?: () => void }) => {
    spy(url, opts);
    fireBefore(url);
  };
  // Stable identities across renders, like the real hook: a fresh object every
  // render would re-run the server-error effect on every render.
  const emptyErrors = {};
  const noop = () => {};
  const post = submit(postSpy);
  const put = submit(putSpy);
  const patch = submit(patchSpy);
  return {
    router: {
      on: (name: string, cb: (event: Event) => void) => {
        const type = `inertia:${name}`;
        document.addEventListener(type, cb);
        return () => document.removeEventListener(type, cb);
      },
      visit: (url: string) => {
        visitSpy(url);
        fireBefore(url);
      },
    },
    useForm: () => ({
      errors: emptyErrors,
      processing: false,
      clearErrors: noop,
      setData: noop,
      post,
      put,
      patch,
    }),
  };
});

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
      {...props}
    />,
  );
}

function fireInertiaBefore(): CustomEvent {
  const event = new CustomEvent("inertia:before", { cancelable: true, detail: { visit: {} } });
  document.dispatchEvent(event);
  return event;
}

afterEach(() => {
  vi.clearAllMocks();
  vi.restoreAllMocks();
});

describe("FormEngine Inertia submit + dirty guard", () => {
  it("stops guarding after a successful Inertia submit (onSuccess resets the form)", async () => {
    const user = userEvent.setup();
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    renderForm();
    await user.type(screen.getByLabelText("Заголовок"), "Сохранено");
    await user.click(screen.getByRole("button", { name: "Сохранить" }));

    expect(putSpy).toHaveBeenCalledTimes(1);
    // The submit navigation itself consumed the bypass.
    expect(confirmSpy).not.toHaveBeenCalled();

    const opts = putSpy.mock.calls[0][1] as { onSuccess?: () => void };
    act(() => opts.onSuccess?.());

    expect(fireInertiaBefore().defaultPrevented).toBe(false);
    expect(confirmSpy).not.toHaveBeenCalled();
  });

  it("asks before leaving after a 422: a clean-form submit must not leave a bypass behind", async () => {
    const user = userEvent.setup();
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { rerender } = renderForm();

    // Clean form: the submit sets the bypass but no guard listener exists yet.
    await user.click(screen.getByRole("button", { name: "Сохранить" }));
    expect(putSpy).toHaveBeenCalledTimes(1);

    // 422: Inertia re-sends the page props, the user edits, then cancels.
    rerender(
      <FormEngine
        resource={resource}
        mode="edit"
        record={{ id: 1, title: "" }}
        submitUrl="/admin/todos/1"
        baseUrl="/admin/todos"
        cancelUrl="/admin/todos"
        errors={{ title: "Обязательное поле" }}
      />,
    );
    await user.type(screen.getByLabelText("Заголовок"), "правка");
    await user.click(screen.getByRole("button", { name: "Отмена" }));

    expect(visitSpy).toHaveBeenCalledWith("/admin/todos");
    expect(confirmSpy).toHaveBeenCalledWith(UNSAVED_CHANGES_MESSAGE);
  });

  it("re-arms after every bypass: a repeated 422 still asks on the next exit", async () => {
    const user = userEvent.setup();
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { rerender } = renderForm();

    await user.type(screen.getByLabelText("Заголовок"), "Черновик");
    await user.click(screen.getByRole("button", { name: "Сохранить" }));
    expect(putSpy).toHaveBeenCalledTimes(1);
    // Bypass #1 was consumed by the submit navigation.
    expect(confirmSpy).not.toHaveBeenCalled();

    rerender(
      <FormEngine
        resource={resource}
        mode="edit"
        record={{ id: 1, title: "" }}
        submitUrl="/admin/todos/1"
        baseUrl="/admin/todos"
        cancelUrl="/admin/todos"
        errors={{ title: "Обязательное поле" }}
      />,
    );
    await user.type(screen.getByLabelText("Заголовок"), "!");

    // Second submit sets a new bypass; its navigation consumes it too.
    await user.click(screen.getByRole("button", { name: "Сохранить" }));
    expect(putSpy).toHaveBeenCalledTimes(2);
    expect(confirmSpy).not.toHaveBeenCalled();

    rerender(
      <FormEngine
        resource={resource}
        mode="edit"
        record={{ id: 1, title: "" }}
        submitUrl="/admin/todos/1"
        baseUrl="/admin/todos"
        cancelUrl="/admin/todos"
        errors={{ title: "Обязательное поле" }}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Отмена" }));

    expect(confirmSpy).toHaveBeenCalledTimes(1);
  });

  it("asks on every exit: two cancels in a row each get a confirmation", async () => {
    const user = userEvent.setup();
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    renderForm();
    await user.type(screen.getByLabelText("Заголовок"), "Черновик");

    await user.click(screen.getByRole("button", { name: "Отмена" }));
    await user.click(screen.getByRole("button", { name: "Отмена" }));

    // Both exits were guarded: the first refusal must not disarm the guard.
    expect(confirmSpy).toHaveBeenCalledTimes(2);
    expect(visitSpy).toHaveBeenCalledTimes(2);
  });
});
