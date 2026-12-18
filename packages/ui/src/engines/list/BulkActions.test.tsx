import { describe, it, expect, vi, afterEach } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { toast } from "sonner";
import { I18nProvider } from "@/lib/i18n";
import { BulkActions } from "./BulkActions";

async function openDialog() {
  fireEvent.click(screen.getByRole("button", { name: /Удалить выбранные/ }));
  return await screen.findByRole("alertdialog");
}

describe("BulkActions", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("awaits the delete, disables the actions while pending, then closes", async () => {
    let resolve!: () => void;
    const onBulkDelete = vi.fn(
      () =>
        new Promise<void>((r) => {
          resolve = r;
        }),
    );
    render(<BulkActions count={2} onBulkDelete={onBulkDelete} />);
    const dialog = await openDialog();

    fireEvent.click(within(dialog).getByRole("button", { name: "Удалить" }));
    expect(onBulkDelete).toHaveBeenCalledTimes(1);

    expect(within(dialog).getByRole("button", { name: /Удалить/ })).toBeDisabled();
    expect(within(dialog).getByRole("button", { name: "Отмена" })).toBeDisabled();
    // The dialog must stay open while the request is in flight.
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();

    resolve();
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
  });

  it("keeps the dialog open and reports a failure", async () => {
    const errorSpy = vi.spyOn(toast, "error");
    const onBulkDelete = vi.fn(() => Promise.reject(new Error("500")));
    render(<BulkActions count={2} onBulkDelete={onBulkDelete} />);
    const dialog = await openDialog();

    fireEvent.click(within(dialog).getByRole("button", { name: "Удалить" }));

    await waitFor(() => expect(errorSpy).toHaveBeenCalledTimes(1));
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: /Удалить/ })).not.toBeDisabled();
  });

  it("can be cancelled without deleting", async () => {
    const onBulkDelete = vi.fn();
    render(<BulkActions count={2} onBulkDelete={onBulkDelete} />);
    const dialog = await openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: "Отмена" }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    expect(onBulkDelete).not.toHaveBeenCalled();
  });

  it("reports a failure in English without Cyrillic under the en locale", async () => {
    const errorSpy = vi.spyOn(toast, "error");
    const onBulkDelete = vi.fn(() => Promise.reject(new Error("500")));
    render(
      <I18nProvider locale="en">
        <BulkActions count={2} onBulkDelete={onBulkDelete} />
      </I18nProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: /Delete selected/ }));
    const dialog = await screen.findByRole("alertdialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

    await waitFor(() => expect(errorSpy).toHaveBeenCalledWith("Could not delete the selected records"));
    expect(errorSpy.mock.calls[0]![0] as string).not.toMatch(/[А-Яа-яЁё]/);
  });
});
