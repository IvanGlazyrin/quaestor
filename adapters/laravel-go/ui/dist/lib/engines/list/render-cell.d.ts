import type { ColumnSchema, ResourceRecord } from "@quaestor/spec";
/** Initials for a display name: "Jane Doe" -> "JD", "Ada" -> "AD". */
export declare function initialsOf(name: string): string;
/** Built-in named renderers, usable via `type: badge|avatar` or `renderer: badge|avatar`. */
export declare function registerBuiltinColumnRenderers(): void;
export declare function renderCell(value: unknown, col: ColumnSchema, record: ResourceRecord, locale?: string): React.ReactNode;
