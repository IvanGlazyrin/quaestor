/** ListToolbar — search + filters + bulk/create actions (SOLID). */
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Search, Plus } from "lucide-react";
import { FilterEngine } from "./FilterEngine";
import { BulkActions } from "./BulkActions";
import type { FilterSchema, SelectOption } from "@quaestor/spec";

export function ListToolbar(props: {
  searchable: string[];
  search: string;
  onSearchChange: (v: string) => void;
  onSearch: () => void;
  filters: FilterSchema[];
  filtersValue: Record<string, unknown>;
  onFilters: (f: Record<string, unknown>) => void;
  relationOptions?: Record<string, SelectOption[]>;
  canManage?: boolean;
  canBulkDelete?: boolean;
  selectedCount: number;
  onBulkDelete: () => void | Promise<void>;
  onCreate: () => void;
}) {
  const p = props;
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1">
          {p.searchable.length > 0 && (
            <>
              <Input placeholder="Поиск…" value={p.search} onChange={(e) => p.onSearchChange(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && p.onSearch()} className="w-56" />
              <Button variant="outline" size="icon" onClick={p.onSearch} aria-label="Найти"><Search className="size-4" /></Button>
            </>
          )}
        </div>
        <div className="flex items-center gap-2">
          {p.canBulkDelete && p.selectedCount > 0 && <BulkActions count={p.selectedCount} onBulkDelete={p.onBulkDelete} />}
          {p.canManage && <Button size="sm" onClick={p.onCreate}><Plus className="mr-1 size-4" /> Создать</Button>}
        </div>
      </div>
      <FilterEngine filters={p.filters} value={p.filtersValue} onChange={p.onFilters} relationOptions={p.relationOptions} />
    </div>
  );
}
