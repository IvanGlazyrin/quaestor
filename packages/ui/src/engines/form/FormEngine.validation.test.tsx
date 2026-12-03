import { describe, it, expect, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormEngine } from "./FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

const resource: ResourceSchema = {
  resource: "sensors",
  table: "sensors",
  label: "Датчики",
  form: {
    fields: {
      serial: { label: "Серийный номер", type: "text", rules: "required|max:64" },
      advanced: { label: "Advanced", type: "text", dependsOn: "serial" },
    },
  },
};

describe("FormEngine validation + conditional fields", () => {
  it("blocks submit and shows error when required empty", async () => {
    const onSubmit = vi.fn();
    const user = userEvent.setup();
    render(<FormEngine resource={resource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={onSubmit} />);

    await user.click(screen.getByRole("button", { name: /Создать/ }));

    await waitFor(() => expect(onSubmit).not.toHaveBeenCalled());
    await screen.findByText(/обязательно/);
  });

  it("submits valid values", async () => {
    const onSubmit = vi.fn();
    const user = userEvent.setup();
    render(<FormEngine resource={resource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={onSubmit} />);

    await user.type(screen.getByLabelText(/Серийный номер/), "SN-123");
    await user.click(screen.getByRole("button", { name: /Создать/ }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1));
    expect(onSubmit.mock.calls[0][0]).toMatchObject({ serial: "SN-123" });
  });

  it("conditional field dependsOn sibling", async () => {
    const user = userEvent.setup();
    render(<FormEngine resource={resource} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={() => {}} />);

    // hidden while serial empty
    expect(screen.queryByText("Advanced")).not.toBeInTheDocument();
    await user.type(screen.getByLabelText(/Серийный номер/), "x");
    await waitFor(() => expect(screen.getByText("Advanced")).toBeInTheDocument());
  });
});
