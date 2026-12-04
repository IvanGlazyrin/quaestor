/** ListPagination — server-side pagination (SOLID: presentational). */
import { Button } from "@/components/ui/button";
import type { Paginated, ResourceRecord } from "@quaestor/spec";

export function ListPagination({
  records, page, onPage,
}: { records: Paginated<ResourceRecord>; page: number; onPage: (page: number) => void }) {
  const lastPage = records.lastPage ?? 1;
  return (
    <div className="flex items-center justify-between">
      <div className="text-sm text-muted-foreground">{records.from ?? 0}–{records.to ?? 0} из {records.total ?? 0}</div>
      <div className="flex items-center gap-2">
        <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => onPage(page - 1)}>Назад</Button>
        <span className="text-sm">{page} / {lastPage}</span>
        <Button variant="outline" size="sm" disabled={page >= lastPage} onClick={() => onPage(page + 1)}>Вперёд</Button>
      </div>
    </div>
  );
}
