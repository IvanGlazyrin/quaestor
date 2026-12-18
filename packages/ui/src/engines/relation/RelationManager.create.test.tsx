/** R30: inline create must not double-submit while the request is in flight. */
import { describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { RelationManager } from "./RelationManager";
import type { RelationManagerSchema } from "@quaestor/spec";

const schema: RelationManagerSchema = { kind: "hasMany", columns: [{ name: "name" }] };

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

describe("RelationManager inline create", () => {
  it("sends one create request on a double click", async () => {
    const pending = deferred<void>();
    const onCreate = vi.fn(() => pending.promise);
    render(<RelationManager schema={schema} relation="tags" attached={[]} onCreate={onCreate} />);

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.change(screen.getByPlaceholderText("Название"), { target: { value: "New tag" } });

    const create = screen.getByRole("button", { name: /Создать/ });
    fireEvent.click(create);
    fireEvent.click(create);

    expect(onCreate).toHaveBeenCalledTimes(1);
    expect(create).toBeDisabled();
    expect(create).toHaveAttribute("aria-busy", "true");

    await act(async () => pending.resolve());
    await waitFor(() => expect(create).not.toHaveAttribute("aria-busy"));
  });

  it("does not clear or resend after a failed create", async () => {
    const onCreate = vi.fn(() => Promise.reject(new Error("create failed")));
    render(<RelationManager schema={schema} relation="tags" attached={[]} onCreate={onCreate} />);

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.change(screen.getByPlaceholderText("Название"), { target: { value: "Broken tag" } });
    fireEvent.click(screen.getByRole("button", { name: /Создать/ }));

    await waitFor(() => expect(onCreate).toHaveBeenCalledTimes(1));
    expect(screen.getByPlaceholderText("Название")).toHaveValue("Broken tag");
    await waitFor(() => expect(screen.getByRole("button", { name: /Создать/ })).toBeEnabled());
  });
});
