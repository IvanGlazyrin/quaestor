/** ListTable — presentational TanStack table (SOLID). */
import { flexRender, type Table } from "@tanstack/react-table";
import { Table as UiTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useT } from "@/lib/i18n";
import type { ResourceRecord } from "@quaestor/spec";

export function ListTable({
  table,
  columnCount,
  rowClickable,
  onRowClick,
  noRecordsMessage,
}: {
  table: Table<ResourceRecord>;
  columnCount: number;
  rowClickable?: boolean;
  onRowClick?: (record: ResourceRecord, e: React.MouseEvent | React.KeyboardEvent) => void;
  noRecordsMessage?: string;
}) {
  const t = useT();
  return (
    <div className="rounded-lg border">
      <UiTable>
        <TableHeader>
          {table.getHeaderGroups().map((hg) => (
            <TableRow key={hg.id}>
              {hg.headers.map((header) => (
                <TableHead key={header.id}>
                  {header.isPlaceholder ? null : flexRender(header.column.columnDef.header, header.getContext())}
                </TableHead>
              ))}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {table.getRowModel().rows.length === 0 ? (
            <TableRow>
              <TableCell colSpan={Math.max(1, columnCount)} className="h-24 text-center text-muted-foreground">
                {noRecordsMessage || t("common.noRecords")}
              </TableCell>
            </TableRow>
          ) : (
            table.getRowModel().rows.map((row) => (
              <TableRow
                key={row.id}
                data-state={row.getIsSelected() ? "selected" : undefined}
                className={
                  rowClickable
                    ? "cursor-pointer hover:bg-accent/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
                    : undefined
                }
                tabIndex={rowClickable ? 0 : undefined}
                onClick={rowClickable ? (e) => onRowClick?.(row.original, e) : undefined}
                onKeyDown={
                  rowClickable
                    ? (e) => {
                        // Only when the row itself has focus; keys from inner controls stay theirs.
                        if (e.target !== e.currentTarget) return;
                        if (e.key !== "Enter" && e.key !== " ") return;
                        // Space would otherwise scroll the page.
                        e.preventDefault();
                        onRowClick?.(row.original, e);
                      }
                    : undefined
                }
              >
                {row.getVisibleCells().map((cell) => (
                  <TableCell key={cell.id}>{flexRender(cell.column.columnDef.cell, cell.getContext())}</TableCell>
                ))}
              </TableRow>
            ))
          )}
        </TableBody>
      </UiTable>
    </div>
  );
}
