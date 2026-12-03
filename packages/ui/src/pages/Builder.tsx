/**
 * Builder (Phase 3) — visual constructor at /admin/builder (dev only).
 * Tabs: Database / Resource / Navigation & Permissions.
 * Talks to dev-only builder API; saves strictly to admin/resources/{name}.yaml.
 */
import { useState, useMemo } from "react";
import { toast } from "sonner";
import { AppLayout } from "@/layout/AppLayout";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ListEngine } from "@/engines/list/ListEngine";
import { FormEngine } from "@/engines/form/FormEngine";
import type {
  BuilderProps,
  ColumnSchema,
  DbColumnInfo,
  FieldSchema,
  FormFields,
  PermissionKey,
  ResourceSchema,
  SchemaChange,
  TableInfo,
} from "@quaestor/spec";

const API = "/admin/builder";

export default function Builder(props: BuilderProps) {
  const { environment } = props;
  return (
    <AppLayout title="Quaestor" navigation={[]} breadcrumbs={[{ label: "Builder" }]}>
      <div className="mb-4 flex items-center justify-between">
        <h1 className="text-2xl font-semibold">Builder</h1>
        <Badge variant="outline">{environment ?? "local"}</Badge>
      </div>
      <Tabs defaultValue={props.tab ?? "database"}>
        <TabsList>
          <TabsTrigger value="database">Database</TabsTrigger>
          <TabsTrigger value="resource">Resource</TabsTrigger>
          <TabsTrigger value="navigation">Navigation &amp; Permissions</TabsTrigger>
        </TabsList>

        <TabsContent value="database" className="mt-4">
          <DatabaseTab initialTables={props.tables ?? []} />
        </TabsContent>
        <TabsContent value="resource" className="mt-4">
          <ResourceTab initial={props.resource} />
        </TabsContent>
        <TabsContent value="navigation" className="mt-4">
          <NavigationTab initial={props.resource} initialKeys={props.permissionKeys ?? []} navigation={props.navigation ?? []} />
        </TabsContent>
      </Tabs>
    </AppLayout>
  );
}

/* ---------------- Database tab ---------------- */

