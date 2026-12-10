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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ListEngine } from "@/engines/list/ListEngine";
import { FormEngine } from "@/engines/form/FormEngine";
import { humanize } from "@/lib/format";
import { jsonHeaders } from "@/lib/http";
import { widgetRegistry } from "@/widgets/widget-registry";
import type {
  BuilderProps,
  ColumnSchema,
  DbColumnInfo,
  FieldSchema,
  FieldSpan,
  FilterSchema,
  FilterType,
  FormFields,
  PermissionKey,
  ResourceSchema,
  SchemaChange,
  TableInfo,
} from "@quaestor/spec";

const SPANS: FieldSpan[] = ["left", "right", "full", "adaptive", "auto"];
const FILTER_TYPES: FilterType[] = ["checkbox", "switch", "select", "relation", "text", "date"];

export default function Builder(props: BuilderProps) {
  const { environment } = props;
  // Honor a custom Adapter.BaseURL instead of hardcoding /admin.
  const base = (props.baseUrl ?? "/admin").replace(/\/$/, "");
  const api = `${base}/builder`;
  // Single source of truth: the widget registry (no duplicated type list).
  const widgetTypes = useMemo(() => widgetRegistry.list(), []);
  const [tab, setTab] = useState<"database" | "resource" | "navigation">(props.tab ?? "database");
  const [res, setRes] = useState<ResourceSchema>(
    props.resource ?? { resource: "new_resource", table: "new_table", label: "Новый ресурс" },
  );
  const [saving, setSaving] = useState(false);
  const [savedCrudUrl, setSavedCrudUrl] = useState<string | null>(null);

  async function saveResource() {
    setSaving(true);
    try {
      const r = await fetch(`${api}/resource`, { method: "POST", headers: jsonHeaders, body: JSON.stringify(res) });
      if (!r.ok) throw new Error(await r.text());
      const j = await r.json();
      setSavedCrudUrl(j.crudUrl ?? `/admin/${res.resource}`);
      toast.success("YAML сохранён: " + (j.path ?? ""));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Ошибка сохранения");
    } finally {
      setSaving(false);
    }
  }

  function handleUseTable(table: TableInfo) {
    setRes(resourceFromTable(table));
    setSavedCrudUrl(null);
    setTab("resource");
    toast.success(`Ресурс заполнен из таблицы ${table.name}`);
  }

  return (
    <AppLayout
      title="Quaestor"
      navigation={props.navigation ?? []}
      permissions={props.permissions}
      currentUrl={props.currentUrl}
      flash={props.flash}
      navigationConfig={props.navigationConfig}
      branding={props.branding}
      breadcrumbs={[{ label: "Builder" }]}
    >
      <div className="mb-4 flex items-center justify-between">
        <h1 className="text-2xl font-semibold">Builder</h1>
        <div className="flex items-center gap-2">
          {savedCrudUrl && (
            <Button size="sm" variant="outline" asChild>
              <a href={savedCrudUrl}>Открыть CRUD</a>
            </Button>
          )}
          <Badge variant="outline">{environment ?? "local"}</Badge>
        </div>
      </div>

      <Tabs value={tab} onValueChange={(v) => setTab(v as typeof tab)}>
        <TabsList>
          <TabsTrigger value="database">Database</TabsTrigger>
          <TabsTrigger value="resource">Resource</TabsTrigger>
          <TabsTrigger value="navigation">Navigation &amp; Permissions</TabsTrigger>
        </TabsList>

        <TabsContent value="database" className="mt-4">
          <DatabaseTab api={api} initialTables={props.tables ?? []} onUseTable={handleUseTable} />
        </TabsContent>
        <TabsContent value="resource" className="mt-4">
          <ResourceTab api={api} widgetTypes={widgetTypes} res={res} setRes={setRes} onSave={saveResource} saving={saving} savedCrudUrl={savedCrudUrl} />
        </TabsContent>
        <TabsContent value="navigation" className="mt-4">
          <NavigationTab
            api={api}
            res={res}
            setRes={setRes}
            initialKeys={props.permissionKeys ?? []}
            navigation={props.navigation ?? []}
            onSave={saveResource}
            saving={saving}
          />
        </TabsContent>
      </Tabs>
    </AppLayout>
  );
}

