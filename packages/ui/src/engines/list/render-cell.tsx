/** renderCell — column rendering by type + custom renderer registry (SOLID). */
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import { formatCellValue, truthy } from "@/lib/format";
import { columnRendererRegistry } from "./column-renderer-registry";
import type { ColumnSchema, ResourceRecord } from "@quaestor/spec";

export function renderCell(value: unknown, col: ColumnSchema, record: ResourceRecord): React.ReactNode {
  const custom = columnRendererRegistry.resolve(col);
  if (custom) return custom(value, col, record);
  switch (col.type) {
    case "switch":
    case "boolean":
      return <Switch checked={truthy(value)} disabled aria-label={col.label ?? col.name} />;
    case "badge":
      return value == null || value === "" ? "—" : <Badge variant="secondary">{String(value)}</Badge>;
    case "number":
      return <span className="tabular-nums">{formatCellValue(value, "number")}</span>;
    case "relation":
      return formatCellValue(value, "relation");
    default:
      return formatCellValue(value, col.type);
  }
}
