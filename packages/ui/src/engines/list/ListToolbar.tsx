/** ListToolbar — search + filters + bulk/create/import/export actions (SOLID). */
import { useRef } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Search, Plus, Upload, Download } from "lucide-react";
import { toast } from "sonner";
import { useT } from "@/lib/i18n";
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
  canCreate?: boolean;
  canBulkDelete?: boolean;
  selectedCount: number;
  onBulkDelete: () => void | Promise<void>;
  onCreate: () => void;
  /** CSV import/export (list.importable / list.exportable). */
  importable?: boolean;
  exportable?: boolean;
  onImport?: (file: File) => void | Promise<void>;
  onExport?: () => void;
}) {
  const p = props;
  const t = useT();
  const fileRef = useRef<HTMLInputElement>(null);
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1">
          {p.searchable.length > 0 && (
            <>
              <Input
                placeholder={t("common.searchPlaceholder")}
                value={p.search}
                onChange={(e) => p.onSearchChange(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && p.onSearch()}
                className="w-56"
              />
              <Button variant="outline" size="icon" onClick={p.onSearch} aria-label={t("common.search")}>
                <Search className="size-4" />
              </Button>
            </>
          )}
        </div>
        <div className="flex items-center gap-2">
          {p.canBulkDelete && p.selectedCount > 0 && (
            <BulkActions count={p.selectedCount} onBulkDelete={p.onBulkDelete} />
          )}
          {p.exportable && (
            <Button variant="outline" size="sm" onClick={p.onExport}>
              <Download className="mr-1 size-4" /> {t("list.export")}
            </Button>
          )}
          {p.importable && (
            <>
              <input
                ref={fileRef}
                type="file"
                accept=".csv,text/csv"
                className="hidden"
                onChange={async (e) => {
                  const file = e.target.files?.[0];
                  e.target.value = "";
                  if (!file || !p.onImport) return;
                  try {
                    await p.onImport(file);
                  } catch {
                    toast.error(t("list.importFailed"));
                  }
                }}
              />
              <Button variant="outline" size="sm" onClick={() => fileRef.current?.click()}>
                <Upload className="mr-1 size-4" /> {t("list.import")}
              </Button>
            </>
          )}
          {p.canCreate && (
            <Button size="sm" onClick={p.onCreate}>
              <Plus className="mr-1 size-4" /> {t("common.create")}
            </Button>
          )}
        </div>
      </div>
      <FilterEngine
        filters={p.filters}
        value={p.filtersValue}
        onChange={p.onFilters}
        relationOptions={p.relationOptions}
      />
    </div>
  );
}
