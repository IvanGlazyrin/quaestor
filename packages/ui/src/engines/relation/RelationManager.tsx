/**
 * RelationManager — modal/drawer to manage hasMany / belongsToMany relations
 * inside a form. Framework-agnostic; emits intents via callbacks.
 */
import { useCallback, useEffect, useId, useRef, useState } from "react";
import { Plus, Link2Off, Trash2, Settings2, ChevronLeft, ChevronRight } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type {
  ColumnSchema,
  FieldSchema,
  RelationKind,
  RelationManagerData,
  RelationManagerSchema,
  ResourceRecord,
  SelectOption,
} from "@quaestor/spec";
import { formatCellValue, getPath, humanize } from "@/lib/format";
import { normalizeRawOptions, type RawOptions } from "@/lib/options";
import { useT, useLocale } from "@/lib/i18n";
import {
  DEFAULT_RELATION_PER_PAGE,
  clampRelationPerPage,
  hasNextRelationPage,
  type RelationQuery,
} from "./relation-query";

/** Debounce before a search term is sent to the relation endpoint. */
const SEARCH_DEBOUNCE_MS = 300;

export interface RelationManagerProps {
  schema: RelationManagerSchema;
  /** Relation name on the parent. */
  relation: string;
  /** Currently attached records. */
  attached?: ResourceRecord[];
  /** All attachable options (for belongsToMany). */
  available?: SelectOption[];
  /** Attach an existing record by id; pivot values are sent for pivot relations. */
  onAttach?: (
    id: string | number,
    pivot?: Record<string, unknown>,
    query?: RelationQuery,
  ) => void | Promise<RelationManagerData | void>;
  /** Detach a record. */
  onDetach?: (id: string | number, query?: RelationQuery) => void | Promise<RelationManagerData | void>;
  /** Update pivot fields for an already attached record. */
  onUpdatePivot?: (
    id: string | number,
    pivot: Record<string, unknown>,
    query?: RelationQuery,
  ) => void | Promise<RelationManagerData | void>;
  /** Create a new related record (hasMany / belongsToMany). */
  onCreate?: (values: ResourceRecord, query?: RelationQuery) => void | Promise<RelationManagerData | void>;
  /** Delete a related record. */
  onDelete?: (id: string | number, query?: RelationQuery) => void | Promise<RelationManagerData | void>;
  /**
   * Load one relation page (page/perPage/q). Providing it turns on the search
   * and pagination controls; the adapter pages attached and available rows
   * with the same offset and applies `q` to available rows only.
   */
  onLoad?: (query: RelationQuery) => void | Promise<RelationManagerData | void>;
  /** Rows requested per page. Defaults to the adapter's 50; capped at 200 server-side. */
  perPage?: number;
  /** Open state control. */
  triggerLabel?: string;
}

/** Page/search state plus the requests that go with it, owned by the modal shell. */
interface RelationView {
  page: number;
  search: string;
  setSearch: (value: string) => void;
  /** A pager request is in flight; the pager must not advance twice for one click. */
  busy: boolean;
  /** The query mutations carry, so their response keeps the shown page. */
  queryFor: (page: number) => RelationQuery;
  /** Load a page without the pager guard (search, mutation follow-ups). */
  request: (page: number) => Promise<void>;
  /** Pager navigation: one request at a time. */
  goToPage: (page: number) => Promise<void>;
  /**
   * Record a payload produced by one of our own requests. A data change that
   * was not recorded this way is an external re-seed (R29).
   */
  accept: (data: RelationManagerData | void) => void;
}

/**
 * Page/search state lives in the shell, not in the modal body: the body
 * unmounts when the dialog closes while the rows stay in the form page. A
 * fresh page counter would then label page-2 rows as page 1 and, on a short
 * last page, hide the pager that leads back.
 */