function DatabaseTab({ initialTables }: { initialTables: TableInfo[] }) {
  const [tables, setTables] = useState<TableInfo[]>(initialTables);
  const [current, setCurrent] = useState<TableInfo | null>(initialTables[0] ?? null);
  const [desired, setDesired] = useState<TableInfo | null>(initialTables[0] ? clone(initialTables[0]) : null);
  const [diff, setDiff] = useState<SchemaChange[]>([]);
  const [sql, setSql] = useState("");
  const [busy, setBusy] = useState(false);

  async function reload() {
    const r = await fetch(`${API}/tables`);
    const j = await r.json();
    setTables(j.tables ?? []);
  }

  async function selectTable(name: string) {
    const r = await fetch(`${API}/introspect`, { method: "POST", headers: jsonHeaders, body: JSON.stringify({ name }) });
    const t: TableInfo = await r.json();
    setCurrent(t);
    setDesired(clone(t));
    setDiff([]);
    setSql("");
  }

  async function computeDiff() {
    if (!current || !desired) return;
    setBusy(true);
    try {
      const r = await fetch(`${API}/diff`, { method: "POST", headers: jsonHeaders, body: JSON.stringify({ current, desired }) });
      const j = await r.json();
      setDiff(j.changes ?? []);
      const m = await fetch(`${API}/migration`, { method: "POST", headers: jsonHeaders, body: JSON.stringify({ changes: j.changes ?? [] }) });
      setSql((await m.json()).sql ?? "");
    } finally {
      setBusy(false);
    }
  }

  async function applyMigration() {
    if (!sql) return;
    setBusy(true);
    try {
      const r = await fetch(`${API}/apply`, { method: "POST", headers: jsonHeaders, body: JSON.stringify({ sql }) });
      if (!r.ok) throw new Error(await r.text());
      toast.success("Миграция применена");
      await reload();
      await selectTable(desired?.name ?? current?.name ?? "");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Ошибка применения");
    } finally {
      setBusy(false);
    }
  }

  function updateColumn(idx: number, patch: Partial<DbColumnInfo>) {
    if (!desired) return;
    const cols = desired.columns.slice();
    cols[idx] = { ...cols[idx], ...patch };
    setDesired({ ...desired, columns: cols });
  }
  function addColumn() {
    if (!desired) return;
    setDesired({ ...desired, columns: [...desired.columns, { name: "new_column", dbType: "text", type: "text", nullable: true }] });
  }
  function removeColumn(idx: number) {
    if (!desired) return;
    setDesired({ ...desired, columns: desired.columns.filter((_, i) => i !== idx) });
  }

  return (
    <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
      <Card className="md:col-span-1">
        <CardHeader className="flex-row items-center justify-between space-y-0">
          <CardTitle>Таблицы</CardTitle>
          <Button size="sm" variant="outline" onClick={reload}>↻</Button>
        </CardHeader>
        <CardContent className="space-y-1">
          {tables.map((t) => (
            <button key={t.name} onClick={() => selectTable(t.name)}
              className={"w-full rounded px-2 py-1 text-left text-sm hover:bg-accent " + (current?.name === t.name ? "bg-accent" : "")}>
              {t.name}
            </button>
          ))}
          {tables.length === 0 && <p className="text-sm text-muted-foreground">Нет таблиц.</p>}
        </CardContent>
      </Card>

      <div className="space-y-4 md:col-span-2">
        <Card>
          <CardHeader className="flex-row items-center justify-between space-y-0">
            <CardTitle>{desired ? `Колонки: ${desired.name}` : "Выберите таблицу"}</CardTitle>
            <div className="flex gap-2">
              <Button size="sm" variant="outline" onClick={addColumn} disabled={!desired}>+ Колонка</Button>
              <Button size="sm" onClick={computeDiff} disabled={!desired || busy}>Diff</Button>
            </div>
          </CardHeader>
          <CardContent>
            {desired ? (
              <Table>
                <TableHeader>
                  <TableRow><TableHead>Имя</TableHead><TableHead>Тип</TableHead><TableHead>Nullable</TableHead><TableHead>PK</TableHead><TableHead /></TableRow>
                </TableHeader>
                <TableBody>
                  {desired.columns.map((c, idx) => (
                    <TableRow key={idx}>
                      <TableCell><Input value={c.name} onChange={(e) => updateColumn(idx, { name: e.target.value })} className="h-8" /></TableCell>
                      <TableCell><Input value={c.dbType} onChange={(e) => updateColumn(idx, { dbType: e.target.value })} className="h-8 w-32" /></TableCell>
                      <TableCell><Checkbox checked={c.nullable} onCheckedChange={(v) => updateColumn(idx, { nullable: v === true })} /></TableCell>
                      <TableCell><Checkbox checked={!!c.primary} onCheckedChange={(v) => updateColumn(idx, { primary: v === true })} /></TableCell>
                      <TableCell><Button size="sm" variant="ghost" onClick={() => removeColumn(idx)}>✕</Button></TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            ) : <p className="text-sm text-muted-foreground">Выберите таблицу.</p>}
          </CardContent>
        </Card>

        <Card>
          <CardHeader><CardTitle>Diff миграции ({diff.length})</CardTitle></CardHeader>
          <CardContent className="space-y-2">
            {diff.map((c, i) => <Badge key={i} variant="secondary">{c.type} {c.table} {c.column?.name ?? c.to ?? ""}</Badge>)}
            {diff.length === 0 && <p className="text-sm text-muted-foreground">Нет изменений. Нажмите Diff.</p>}
            <pre className="max-h-48 overflow-auto rounded bg-muted p-2 text-xs">{sql || "—"}</pre>
            <Button size="sm" variant="destructive" onClick={applyMigration} disabled={!sql || busy}>Применить миграцию</Button>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

/* ---------------- Resource tab ---------------- */

function ResourceTab({ initial }: { initial?: ResourceSchema }) {
  const [res, setRes] = useState<ResourceSchema>(initial ?? { resource: "new_resource", table: "new_table", label: "Новый ресурс" });
  const [saving, setSaving] = useState(false);

  const formFields: FormFields = useMemo(() => res.form?.fields ?? {}, [res.form]);
  const columns: ColumnSchema[] = useMemo(() => res.list?.columns ?? [], [res.list]);

  async function save() {
    setSaving(true);
    try {
      const r = await fetch(`${API}/resource`, { method: "POST", headers: jsonHeaders, body: JSON.stringify(res) });
      if (!r.ok) throw new Error(await r.text());
      const j = await r.json();
      toast.success("YAML сохранён: " + (j.path ?? ""));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Ошибка сохранения");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <div className="space-y-4">
        <Card>
          <CardHeader><CardTitle>Ресурс</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            <div><Label>resource</Label><Input value={res.resource} onChange={(e) => setRes({ ...res, resource: e.target.value })} /></div>
            <div><Label>table</Label><Input value={res.table} onChange={(e) => setRes({ ...res, table: e.target.value })} /></div>
            <div><Label>label</Label><Input value={res.label} onChange={(e) => setRes({ ...res, label: e.target.value })} /></div>
            <div><Label>icon</Label><Input value={res.icon ?? ""} onChange={(e) => setRes({ ...res, icon: e.target.value })} /></div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center justify-between space-y-0"><CardTitle>Колонки списка</CardTitle>
            <Button size="sm" variant="outline" onClick={() => setRes({ ...res, list: { ...res.list, columns: [...columns, { name: "new", label: "New", sortable: false }] } })}>+</Button></CardHeader>
          <CardContent className="space-y-1">
            {columns.map((c, i) => (
              <div key={i} className="flex items-center gap-2">
                <Input className="h-8" value={c.name} onChange={(e) => setRes({ ...res, list: { ...res.list, columns: replace(columns, i, { ...c, name: e.target.value }) } })} />
                <Input className="h-8" value={c.label ?? ""} onChange={(e) => setRes({ ...res, list: { ...res.list, columns: replace(columns, i, { ...c, label: e.target.value }) } })} />
                <Checkbox checked={!!c.sortable} onCheckedChange={(v) => setRes({ ...res, list: { ...res.list, columns: replace(columns, i, { ...c, sortable: v === true }) } })} />
                <Button size="sm" variant="ghost" onClick={() => setRes({ ...res, list: { ...res.list, columns: columns.filter((_, j) => j !== i) } })}>✕</Button>
              </div>
            ))}
          </CardContent>
        </Card>

        <Card>
          <CardHeader><CardTitle>Поля формы</CardTitle></CardHeader>
          <CardContent className="space-y-1">
            {Object.entries(formFields).map(([name, f], i) => (
              <div key={i} className="flex items-center gap-2">
                <Input className="h-8 w-32" value={name} readOnly />
                <Input className="h-8" value={f.label ?? ""} placeholder="label" onChange={(e) => setRes({ ...res, form: { ...res.form, fields: { ...formFields, [name]: { ...f, label: e.target.value } } } })} />
                <Input className="h-8 w-28" value={f.type} onChange={(e) => setRes({ ...res, form: { ...res.form, fields: { ...formFields, [name]: { ...f, type: e.target.value } } } })} />
              </div>
            ))}
            {Object.keys(formFields).length === 0 && <p className="text-sm text-muted-foreground">Нет полей.</p>}
          </CardContent>
        </Card>

        <Button onClick={save} disabled={saving}>{saving ? "Сохранение…" : "Сохранить YAML"}</Button>
      </div>

      {/* live preview */}
      <div className="space-y-4">
        <Card><CardHeader><CardTitle>Превью списка</CardTitle></CardHeader><CardContent>
          <ListEngine mock resource={res} records={{ data: [sampleRecord(res)], total: 1, perPage: 15, currentPage: 1, lastPage: 1, from: 1, to: 1 }}
            query={{ page: 1, perPage: 15, filters: {} }} baseUrl={"/admin/" + res.resource} />
        </CardContent></Card>
        <Card><CardHeader><CardTitle>Превью формы</CardTitle></CardHeader><CardContent>
          <FormEngine resource={res} mode="create" submitUrl="#" baseUrl={"/admin/" + res.resource} onSubmit={() => {}} />
        </CardContent></Card>
      </div>
    </div>
  );
}

/* ---------------- Navigation & Permissions tab ---------------- */

function NavigationTab({ initial, initialKeys, navigation }: { initial?: ResourceSchema; initialKeys: PermissionKey[]; navigation: { label: string; items: unknown[] }[] }) {
  const [group, setGroup] = useState(initial?.navigation?.group ?? "");
  const [order, setOrder] = useState(initial?.navigation?.order ?? 0);
  const [view, setView] = useState(initial?.permissions?.view ?? "");
  const [manage, setManage] = useState(initial?.permissions?.manage ?? "");
  const [keys, setKeys] = useState<PermissionKey[]>(initialKeys);

  async function generateKeys() {
    const res = { resource: initial?.resource ?? "resource", label: initial?.label ?? "", permissions: { view, manage } };
    const r = await fetch(`${API}/permissions`, { method: "POST", headers: jsonHeaders, body: JSON.stringify(res) });
    const j = await r.json();
    setKeys(j.permissions ?? []);
    toast.success("Ключи прав сгенерированы");
  }

  return (
    <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
      <Card>
        <CardHeader><CardTitle>Навигация</CardTitle></CardHeader>
        <CardContent className="space-y-3">
          <div><Label>Группа меню</Label><Input value={group} onChange={(e) => setGroup(e.target.value)} placeholder="Telemetry" /></div>
          <div><Label>Порядок</Label><Input type="number" value={order} onChange={(e) => setOrder(Number(e.target.value))} /></div>
          <div className="text-sm text-muted-foreground">Существующие группы: {navigation.map((n) => n.label).join(", ") || "—"}</div>
        </CardContent>
      </Card>
      <Card>
        <CardHeader className="flex-row items-center justify-between space-y-0"><CardTitle>Ключи прав</CardTitle><Button size="sm" onClick={generateKeys}>Сгенерировать</Button></CardHeader>
        <CardContent className="space-y-3">
          <div><Label>view</Label><Input value={view} onChange={(e) => setView(e.target.value)} placeholder="telemetry.sensors.view" /></div>
          <div><Label>manage</Label><Input value={manage} onChange={(e) => setManage(e.target.value)} placeholder="telemetry.sensors.manage" /></div>
          <div className="flex flex-wrap gap-1">{keys.map((k) => <Badge key={k.key} variant="secondary">{k.key}</Badge>)}</div>
        </CardContent>
      </Card>
    </div>
  );
}

/* ---------------- helpers ---------------- */

const jsonHeaders = { "Content-Type": "application/json" };

function clone<T>(v: T): T { return JSON.parse(JSON.stringify(v)); }
function replace<T>(arr: T[], i: number, v: T): T[] { const c = arr.slice(); c[i] = v; return c; }
function sampleRecord(res: ResourceSchema): Record<string, unknown> {
  const rec: Record<string, unknown> = { id: 1 };
  for (const c of res.list?.columns ?? []) if (c.name !== "id") rec[c.name.split(".")[0]] = c.type === "number" ? 0 : c.type === "switch" ? true : "—";
  return rec;
}

export type { FieldSchema };