/* ---------------- Database tab ---------------- */

function DatabaseTab({ api, initialTables, onUseTable }: { api: string; initialTables: TableInfo[]; onUseTable: (t: TableInfo) => void }) {
  const [tables, setTables] = useState<TableInfo[]>(initialTables);
  const [current, setCurrent] = useState<TableInfo | null>(initialTables[0] ?? null);
  const [desired, setDesired] = useState<TableInfo | null>(initialTables[0] ? clone(initialTables[0]) : null);
  const [creatingNew, setCreatingNew] = useState(false);
  const [newTableName, setNewTableName] = useState("");
  const [diff, setDiff] = useState<SchemaChange[]>([]);
  const [sql, setSql] = useState("");
  const [busy, setBusy] = useState(false);

  async function reload() {
    const r = await fetch(`${api}/tables`);
    const j = await r.json();
    setTables(j.tables ?? []);
  }

  async function selectTable(name: string) {
    setCreatingNew(false);
    const r = await fetch(`${api}/introspect`, { method: "POST", headers: jsonHeaders, body: JSON.stringify({ name }) });
    const t: TableInfo = await r.json();
    setCurrent(t);
    setDesired(clone(t));
    setDiff([]);
    setSql("");
  }

  function startNewTable() {
    setCreatingNew(true);
    setCurrent(null);
    setNewTableName("new_table");
    setDesired({
      name: "new_table",
      columns: [
        { name: "title", dbType: "varchar", type: "text", nullable: false, length: 255 },
        { name: "is_active", dbType: "boolean", type: "switch", nullable: false },
      ],
    });
    setDiff([]);
    setSql("");
  }

  async function createNewTable(apply: boolean) {
    if (!desired) return;
    const tablePayload: TableInfo = { ...desired, name: newTableName.trim() || desired.name };
    setBusy(true);
    try {
      const r = await fetch(`${api}/table`, {
        method: "POST",
        headers: jsonHeaders,
        body: JSON.stringify({ table: tablePayload, apply }),
      });
      if (!r.ok) throw new Error(await r.text());
      const j = await r.json();
      setSql(j.sql ?? "");
      if (apply) {
        toast.success(`Таблица ${tablePayload.name} создана`);
        setCreatingNew(false);
        await reload();
        await selectTable(tablePayload.name);
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Ошибка создания таблицы");
    } finally {
      setBusy(false);
    }
  }

  async function computeDiff() {
    if (!current || !desired) return;
    setBusy(true);
    try {
      const r = await fetch(`${api}/diff`, { method: "POST", headers: jsonHeaders, body: JSON.stringify({ current, desired }) });
      const j = await r.json();
      setDiff(j.changes ?? []);
      const m = await fetch(`${api}/migration`, { method: "POST", headers: jsonHeaders, body: JSON.stringify({ changes: j.changes ?? [] }) });
      setSql((await m.json()).sql ?? "");
    } finally {
      setBusy(false);
    }
  }

  async function applyMigration() {
    if (!diff.length) return;
    setBusy(true);
    try {
      // Guardrail: send the schema diff, not SQL; the server generates SQL.
      const r = await fetch(`${api}/apply`, { method: "POST", headers: jsonHeaders, body: JSON.stringify({ changes: diff }) });
      if (!r.ok) throw new Error(await r.text());
      toast.success("Миграция применена");
      await reload();
      const targetName = desired?.name ?? current?.name;
      if (targetName) await selectTable(targetName);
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
          <div className="flex gap-1">
            <Button size="sm" variant="outline" onClick={startNewTable}>+ Таблица</Button>
            <Button size="sm" variant="outline" onClick={reload} aria-label="Обновить таблицы">↻</Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-1">
          {tables.map((t) => (
            <Button
              key={t.name}
              type="button"
              size="sm"
              variant={!creatingNew && current?.name === t.name ? "secondary" : "ghost"}
              onClick={() => selectTable(t.name)}
              className="w-full justify-start"
            >
              {t.name}
            </Button>
          ))}
          {tables.length === 0 && <p className="text-sm text-muted-foreground">Нет таблиц.</p>}
        </CardContent>
      </Card>

      <div className="space-y-4 md:col-span-2">
        <Card>
          <CardHeader className="flex-row flex-wrap items-center justify-between gap-2 space-y-0">
            <CardTitle>{creatingNew ? "Новая таблица" : desired ? `Колонки: ${desired.name}` : "Выберите таблицу"}</CardTitle>
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="outline" onClick={addColumn} disabled={!desired}>+ Колонка</Button>
              {creatingNew ? (
                <>
                  <Button size="sm" variant="outline" onClick={() => createNewTable(false)} disabled={!desired || busy}>SQL</Button>
                  <Button size="sm" onClick={() => createNewTable(true)} disabled={!desired || busy}>Создать таблицу</Button>
                </>
              ) : (
                <>
                  <Button size="sm" variant="outline" onClick={() => desired && onUseTable(desired)} disabled={!desired}>Создать ресурс из таблицы</Button>
                  <Button size="sm" onClick={computeDiff} disabled={!desired || busy}>Diff</Button>
                </>
              )}
            </div>
          </CardHeader>
          <CardContent className="space-y-3">
            {creatingNew && (
              <div className="max-w-xs">
                <Label>Имя новой таблицы</Label>
                <Input
                  value={newTableName}
                  onChange={(e) => {
                    setNewTableName(e.target.value);
                    if (desired) setDesired({ ...desired, name: e.target.value });
                  }}
                />
              </div>
            )}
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
            ) : <p className="text-sm text-muted-foreground">Выберите или создайте таблицу.</p>}
          </CardContent>
        </Card>

        <Card>
          <CardHeader><CardTitle>Diff миграции ({diff.length})</CardTitle></CardHeader>
          <CardContent className="space-y-2">
            <div className="flex flex-wrap gap-1">
              {diff.map((c, i) => <Badge key={i} variant="secondary">{c.type} {c.table} {c.column?.name ?? c.to ?? ""}</Badge>)}
            </div>
            {diff.length === 0 && !sql && <p className="text-sm text-muted-foreground">Нет изменений. Нажмите Diff.</p>}
            <pre className="max-h-48 overflow-auto rounded bg-muted p-2 text-xs">{sql || "—"}</pre>
            {!creatingNew && (
              <Button size="sm" variant="destructive" onClick={applyMigration} disabled={!diff.length || busy}>Применить миграцию</Button>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

/* ---------------- Resource tab ---------------- */

interface ResourceTabProps {
  api: string;
  widgetTypes: string[];
  res: ResourceSchema;
  setRes: (next: ResourceSchema) => void;
  onSave: () => Promise<void>;
  saving: boolean;
  savedCrudUrl: string | null;
}

function ResourceTab({ api, widgetTypes, res, setRes, onSave, saving, savedCrudUrl }: ResourceTabProps) {
  const [newFieldName, setNewFieldName] = useState("");
  const [modelStub, setModelStub] = useState("");

  const formFields: FormFields = useMemo(() => res.form?.fields ?? {}, [res.form]);
  const columns: ColumnSchema[] = useMemo(() => res.list?.columns ?? [], [res.list]);
  const filters: FilterSchema[] = useMemo(() => res.list?.filters ?? [], [res.list]);

  function addField() {
    const key = newFieldName.trim() || `field_${Object.keys(formFields).length + 1}`;
    if (formFields[key]) {
      toast.error(`Поле ${key} уже существует`);
      return;
    }
    setRes({
      ...res,
      form: {
        ...res.form,
        fields: { ...formFields, [key]: { label: humanize(key), type: "text", span: "full" } },
      },
    });
    setNewFieldName("");
  }

  function removeField(name: string) {
    const next = { ...formFields };
    delete next[name];
    setRes({ ...res, form: { ...res.form, fields: next } });
  }

  async function generateModel() {
    try {
      const r = await fetch(`${api}/model`, { method: "POST", headers: jsonHeaders, body: JSON.stringify(res) });
      if (!r.ok) throw new Error(await r.text());
      const j = await r.json();
      setModelStub(j.model ?? "");
      toast.success("Модель сгенерирована");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Ошибка генерации модели");
    }
  }

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <div className="space-y-4">
        <Card>
          <CardHeader><CardTitle>Ресурс</CardTitle></CardHeader>
          <CardContent className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div><Label>resource</Label><Input value={res.resource} onChange={(e) => setRes({ ...res, resource: e.target.value })} /></div>
            <div><Label>table</Label><Input value={res.table} onChange={(e) => setRes({ ...res, table: e.target.value })} /></div>
            <div><Label>label</Label><Input value={res.label} onChange={(e) => setRes({ ...res, label: e.target.value })} /></div>
            <div><Label>icon</Label><Input value={res.icon ?? ""} onChange={(e) => setRes({ ...res, icon: e.target.value })} /></div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center justify-between space-y-0">
            <CardTitle>Колонки списка</CardTitle>
            <Button
              size="sm"
              variant="outline"
              onClick={() => setRes({ ...res, list: { ...res.list, columns: [...columns, { name: "new_col", label: "New", type: "text", sortable: false }] } })}
            >
              + Колонка
            </Button>
          </CardHeader>
          <CardContent className="space-y-1">
            {columns.map((c, i) => (
              <div key={i} className="flex items-center gap-2">
                <Input className="h-8" value={c.name} onChange={(e) => setRes({ ...res, list: { ...res.list, columns: replace(columns, i, { ...c, name: e.target.value }) } })} />
                <Input className="h-8" value={c.label ?? ""} onChange={(e) => setRes({ ...res, list: { ...res.list, columns: replace(columns, i, { ...c, label: e.target.value }) } })} />
                <Checkbox checked={!!c.sortable} onCheckedChange={(v) => setRes({ ...res, list: { ...res.list, columns: replace(columns, i, { ...c, sortable: v === true }) } })} />
                <Button size="sm" variant="ghost" onClick={() => setRes({ ...res, list: { ...res.list, columns: columns.filter((_, j) => j !== i) } })}>✕</Button>
              </div>
            ))}
            {columns.length === 0 && <p className="text-sm text-muted-foreground">Нет колонок.</p>}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center justify-between space-y-0">
            <CardTitle>Фильтры</CardTitle>
            <Button
              size="sm"
              variant="outline"
              onClick={() => setRes({ ...res, list: { ...res.list, filters: [...filters, { name: "is_active", label: "Активен", type: "checkbox" }] } })}
            >
              + Фильтр
            </Button>
          </CardHeader>
          <CardContent className="space-y-1">
            {filters.map((f, i) => (
              <div key={i} className="flex items-center gap-2">
                <Input className="h-8" value={f.name} onChange={(e) => setRes({ ...res, list: { ...res.list, filters: replace(filters, i, { ...f, name: e.target.value }) } })} />
                <Input className="h-8" value={f.label ?? ""} placeholder="label" onChange={(e) => setRes({ ...res, list: { ...res.list, filters: replace(filters, i, { ...f, label: e.target.value }) } })} />
                <Select value={f.type} onValueChange={(v) => setRes({ ...res, list: { ...res.list, filters: replace(filters, i, { ...f, type: v }) } })}>
                  <SelectTrigger className="h-8 w-28"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    {FILTER_TYPES.map((t) => <SelectItem key={t} value={t}>{t}</SelectItem>)}
                  </SelectContent>
                </Select>
                <Button size="sm" variant="ghost" onClick={() => setRes({ ...res, list: { ...res.list, filters: filters.filter((_, j) => j !== i) } })}>✕</Button>
              </div>
            ))}
            {filters.length === 0 && <p className="text-sm text-muted-foreground">Нет фильтров.</p>}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row flex-wrap items-center justify-between gap-2 space-y-0">
            <CardTitle>Поля формы</CardTitle>
            <div className="flex items-center gap-2">
              <Input
                className="h-8 w-36"
                placeholder="Имя поля…"
                value={newFieldName}
                onChange={(e) => setNewFieldName(e.target.value)}
              />
              <Button size="sm" variant="outline" onClick={addField}>+ Поле</Button>
            </div>
          </CardHeader>
          <CardContent className="space-y-2">
            {Object.entries(formFields).map(([name, f]) => (
              <div key={name} className="flex flex-wrap items-center gap-2">
                <Input className="h-8 w-28" value={name} readOnly />
                <Input
                  className="h-8 min-w-28 flex-1"
                  value={f.label ?? ""}
                  placeholder="label"
                  onChange={(e) => setRes({ ...res, form: { ...res.form, fields: { ...formFields, [name]: { ...f, label: e.target.value } } } })}
                />
                <Select
                  value={f.type}
                  onValueChange={(v) => setRes({ ...res, form: { ...res.form, fields: { ...formFields, [name]: { ...f, type: v } } } })}
                >
                  <SelectTrigger className="h-8 w-28"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    {widgetTypes.map((t) => <SelectItem key={t} value={t}>{t}</SelectItem>)}
                  </SelectContent>
                </Select>
                <Select
                  value={f.span ?? "full"}
                  onValueChange={(v) => setRes({ ...res, form: { ...res.form, fields: { ...formFields, [name]: { ...f, span: v as FieldSpan } } } })}
                >
                  <SelectTrigger className="h-8 w-24"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    {SPANS.map((s) => <SelectItem key={s} value={s}>{s}</SelectItem>)}
                  </SelectContent>
                </Select>
                <Input
                  className="h-8 w-28"
                  value={f.rules ?? ""}
                  placeholder="rules"
                  onChange={(e) => setRes({ ...res, form: { ...res.form, fields: { ...formFields, [name]: { ...f, rules: e.target.value || undefined } } } })}
                />
                <Button size="sm" variant="ghost" onClick={() => removeField(name)} aria-label={`Удалить ${name}`}>✕</Button>
              </div>
            ))}
            {Object.keys(formFields).length === 0 && <p className="text-sm text-muted-foreground">Нет полей.</p>}
          </CardContent>
        </Card>

        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={onSave} disabled={saving}>{saving ? "Сохранение…" : "Сохранить YAML"}</Button>
          <Button variant="outline" onClick={generateModel}>Сгенерировать модель</Button>
          {savedCrudUrl && (
            <Button variant="secondary" asChild>
              <a href={savedCrudUrl}>Открыть CRUD</a>
            </Button>
          )}
        </div>

        {modelStub && (
          <Card>
            <CardHeader><CardTitle>Модель (stub)</CardTitle></CardHeader>
            <CardContent><pre className="max-h-48 overflow-auto rounded bg-muted p-2 text-xs">{modelStub}</pre></CardContent>
          </Card>
        )}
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

interface NavigationTabProps {
  api: string;
  res: ResourceSchema;
  setRes: (next: ResourceSchema) => void;
  initialKeys: PermissionKey[];
  navigation: { label: string; items: unknown[] }[];
  onSave: () => Promise<void>;
  saving: boolean;
}

function NavigationTab({ api, res, setRes, initialKeys, navigation, onSave, saving }: NavigationTabProps) {
  const [keys, setKeys] = useState<PermissionKey[]>(initialKeys);

  const group = res.navigation?.group ?? "";
  const order = res.navigation?.order ?? 0;
  const view = res.permissions?.view ?? "";
  const manage = res.permissions?.manage ?? "";

  async function generateKeys() {
    const r = await fetch(`${api}/permissions`, {
      method: "POST",
      headers: jsonHeaders,
      body: JSON.stringify({ resource: res.resource, label: res.label, permissions: { view, manage } }),
    });
    const j = await r.json();
    const generated: PermissionKey[] = j.permissions ?? [];
    setKeys(generated);
    const vKey = generated.find((k) => k.action === "view")?.key ?? view;
    const mKey = generated.find((k) => k.action === "manage")?.key ?? manage;
    setRes({ ...res, permissions: { ...res.permissions, view: vKey, manage: mKey } });
    toast.success("Ключи прав сгенерированы");
  }

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <Card>
          <CardHeader><CardTitle>Навигация</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            <div>
              <Label>Группа меню</Label>
              <Input
                value={group}
                onChange={(e) => setRes({ ...res, navigation: { ...res.navigation, group: e.target.value || undefined } })}
                placeholder="Telemetry"
              />
            </div>
            <div>
              <Label>Порядок</Label>
              <Input
                type="number"
                value={order}
                onChange={(e) => setRes({ ...res, navigation: { ...res.navigation, order: Number(e.target.value) } })}
              />
            </div>
            <div className="text-sm text-muted-foreground">Существующие группы: {navigation.map((n) => n.label).join(", ") || "—"}</div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="flex-row items-center justify-between space-y-0">
            <CardTitle>Ключи прав</CardTitle>
            <Button size="sm" onClick={generateKeys}>Сгенерировать</Button>
          </CardHeader>
          <CardContent className="space-y-3">
            <div>
              <Label>view</Label>
              <Input
                value={view}
                onChange={(e) => setRes({ ...res, permissions: { ...res.permissions, view: e.target.value || undefined } })}
                placeholder="todos.todos.view"
              />
            </div>
            <div>
              <Label>manage</Label>
              <Input
                value={manage}
                onChange={(e) => setRes({ ...res, permissions: { ...res.permissions, manage: e.target.value || undefined } })}
                placeholder="todos.todos.manage"
              />
            </div>
            <div className="flex flex-wrap gap-1">{keys.map((k) => <Badge key={k.key} variant="secondary">{k.key}</Badge>)}</div>
          </CardContent>
        </Card>
      </div>
      <Button onClick={onSave} disabled={saving}>{saving ? "Сохранение…" : "Сохранить YAML"}</Button>
    </div>
  );
}

/* ---------------- helpers ---------------- */

function clone<T>(v: T): T { return JSON.parse(JSON.stringify(v)); }
function replace<T>(arr: T[], i: number, v: T): T[] { const c = arr.slice(); c[i] = v; return c; }
function sampleRecord(res: ResourceSchema): Record<string, unknown> {
  const rec: Record<string, unknown> = { id: 1 };
  for (const c of res.list?.columns ?? []) if (c.name !== "id") rec[c.name.split(".")[0]] = c.type === "number" ? 0 : c.type === "switch" ? true : "—";
  return rec;
}

function resourceFromTable(table: TableInfo): ResourceSchema {
  const fkByCol = new Map((table.foreignKeys ?? []).map((fk) => [fk.column, fk]));
  const columns: ColumnSchema[] = table.columns.map((c) => {
    const fk = fkByCol.get(c.name);
    if (fk) {
      const rel = c.name.replace(/_id$/, "");
      return { name: `${rel}.name`, label: humanize(rel), type: "relation", relation: rel };
    }
    return {
      name: c.name,
      label: c.name === "id" ? "ID" : humanize(c.name),
      type: c.type === "switch" ? "switch" : c.type === "number" ? "number" : c.type === "datetime" ? "datetime" : c.type === "date" ? "date" : "text",
      sortable: c.name === "id" || c.type === "text" || c.type === "datetime",
    };
  });

  const fields: FormFields = {};
  for (const c of table.columns) {
    if (c.primary || c.autoIncrement || c.name === "id") continue;
    const fk = fkByCol.get(c.name);
    if (fk) {
      const rel = c.name.replace(/_id$/, "");
      fields[c.name] = {
        label: humanize(rel),
        type: "relation",
        relation: rel,
        model: fk.referencedTable,
        labelField: "name",
        span: "right",
        rules: c.nullable ? undefined : "required",
      };
      continue;
    }
    fields[c.name] = {
      label: humanize(c.name),
      type: c.type || "text",
      span: "left",
      rules: c.nullable ? undefined : "required",
    };
  }

  const searchable = table.columns.filter((c) => c.type === "text" && !c.primary).map((c) => c.name);

  return {
    resource: table.name,
    table: table.name,
    label: humanize(table.name),
    permissions: {
      view: `${table.name}.view`,
      manage: `${table.name}.manage`,
    },
    list: {
      defaultSort: { field: "id", dir: "desc" },
      searchable,
      columns,
    },
    form: { fields },
  };
}

export type { FieldSchema };
