import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { getCoreRowModel, useReactTable } from "@tanstack/react-table";
import { ListTable } from "./ListTable";
import type { ResourceRecord } from "@quaestor/spec";

const data: ResourceRecord[] = [
  { id: 1, name: "Alice" },
  { id: 2, name: "Bob" },
];

function Harness({
  rowClickable = true,
  onRowClick = vi.fn(),
}: {
  rowClickable?: boolean;
  onRowClick?: (record: ResourceRecord, e: React.MouseEvent | React.KeyboardEvent) => void;
}) {
  const table = useReactTable({
    data,
    columns: [
      { id: "name", accessorKey: "name", header: "Name", cell: (ctx) => ctx.getValue() },
      { id: "id", accessorKey: "id", header: "ID", cell: (ctx) => ctx.getValue() },
      { id: "action", header: "Action", cell: () => <button type="button">Edit</button> },
    ],
    getCoreRowModel: getCoreRowModel(),
  });
  return <ListTable table={table} columnCount={3} rowClickable={rowClickable} onRowClick={onRowClick} />;
}

describe("ListTable row keyboard access", () => {
  it("makes clickable rows focusable and opens them with Enter and Space", () => {
    const onRowClick = vi.fn();
    render(<Harness onRowClick={onRowClick} />);
    const row = screen.getAllByRole("row")[1];
    expect(row).toHaveAttribute("tabindex", "0");

    fireEvent.keyDown(row, { key: "Enter" });
    expect(onRowClick).toHaveBeenCalledTimes(1);
    expect(onRowClick).toHaveBeenLastCalledWith(data[0], expect.anything());

    fireEvent.keyDown(row, { key: " " });
    expect(onRowClick).toHaveBeenCalledTimes(2);
    expect(onRowClick).toHaveBeenLastCalledWith(data[0], expect.anything());
  });

  it("ignores other keys", () => {
    const onRowClick = vi.fn();
    render(<Harness onRowClick={onRowClick} />);
    fireEvent.keyDown(screen.getAllByRole("row")[1], { key: "a" });
    expect(onRowClick).not.toHaveBeenCalled();
  });

  it("does not open the row for keys pressed on inner controls", () => {
    const onRowClick = vi.fn();
    render(<Harness onRowClick={onRowClick} />);
    const edit = screen.getAllByRole("button", { name: "Edit" })[0];
    fireEvent.keyDown(edit, { key: " " });
    fireEvent.keyDown(edit, { key: "Enter" });
    expect(onRowClick).not.toHaveBeenCalled();
  });

  it("does not make rows focusable or keyboard-openable when row clicks are disabled", () => {
    const onRowClick = vi.fn();
    render(<Harness rowClickable={false} onRowClick={onRowClick} />);
    const row = screen.getAllByRole("row")[1];
    expect(row).not.toHaveAttribute("tabindex");
    fireEvent.keyDown(row, { key: "Enter" });
    expect(onRowClick).not.toHaveBeenCalled();
  });

  it("still opens a row on click", () => {
    const onRowClick = vi.fn();
    render(<Harness onRowClick={onRowClick} />);
    fireEvent.click(screen.getByText("Alice"));
    expect(onRowClick).toHaveBeenCalledWith(data[0], expect.anything());
  });
});
