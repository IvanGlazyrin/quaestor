/** ListTable — presentational TanStack table (SOLID). */
import { flexRender, type Table } from "@tanstack/react-table";
import { Table as UiTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ResourceRecord } from "@quaestor/spec";

export function ListTable({
  table, columnCount, rowClickable, onRowClick,
}: { table: Table<ResourceRecord>; columnCount: number; rowClickable?: boolean; onRowClick?: (record: ResourceRecord, e: React.MouseEvent) => void }) {
  return (
    <div className="rounded-lg border">
      <UiTable>
        <TableHeader>
          {table.getHeaderGroups().map((hg) => (
            <TableRow key={hg.id}>
              {hg.headers.map((header) => (
                <TableHead key={header.id}>{header.isPlaceholder ? null : flexRender(header.column.columnDef.header, header.getContext())}</TableHead>
              ))}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {table.getRowModel().rows.length === 0 ? (
            <TableRow><TableCell colSpan={columnCount} className="h-24 text-center text-muted-foreground">Нет данных.</TableCell></TableRow>
          ) : (
            table.getRowModel().rows.map((row) => (
              <TableRow
                key={row.id}
                data-state={row.getIsSelected() ? "selected" : undefined}
                className={rowClickable ? "cursor-pointer hover:bg-accent/50" : undefined}
                onClick={rowClickable ? (e) => onRowClick?.(row.original, e) : undefined}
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
