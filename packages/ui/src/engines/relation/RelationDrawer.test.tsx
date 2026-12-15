import { describe, it, expect } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import type { ComponentProps } from "react";
import { RelationDrawer } from "./RelationManager";
import type { RelationManagerSchema } from "@quaestor/spec";

const schema: RelationManagerSchema = { kind: "belongsToMany", columns: [{ name: "name" }] };

function renderDrawer(props: Partial<ComponentProps<typeof RelationDrawer>> = {}) {
  return render(
    <RelationDrawer
      schema={schema}
      relation="tags"
      attached={[{ id: 1, name: "Tag" }]}
      triggerLabel="Manage tags"
      {...props}
    />,
  );
}

/** Opens the drawer via its trigger and returns the rendered dialog element. */
function openDrawer() {
  fireEvent.click(screen.getByRole("button", { name: "Manage tags" }));
  return screen.getByRole("dialog");
}

describe("RelationDrawer", () => {
  it("opens as a Sheet (drawer), not a Dialog, and shows the shared relation body", () => {
    renderDrawer();

    const drawer = openDrawer();
    expect(drawer).toHaveAttribute("data-slot", "sheet-content");
    expect(drawer).toHaveAttribute("data-side", "right");
    expect(document.querySelector("[data-slot='dialog-content']")).toBeNull();
    // Shared body: the attached record is listed.
    expect(screen.getByText("Tag")).toBeInTheDocument();
  });

  it("honors the side prop", () => {
    renderDrawer({ side: "left" });

    expect(openDrawer()).toHaveAttribute("data-side", "left");
  });
});
