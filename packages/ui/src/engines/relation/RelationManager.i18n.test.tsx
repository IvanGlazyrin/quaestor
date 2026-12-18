/** R16: relation confirmations are user-facing text and follow the locale. */
import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { I18nProvider } from "@/lib/i18n";
import { RelationManager } from "./RelationManager";
import type { RelationManagerSchema } from "@quaestor/spec";

const base: RelationManagerSchema = { kind: "morphToMany", columns: [{ name: "name" }] };

const CYRILLIC = /[А-Яа-яЁё]/;

function renderEn(overrides: Partial<React.ComponentProps<typeof RelationManager>> = {}) {
  return render(
    <I18nProvider locale="en">
      <RelationManager
        schema={base}
        relation="tags"
        attached={[{ id: 1, name: "Tag" }]}
        onDetach={vi.fn()}
        onDelete={vi.fn()}
        {...overrides}
      />
    </I18nProvider>,
  );
}

describe("RelationManager i18n", () => {
  it("localizes the detach confirmation under the en locale", () => {
    renderEn();
    fireEvent.click(screen.getByRole("button", { name: "Manage tags" }));
    fireEvent.click(screen.getByRole("button", { name: "Detach" }));

    const dialog = screen.getByRole("alertdialog");
    expect(within(dialog).getByText("The record will be detached, not deleted.")).toBeInTheDocument();
    expect(dialog.textContent).not.toMatch(CYRILLIC);
  });

  it("localizes the delete confirmation under the en locale", () => {
    renderEn();
    fireEvent.click(screen.getByRole("button", { name: "Manage tags" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));

    const dialog = screen.getByRole("alertdialog");
    expect(within(dialog).getByText("The related record will be permanently deleted.")).toBeInTheDocument();
    expect(dialog.textContent).not.toMatch(CYRILLIC);
  });

  it("keeps the Russian confirmations by default", () => {
    render(
      <RelationManager
        schema={base}
        relation="tags"
        attached={[{ id: 1, name: "Tag" }]}
        onDetach={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.click(screen.getByRole("button", { name: "Отвязать" }));

    const dialog = screen.getByRole("alertdialog");
    expect(within(dialog).getByText("Запись будет отвязана, но не удалена.")).toBeInTheDocument();
  });
});