function useRelationView(
  onLoad: RelationManagerProps["onLoad"],
  perPage: number,
  attached?: ResourceRecord[],
  available?: SelectOption[],
): RelationView {
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [busy, setBusy] = useState(false);
  // Keep the latest onLoad without re-running the search effect on every parent render.
  const onLoadRef = useRef(onLoad);
  onLoadRef.current = onLoad;

  useEffect(() => {
    const timer = setTimeout(() => setDebouncedSearch(search.trim()), SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [search]);

  // R29: the view only describes the rows it was applied to. A parent can
  // re-seed attached/available from outside (Inertia partial reload with
  // preserveState) while the shell still says page 2; those rows are page 1,
  // so the label, search and pager must follow them back. Payloads returned by
  // our own requests are recorded here and never count as an external re-seed.
  const ownData = useRef(new WeakSet<object>());
  const accept = useCallback((data: RelationManagerData | void) => {
    if (!data) return;
    if (data.attached) ownData.current.add(data.attached);
    if (data.available) ownData.current.add(data.available);
  }, []);

  const seenData = useRef({ attached, available });
  useEffect(() => {
    const prev = seenData.current;
    seenData.current = { attached, available };
    const attachedChanged = !sameRows(prev.attached, attached);
    const availableChanged = !sameRows(prev.available, available);
    if (!attachedChanged && !availableChanged) return;
    const own = (rows: unknown[] | undefined) => rows != null && ownData.current.has(rows);
    if ((!attachedChanged || own(attached)) && (!availableChanged || own(available))) return;
    setPage(1);
    setSearch("");
  }, [attached, available]);

  const queryFor = useCallback(
    (nextPage: number): RelationQuery => ({
      page: nextPage,
      perPage,
      q: debouncedSearch || undefined,
    }),
    [perPage, debouncedSearch],
  );

  const request = useCallback(
    async (nextPage: number) => {
      setPage(nextPage);
      try {
        accept(
          await onLoadRef.current?.({
            page: nextPage,
            perPage,
            q: debouncedSearch || undefined,
          }),
        );
      } catch {
        // Transports surface their own failures; the page state must settle regardless.
      }
    },
    [perPage, debouncedSearch, accept],
  );

  // perPage is part of the applied key: a new page size invalidates the shown page.
  const applied = useRef(`${perPage}:${debouncedSearch}`);
  useEffect(() => {
    const key = `${perPage}:${debouncedSearch}`;
    if (applied.current === key) return; // initial value comes from the page props
    applied.current = key;
    void request(1);
  }, [debouncedSearch, perPage, request]);

  const paging = useRef(false);
  const goToPage = useCallback(
    async (next: number) => {
      if (next < 1 || paging.current) return;
      paging.current = true;
      setBusy(true);
      try {
        await request(next);
      } finally {
        paging.current = false;
        setBusy(false);
      }
    },
    [request],
  );

  return { page, search, setSearch, busy, queryFor, request, goToPage, accept };
}

/**
 * Identity compare that treats fresh empty arrays as unchanged: parents
 * inline `[]` defaults, and that churn must not reset the view.
 */
function sameRows(a: unknown[] | undefined, b: unknown[] | undefined): boolean {
  return a === b || ((a?.length ?? 0) === 0 && (b?.length ?? 0) === 0);
}

/** Shared body: attached-record table, pivot editing, attach/create controls. */
function RelationManagerContent(props: RelationManagerProps & { view: RelationView }) {
  const {
    schema,
    attached = [],
    available = [],
    onAttach,
    onDetach,
    onUpdatePivot,
    onCreate,
    onDelete,
    onLoad,
    perPage = DEFAULT_RELATION_PER_PAGE,
    view,
  } = props;
  const { page, search, setSearch, busy, queryFor, request, goToPage, accept } = view;
  const t = useT();
  const locale = useLocale();
  const kind: RelationKind = schema.kind;
  const columns = schema.columns ?? defaultColumns(attached, t("common.name"));
  const allowCreate = schema.allowCreate !== false;
  const canDetach = schema.allowDetach !== false;
  const pivotFields = schema.pivotFields ?? [];

  const attachedIds = new Set(attached.map((r) => String(r.id ?? "")));
  const attachable = available.filter((o) => !attachedIds.has(String(o.value)));

  // One page drives both lists: the endpoint pages attached and available rows
  // with a single offset, and q narrows available rows only (server-side).
  // The page/search state itself lives in the shell (useRelationView), so it
  // survives the modal body unmounting.

  // A mutation request carries the shown query, so its response already
  // refreshes the lists. Only an emptied page needs another request: page 1.
  const afterMutation = async (data: RelationManagerData | void, list: "attached" | "available") => {
    // The response is ours: applying it must not reset the shown page (R29).
    accept(data);
    if (!onLoad) return;
    if (data == null) {
      // Legacy callback without a response: reload the shown page explicitly.
      await request(page);
      return;
    }
    const rows = list === "attached" ? data.attached : data.available;
    if ((rows?.length ?? 0) === 0 && page > 1) await request(1);
  };

  // Only paging-enabled managers send the query: legacy callbacks keep their
  // original one-argument calls, and mutation URLs stay unchanged.
  const mutationQuery = (): [] | [RelationQuery] => (onLoad ? [queryFor(page)] : []);

  const attach = async (id: string | number, pivot?: Record<string, unknown>) => {
    if (!onAttach) return;
    await afterMutation(await onAttach(id, pivot, ...mutationQuery()), "available");
  };

  const detach = async (id: string | number) => {
    if (!onDetach) return;
    await afterMutation(await onDetach(id, ...mutationQuery()), "attached");
  };

  const updatePivot = async (id: string | number, pivot: Record<string, unknown>) => {
    if (!onUpdatePivot) return;
    await afterMutation(await onUpdatePivot(id, pivot, ...mutationQuery()), "attached");
  };

  const remove = async (id: string | number) => {
    if (!onDelete) return;
    await afterMutation(await onDelete(id, ...mutationQuery()), "attached");
  };

  const create = async (values: ResourceRecord) => {
    if (!onCreate) return;
    await afterMutation(await onCreate(values, ...mutationQuery()), "attached");
  };

  return (
    <>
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
                  {t("relation.empty")}
                </TableCell>
              </TableRow>
            )}
            {attached.map((rec) => (
              <TableRow key={String(rec.id ?? JSON.stringify(rec))}>
                {columns.map((c) => (
                  <TableCell key={c.name}>
                    {formatCellValue(getPath(rec, c.name), c.type, c.format, undefined, locale)}
                  </TableCell>
                ))}
                <TableCell className="flex justify-end gap-1">
                  {pivotFields.length > 0 && onUpdatePivot && (
                    <PivotDialog
                      fields={pivotFields}
                      record={rec}
                      onSave={(pivot) => updatePivot(idOf(rec), pivot)}
                      trigger={
                        <Button type="button" variant="ghost" size="sm" aria-label={t("relation.editPivot")}>
                          <Settings2 className="size-4" />
                        </Button>
                      }
                    />
                  )}
                  {canDetach && onDetach && (kind === "belongsToMany" || kind === "morphToMany") && (
                    <ConfirmAction
                      label={t("relation.detach")}
                      title={t("relation.detach")}
                      description={t("relation.detachDescription")}
                      confirmLabel={t("relation.detach")}
                      onConfirm={() => detach(idOf(rec))}
                    >
                      <Link2Off className="size-4" />
                    </ConfirmAction>
                  )}
                  {onDelete && canDetach && (
                    <ConfirmAction
                      label={t("common.remove")}
                      title={t("common.remove")}
                      description={t("relation.deleteDescription")}
                      confirmLabel={t("common.remove")}
                      destructive
                      onConfirm={() => remove(idOf(rec))}
                    >
                      <Trash2 className="size-4" />
                    </ConfirmAction>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>

      {onLoad && (page > 1 || attached.length >= perPage) && (
        <RelationPager
          label={t("relation.attached")}
          page={page}
          busy={busy}
          canPrev={page > 1}
          canNext={hasNextRelationPage(attached, perPage)}
          onPrev={() => goToPage(page - 1)}
          onNext={() => goToPage(page + 1)}
        />
      )}

      <div className="flex flex-wrap items-center gap-2">
        {onAttach && (kind === "belongsToMany" || kind === "morphToMany") && (attachable.length > 0 || onLoad) && (
          <>
            <AttachPicker
              attachable={attachable}
              pivotFields={pivotFields}
              onAttach={attach}
              search={onLoad ? search : undefined}
              onSearchChange={onLoad ? setSearch : undefined}
            />
            {onLoad && (page > 1 || available.length >= perPage) && (
              <RelationPager
                label={t("relation.available")}
                page={page}
                busy={busy}
                canPrev={page > 1}
                canNext={hasNextRelationPage(available, perPage)}
                onPrev={() => goToPage(page - 1)}
                onNext={() => goToPage(page + 1)}
              />
            )}
          </>
        )}
        {allowCreate && onCreate && kind !== "belongsTo" && <CreateInline onCreate={create} />}
      </div>
    </>
  );
}

/** Prev/next controls for one relation list; next pages while the last page was full. */
function RelationPager({
  label,
  page,
  busy = false,
  canPrev,
  canNext,
  onPrev,
  onNext,
}: {
  label: string;
  page: number;
  /** A request is in flight: further clicks would skip a page. */
  busy?: boolean;
  canPrev: boolean;
  canNext: boolean;
  onPrev: () => void;
  onNext: () => void;
}) {
  const t = useT();
  return (
    <div className="flex items-center gap-1">
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="size-8"
        aria-label={`${t("relation.prevPage")}: ${label}`}
        disabled={busy || !canPrev}
        onClick={onPrev}
      >
        <ChevronLeft className="size-4" />
      </Button>
      <span className="text-xs text-muted-foreground">{t("relation.page", { page })}</span>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="size-8"
        aria-label={`${t("relation.nextPage")}: ${label}`}
        disabled={busy || !canNext}
        onClick={onNext}
      >
        <ChevronRight className="size-4" />
      </Button>
    </div>
  );
}

/** Modal presentation (default). */
export function RelationManager({ triggerLabel, ...props }: RelationManagerProps) {
  const { relation } = props;
  const t = useT();
  const [open, setOpen] = useState(false);
  const perPage = clampRelationPerPage(props.perPage);
  const view = useRelationView(props.onLoad, perPage, props.attached, props.available);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button type="button" variant="outline" size="sm">
          {triggerLabel ?? t("relation.manage", { relation })}
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{humanize(relation)}</DialogTitle>
        </DialogHeader>
        <RelationManagerContent {...props} perPage={perPage} view={view} />
      </DialogContent>
    </Dialog>
  );
}

export interface RelationDrawerProps extends RelationManagerProps {
  /** Edge the drawer slides from. Defaults to `right`. */
  side?: "top" | "right" | "bottom" | "left";
}

/**
 * Drawer (Sheet) presentation of {@link RelationManager} for side panels and
 * narrow viewports: identical content and callbacks, only the shell differs.
 */
export function RelationDrawer({ side = "right", ...props }: RelationDrawerProps) {
  const { relation, triggerLabel } = props;
  const t = useT();
  const [open, setOpen] = useState(false);
  const perPage = clampRelationPerPage(props.perPage);
  const view = useRelationView(props.onLoad, perPage, props.attached, props.available);
  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button type="button" variant="outline" size="sm">
          {triggerLabel ?? t("relation.manage", { relation })}
        </Button>
      </SheetTrigger>
      <SheetContent side={side} className="w-full gap-4 overflow-y-auto p-4 sm:max-w-2xl">
        <SheetHeader className="p-0">
          <SheetTitle>{humanize(relation)}</SheetTitle>
        </SheetHeader>
        <RelationManagerContent {...props} perPage={perPage} view={view} />
      </SheetContent>
    </Sheet>
  );
}

function ConfirmAction({
  label,
  title,
  description,
  confirmLabel,
  destructive,
  onConfirm,
  children,
}: {
  label: string;
  title: string;
  description: string;
  confirmLabel: string;
  destructive?: boolean;
  onConfirm: () => void | Promise<void>;
  children: React.ReactNode;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);

  async function run() {
    if (pending) return;
    setPending(true);
    try {
      await onConfirm();
      setOpen(false);
    } catch {
      toast.error(t("relation.failed"));
    } finally {
      setPending(false);
    }
  }

  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!pending) setOpen(next);
      }}
    >
      <AlertDialogTrigger asChild>
        <Button type="button" variant="ghost" size="sm" aria-label={label}>
          {children}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={pending}>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction
            variant={destructive ? "destructive" : "default"}
            disabled={pending}
            aria-busy={pending}
            // Radix closes the dialog on click; keep it mounted until the request settles.
            onClick={(e) => {
              e.preventDefault();
              void run();
            }}
          >
            {pending ? `${confirmLabel}…` : confirmLabel}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function AttachPicker({
  attachable,
  pivotFields,
  onAttach,
  search,
  onSearchChange,
}: {
  attachable: SelectOption[];
  pivotFields: FieldSchema[];
  onAttach: (id: string | number, pivot?: Record<string, unknown>) => void | Promise<void>;
  /** Controlled search term; rendered only when `onSearchChange` is provided. */
  search?: string;
  onSearchChange?: (value: string) => void;
}) {
  const [value, setValue] = useState("");
  const [pivot, setPivot] = useState<Record<string, unknown>>({});
  const [pending, setPending] = useState(false);
  const searchId = useId();
  const t = useT();
  return (
    <div className="flex flex-wrap items-end gap-2">
      {onSearchChange && (
        <div className="flex flex-col gap-1">
          <Label htmlFor={searchId} className="text-xs">
            {t("relation.searchAvailable")}
          </Label>
          <Input
            id={searchId}
            type="search"
            className="h-8 w-48"
            placeholder={t("common.searchPlaceholder")}
            value={search ?? ""}
            onChange={(e) => onSearchChange(e.target.value)}
          />
        </div>
      )}
      <div className="flex flex-col gap-1">
        <Label className="text-xs">{t("relation.record")}</Label>
        <Select
          value={value}
          onValueChange={(v) => {
            setValue(v);
            setPivot({});
          }}
        >
          <SelectTrigger className="h-8 w-48">
            <SelectValue placeholder={t("relation.selectPlaceholder")} />
          </SelectTrigger>
          <SelectContent>
            {attachable.map((o) => (
              <SelectItem key={String(o.value)} value={String(o.value)}>
                {o.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {pivotFields.map((f) => {
        const name = pivotFieldName(f);
        return (
          <PivotFieldInput
            key={name}
            field={f}
            value={pivot[name]}
            onChange={(v) => setPivot((prev) => ({ ...prev, [name]: v }))}
          />
        );
      })}
      <Button
        type="button"
        size="sm"
        variant="outline"
        disabled={!value || pending}
        aria-busy={pending || undefined}
        onClick={async () => {
          if (!value || pending) return;
          setPending(true);
          try {
            await onAttach(value, pivot);
            setValue("");
            setPivot({});
          } catch {
            toast.error(t("relation.failed"));
          } finally {
            setPending(false);
          }
        }}
      >
        {t("relation.attach")}
      </Button>
    </div>
  );
}

function CreateInline({ onCreate }: { onCreate: (values: ResourceRecord) => void | Promise<void> }) {
  const [name, setName] = useState("");
  // A second click must not send a second POST and create a duplicate (R30).
  const [pending, setPending] = useState(false);
  const t = useT();
  return (
    <div className="flex items-center gap-2">
      <Input
        placeholder={t("relation.namePlaceholder")}
        value={name}
        onChange={(e) => setName(e.target.value)}
        className="h-8 w-48"
      />
      <Button
        type="button"
        size="sm"
        disabled={!name || pending}
        aria-busy={pending || undefined}
        onClick={async () => {
          if (!name || pending) return;
          setPending(true);
          try {
            await onCreate({ name });
            setName("");
          } catch {
            toast.error(t("relation.failed"));
          } finally {
            setPending(false);
          }
        }}
      >
        <Plus className="mr-1 size-4" /> {t("common.create")}
      </Button>
    </div>
  );
}

function PivotDialog({
  fields,
  record,
  onSave,
  trigger,
}: {
  fields: FieldSchema[];
  record: ResourceRecord;
  onSave: (pivot: Record<string, unknown>) => void | Promise<void>;
  trigger: React.ReactNode;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const initial = (record._pivot as Record<string, unknown> | undefined) ?? {};
  const [values, setValues] = useState<Record<string, unknown>>(initial);
  const [saving, setSaving] = useState(false);

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) setValues((record._pivot as Record<string, unknown> | undefined) ?? {});
      }}
    >
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{t("relation.pivotTitle")}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-3">
          {fields.map((f) => {
            const name = pivotFieldName(f);
            return (
              <PivotFieldInput
                key={name}
                field={f}
                value={values[name]}
                onChange={(v) => setValues((prev) => ({ ...prev, [name]: v }))}
              />
            );
          })}
        </div>
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={() => setOpen(false)}>
            {t("common.cancel")}
          </Button>
          <Button
            type="button"
            disabled={saving}
            onClick={async () => {
              setSaving(true);
              try {
                await onSave(values);
                setOpen(false);
              } catch {
                toast.error(t("relation.failed"));
              } finally {
                setSaving(false);
              }
            }}
          >
            {saving ? t("common.saving") : t("common.save")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function PivotFieldInput({
  field,
  value,
  onChange,
}: {
  field: FieldSchema;
  value: unknown;
  onChange: (value: unknown) => void;
}) {
  const name = pivotFieldName(field);
  const label = field.label ?? humanize(name);
  if (field.type === "hidden") return null;
  if (field.type === "switch" || field.type === "checkbox") {
    return (
      <label className="flex items-center gap-2 text-sm">
        <Checkbox checked={value === true || value === "1"} onCheckedChange={(v) => onChange(v === true)} />
        {label}
      </label>
    );
  }
  if (field.type === "select" || field.type === "relation" || field.type === "dropdown") {
    const options = normalizeRawOptions((field.options ?? []) as RawOptions);
    return (
      <div className="flex flex-col gap-1">
        <Label className="text-xs">{label}</Label>
        <Select value={value == null ? "" : String(value)} onValueChange={(v) => onChange(v)}>
          <SelectTrigger className="h-8">
            <SelectValue placeholder="—" />
          </SelectTrigger>
          <SelectContent>
            {options.map((o) => (
              <SelectItem key={String(o.value)} value={String(o.value)}>
                {o.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-1">
      <Label className="text-xs">{label}</Label>
      <Input
        className="h-8"
        type={
          field.type === "number"
            ? "number"
            : field.type === "date"
              ? "date"
              : field.type === "datetime"
                ? "datetime-local"
                : "text"
        }
        value={value == null ? "" : String(value)}
        onChange={(e) =>
          onChange(field.type === "number" && e.target.value !== "" ? Number(e.target.value) : e.target.value)
        }
      />
    </div>
  );
}

function pivotFieldName(field: FieldSchema): string {
  return String(field.name ?? "");
}

function defaultColumns(attached: ResourceRecord[], nameLabel: string): ColumnSchema[] {
  if (attached.length === 0) return [{ name: "name", label: nameLabel }];
  const keys = Object.keys(attached[0]).filter(
    (k) => k !== "id" && k !== "_pivot" && typeof attached[0][k] !== "object",
  );
  const cols = keys.slice(0, 4).map((k) => ({ name: k, label: humanize(k) }));
  return cols.length ? cols : [{ name: "name", label: nameLabel }];
}

function idOf(rec: ResourceRecord): string | number {
  return (rec.id as string | number) ?? "";
}
