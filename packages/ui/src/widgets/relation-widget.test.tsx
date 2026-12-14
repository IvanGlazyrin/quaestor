import { describe, it, expect } from "vitest";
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
