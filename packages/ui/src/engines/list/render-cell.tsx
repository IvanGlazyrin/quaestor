/** renderCell — column rendering by type + custom renderer registry (SOLID). */
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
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

function badgeCell(value: unknown, col: ColumnSchema, locale?: string): React.ReactNode {
  if (value == null || value === "") return "—";
  return <Badge variant="secondary">{formatCellValue(value, "text", col.format, undefined, locale)}</Badge>;
}

/** Values that can be handed to an <img src> instead of being read as a name. */
const URL_LIKE = /^(https?:\/\/|\/|data:image\/)/i;

/** Initials for a display name: "Jane Doe" -> "JD", "Ada" -> "AD". */
export function initialsOf(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return "?";
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
  return (words[0][0] + words[words.length - 1][0]).toUpperCase();
}

function avatarCell(value: unknown, col: ColumnSchema, record: ResourceRecord): React.ReactNode {
  const obj = value && typeof value === "object" ? (value as Record<string, unknown>) : undefined;
  const raw = obj ? String(obj.url ?? obj.src ?? "") : String(value ?? "");
  const src = URL_LIKE.test(raw) ? raw : "";
  const name =
    String(obj?.name ?? obj?.label ?? "") ||
    (src ? "" : raw) ||
    String(record.name ?? record.title ?? record.label ?? "");
  const alt = name || String(col.label ?? col.name);
  return (
    <Avatar className="size-8">
      {src ? <AvatarImage src={src} alt={alt} /> : null}
      <AvatarFallback aria-label={alt}>{initialsOf(name)}</AvatarFallback>
    </Avatar>
  );
}

/** Built-in named renderers, usable via `type: badge|avatar` or `renderer: badge|avatar`. */
export function registerBuiltinColumnRenderers(): void {
  columnRendererRegistry
    .register("badge", (value, col) => badgeCell(value, col))
    .register("avatar", (value, col, record) => avatarCell(value, col, record));
}

registerBuiltinColumnRenderers();

export function renderCell(value: unknown, col: ColumnSchema, record: ResourceRecord, locale?: string): React.ReactNode {
  const custom = columnRendererRegistry.resolve(col);
  if (custom) return custom(value, col, record);
  switch (col.type) {
    case "switch":
    case "boolean":
      return <Switch checked={truthy(value)} disabled aria-label={col.label ?? col.name} />;
    case "badge":
      return badgeCell(value, col, locale);
    case "avatar":
      return avatarCell(value, col, record);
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
