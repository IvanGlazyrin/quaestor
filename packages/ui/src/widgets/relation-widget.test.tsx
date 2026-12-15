import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { RelationWidget } from "./relation-widget";

describe("RelationWidget hover preview", () => {
  it("previews a selected item's label and value on focus", async () => {
    render(
      <RelationWidget
        name="tags"
        value={["7"]}
        onChange={() => {}}
        schema={{ type: "relation", multiple: true }}
        options={[{ value: "7", label: "Alpha" }]}
      />,
    );

    const trigger = screen.getByText("Alpha");
    expect(trigger).toHaveAttribute("tabindex", "0");

    fireEvent.focus(trigger);
    await waitFor(() => expect(screen.getByText("7")).toBeInTheDocument());
  });
});

describe("RelationWidget clear affordance", () => {
  it("clears a single selected relation", () => {
    const onChange = vi.fn();
    render(
      <RelationWidget
        name="owner"
        value="7"
        onChange={onChange}
        schema={{ type: "relation" }}
        options={[{ value: "7", label: "Alpha" }]}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Удалить" }));
    expect(onChange).toHaveBeenCalledWith("");
  });

  it("hides the clear affordance while empty", () => {
    render(
      <RelationWidget name="owner" value="" onChange={() => {}} schema={{ type: "relation" }} options={[]} />,
    );
    expect(screen.queryByRole("button", { name: "Удалить" })).not.toBeInTheDocument();
  });
});
