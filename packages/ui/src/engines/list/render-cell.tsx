/** renderCell — column rendering by type + custom renderer registry (SOLID). */
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import { formatCellValue, truthy } from "@/lib/format";
import { normalizeRawOptions, type RawOptions } from "@/lib/options";
import { columnRendererRegistry } from "./column-renderer-registry";
import type { ColumnSchema, ResourceRecord } from "@quaestor/spec";

/** Only allow safe URL schemes in data-driven links (blocks javascript:, data:, ...). */
function safeHref(raw: string): string | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  // Browsers ignore ASCII controls/whitespace inside a scheme, so probe a
  // normalized copy: "java\tscript:" must be treated as javascript:.
  const probe = trimmed.replace(/[\u0000-\u0020\u007F]/g, "").toLowerCase();
  // Protocol-relative and backslash variants point at another host.
  if (/^[\\/]{2}/.test(probe)) return null;
  const scheme = /^([a-z][a-z0-9+.-]*):/.exec(probe);
  if (scheme && !["http", "https", "mailto", "tel"].includes(scheme[1])) return null;
  return trimmed;
}

export function renderCell(value: unknown, col: ColumnSchema, record: ResourceRecord, locale?: string): React.ReactNode {
  const custom = columnRendererRegistry.resolve(col);
  if (custom) return custom(value, col, record);
  switch (col.type) {
    case "switch":
    case "boolean":
      return <Switch checked={truthy(value)} disabled aria-label={col.label ?? col.name} />;
    case "badge":
      return value == null || value === "" ? "—" : <Badge variant="secondary">{formatCellValue(value, "text", col.format, undefined, locale)}</Badge>;
    case "number":
      return <span className="tabular-nums">{formatCellValue(value, "number", col.format, undefined, locale)}</span>;
    case "currency":
      return <span className="tabular-nums">{formatCellValue(value, "currency", col.format, col.currency, locale)}</span>;
    case "relation":
      return formatCellValue(value, "relation", undefined, undefined, locale);
    case "image":
      if (value == null || value === "") return "—";
      return <img src={String(value)} alt={col.label ?? col.name} className="size-9 rounded object-cover" loading="lazy" />;
    case "link": {
      if (value == null || value === "") return "—";
      const link = typeof value === "object" ? (value as Record<string, unknown>) : null;
      const raw = String(link?.url ?? link?.href ?? value);
      const href = safeHref(raw);
      const label = String(link?.label ?? link?.title ?? value);
      if (!href) return label;
      return <a href={href} className="text-primary underline-offset-4 hover:underline" target="_blank" rel="noreferrer">{label}</a>;
    }
    case "timetense":
      return formatCellValue(value, "timetense", col.format, undefined, locale);
    case "selectable": {
      if (value == null || value === "") return "—";
      const opt = normalizeRawOptions((col.options ?? []) as RawOptions).find((o) => String(o.value) === String(value));
      return <Badge variant="outline">{opt?.label ?? String(value)}</Badge>;
    }
    default:
      return formatCellValue(value, col.type, col.format, col.currency, locale);
  }
}
