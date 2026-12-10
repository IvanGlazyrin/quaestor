import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { RelationManager } from "./RelationManager";
import type { RelationManagerSchema } from "@quaestor/spec";

const base: RelationManagerSchema = { kind: "morphToMany", columns: [{ name: "name" }] };

function renderManager(schema: RelationManagerSchema) {
  return render(
    <RelationManager
      schema={schema}
      relation="tags"
      attached={[{ id: 1, name: "Tag" }]}
      available={[{ value: 2, label: "Other" }]}
      onAttach={vi.fn()}
      onDetach={vi.fn()}
      onDelete={vi.fn()}
    />,
  );
}

describe("RelationManager flags", () => {
  it("offers attach and detach for morphToMany", () => {
    renderManager(base);
    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    expect(screen.getByRole("button", { name: "Привязать" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Отвязать" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Удалить" })).toBeInTheDocument();
  });

  it("hides detach and delete when allowDetach is false", () => {
    renderManager({ ...base, allowDetach: false });
    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    expect(screen.queryByRole("button", { name: "Отвязать" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Удалить" })).not.toBeInTheDocument();
  });
});
