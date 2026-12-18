/** ListPagination — server-side pagination (SOLID: presentational). */
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useT } from "@/lib/i18n";
import type { Paginated, ResourceRecord } from "@quaestor/spec";

export function ListPagination({
  records,
  page,
  perPage,
  perPageOptions,
  onPage,
  onPerPage,
}: {
  records: Paginated<ResourceRecord>;
  page: number;
  perPage?: number;
  perPageOptions?: number[];
  onPage: (page: number) => void;
  onPerPage?: (perPage: number) => void;
}) {
  const lastPage = records.lastPage ?? 1;
  const currentPerPage = perPage ?? records.perPage;
  const options = normalizePerPageOptions(perPageOptions, currentPerPage);
  const t = useT();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex items-center gap-3 text-sm text-muted-foreground">
        <span>{t("common.range", { from: records.from ?? 0, to: records.to ?? 0, total: records.total ?? 0 })}</span>
        {options.length > 1 && onPerPage && (
          <span className="flex items-center gap-1">
            <span className="hidden sm:inline">{t("common.perPage")}</span>
            <Select value={String(currentPerPage)} onValueChange={(v) => onPerPage(Number(v))}>
              <SelectTrigger className="h-8 w-[72px]" aria-label={t("common.perPageAria")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {options.map((n) => (
                  <SelectItem key={n} value={String(n)}>
                    {n}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </span>
        )}
      </div>
      <div className="flex items-center gap-2">
        <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => onPage(page - 1)}>
          {t("common.prev")}
        </Button>
        <span className="text-sm">{t("common.page", { page, lastPage })}</span>
        <Button variant="outline" size="sm" disabled={page >= lastPage} onClick={() => onPage(page + 1)}>
          {t("common.next")}
        </Button>
      </div>
    </div>
  );
}

function normalizePerPageOptions(options: number[] | undefined, current: number): number[] {
  const values = (options ?? []).filter((n) => Number.isFinite(n) && n > 0);
  if (current > 0 && !values.includes(current)) values.push(current);
  return [...new Set(values)].sort((a, b) => a - b);
}
