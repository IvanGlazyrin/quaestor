/**
 * RelationManager — modal/drawer to manage hasMany / belongsToMany relations
 * inside a form. Framework-agnostic; emits intents via callbacks.
 */
import { useState } from "react";
import { Plus, Link2Off, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { ColumnSchema, RelationKind, RelationManagerSchema, ResourceRecord, SelectOption } from "@quaestor/spec";
import { formatCellValue, humanize } from "@/lib/format";

export interface RelationManagerProps {
  schema: RelationManagerSchema;
  /** Relation name on the parent. */
  relation: string;
  /** Currently attached records. */
  attached?: ResourceRecord[];
  /** All attachable options (for belongsToMany). */
  available?: SelectOption[];
  /** Attach an existing record by id. */
  onAttach?: (id: string | number) => void | Promise<void>;
  /** Detach a record. */
  onDetach?: (id: string | number) => void | Promise<void>;
  /** Create a new related record (hasMany / belongsToMany). */
  onCreate?: (values: ResourceRecord) => void | Promise<void>;
  /** Delete a related record. */
  onDelete?: (id: string | number) => void | Promise<void>;
  /** Open state control. */
  triggerLabel?: string;
}

export function RelationManager(props: RelationManagerProps) {
  const { schema, relation, attached = [], available = [], onAttach, onDetach, onCreate, onDelete, triggerLabel } = props;
  const [open, setOpen] = useState(false);
  const kind: RelationKind = schema.kind;
  const columns = schema.columns ?? defaultColumns(attached);
  const allowCreate = schema.allowCreate !== false;
  // `kind === 'belongsToMany'` checked at render site; no duplicate `allowDetach`.
  const canDetach = schema.allowDetach !== false;

  const attachedIds = new Set(attached.map((r) => String(r.id ?? "")));
  const attachable = available.filter((o) => !attachedIds.has(String(o.value)));

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button type="button" variant="outline" size="sm">
          {triggerLabel ?? `Управлять ${relation}`}
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{humanize(relation)}</DialogTitle>
        </DialogHeader>

        <div className="max-h-[60vh] overflow-auto rounded border">
          <Table>
            <TableHeader>
              <TableRow>
                {columns.map((c) => (
                  <TableHead key={c.name}>{c.label ?? humanize(c.name)}</TableHead>
                ))}
                <TableHead className="w-24" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {attached.length === 0 && (
                <TableRow>
                  <TableCell colSpan={columns.length + 1} className="text-center text-muted-foreground">
                    Пусто.
                  </TableCell>
                </TableRow>
              )}
              {attached.map((rec) => (
                <TableRow key={String(rec.id ?? JSON.stringify(rec))}>
                  {columns.map((c) => (
                    <TableCell key={c.name}>{formatCellValue(get(rec, c.name), c.type)}</TableCell>
                  ))}
                  <TableCell className="flex justify-end gap-1">
                    {canDetach && kind === "belongsToMany" && (
                      <Button type="button" variant="ghost" size="sm" onClick={() => onDetach?.(idOf(rec))} aria-label="Отвязать">
                        <Link2Off className="size-4" />
                      </Button>
                    )}
                    {onDelete && (
                      <Button type="button" variant="ghost" size="sm" onClick={() => onDelete(idOf(rec))} aria-label="Удалить">
                        <Trash2 className="size-4" />
                      </Button>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {kind === "belongsToMany" && attachable.length > 0 && (
            <AttachPicker attachable={attachable} onAttach={onAttach} />
          )}
          {allowCreate && kind !== "belongsTo" && (
            <CreateInline onCreate={onCreate} />
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function AttachPicker({ attachable, onAttach }: { attachable: SelectOption[]; onAttach?: (id: string | number) => void | Promise<void> }) {
  const [value, setValue] = useState("");
  return (
    <div className="flex items-center gap-2">
      <Select value={value} onValueChange={setValue}>
        <SelectTrigger className="h-8 w-48">
          <SelectValue placeholder="Выберите…" />
        </SelectTrigger>
        <SelectContent>
          {attachable.map((o) => (
            <SelectItem key={String(o.value)} value={String(o.value)}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Button
        type="button"
        size="sm"
        variant="outline"
        disabled={!value}
        onClick={() => {
          if (!value) return;
          void onAttach?.(value);
          setValue("");
        }}
      >
        Привязать
      </Button>
    </div>
  );
}

function CreateInline({ onCreate }: { onCreate?: (values: ResourceRecord) => void | Promise<void> }) {
  const [name, setName] = useState("");
  return (
    <div className="flex items-center gap-2">
      <Input placeholder="Название" value={name} onChange={(e) => setName(e.target.value)} className="h-8 w-48" />
      <Button
        type="button"
        size="sm"
        disabled={!name}
        onClick={() => {
          onCreate?.({ name });
          setName("");
        }}
      >
        <Plus className="mr-1 size-4" /> Создать
      </Button>
    </div>
  );
}

function defaultColumns(attached: ResourceRecord[]): ColumnSchema[] {
  if (attached.length === 0) return [{ name: "name", label: "Название" }];
  const keys = Object.keys(attached[0]).filter((k) => k !== "id" && typeof attached[0][k] !== "object");
  const cols = keys.slice(0, 4).map((k) => ({ name: k, label: humanize(k) }));
  return cols.length ? cols : [{ name: "name", label: "Название" }];
}

function idOf(rec: ResourceRecord): string | number {
  return (rec.id as string | number) ?? "";
}

function get(rec: ResourceRecord, path: string): unknown {
  return path.split(".").reduce<unknown>((acc, p) => (acc && typeof acc === "object" ? (acc as Record<string, unknown>)[p] : undefined), rec);
}

// Re-export shadcn Sheet-based drawer variant name for parity.
export const RelationDrawer = RelationManager;
