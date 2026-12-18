/** Builder → Database tab: introspect tables, edit columns, diff and apply migrations. */
import { useState } from "react";
import { toast } from "sonner";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { jsonMutationHeaders } from "@/lib/http";
import type { DbColumnInfo, SchemaChange, TableInfo } from "@quaestor/spec";
import { clone } from "./helpers";

export function DatabaseTab({
  api,
  initialTables,
  onUseTable,
}: {
  api: string;
  initialTables: TableInfo[];
  onUseTable: (t: TableInfo) => void;
}) {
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
    const r = await fetch(`${api}/introspect`, {
      method: "POST",
      headers: jsonMutationHeaders(),
      body: JSON.stringify({ name }),
    });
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
        headers: jsonMutationHeaders(),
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
      const r = await fetch(`${api}/diff`, {
        method: "POST",
        headers: jsonMutationHeaders(),
        body: JSON.stringify({ current, desired }),
      });
      const j = await r.json();
      setDiff(j.changes ?? []);
      const m = await fetch(`${api}/migration`, {
        method: "POST",
        headers: jsonMutationHeaders(),
        body: JSON.stringify({ changes: j.changes ?? [] }),
      });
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
      const r = await fetch(`${api}/apply`, {
        method: "POST",
        headers: jsonMutationHeaders(),
        body: JSON.stringify({ changes: diff }),
      });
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
    setDesired({
      ...desired,
      columns: [...desired.columns, { name: "new_column", dbType: "text", type: "text", nullable: true }],
    });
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
            <Button size="sm" variant="outline" onClick={startNewTable}>
              + Таблица
            </Button>
            <Button size="sm" variant="outline" onClick={reload} aria-label="Обновить таблицы">
              ↻
            </Button>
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
            <CardTitle>
              {creatingNew ? "Новая таблица" : desired ? `Колонки: ${desired.name}` : "Выберите таблицу"}
            </CardTitle>
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="outline" onClick={addColumn} disabled={!desired}>
                + Колонка
              </Button>
              {creatingNew ? (
                <>
                  <Button size="sm" variant="outline" onClick={() => createNewTable(false)} disabled={!desired || busy}>
                    SQL
                  </Button>
                  <Button size="sm" onClick={() => createNewTable(true)} disabled={!desired || busy}>
                    Создать таблицу
                  </Button>
                </>
              ) : (
                <>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => desired && onUseTable(desired)}
                    disabled={!desired}
                  >
                    Создать ресурс из таблицы
                  </Button>
                  <Button size="sm" onClick={computeDiff} disabled={!desired || busy}>
                    Diff
                  </Button>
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
                  <TableRow>
                    <TableHead>Имя</TableHead>
                    <TableHead>Тип</TableHead>
                    <TableHead>Nullable</TableHead>
                    <TableHead>PK</TableHead>
                    <TableHead />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {desired.columns.map((c, idx) => (
                    <TableRow key={idx}>
                      <TableCell>
                        <Input
                          value={c.name}
                          onChange={(e) => updateColumn(idx, { name: e.target.value })}
                          className="h-8"
                        />
                      </TableCell>
                      <TableCell>
                        <Input
                          value={c.dbType}
                          onChange={(e) => updateColumn(idx, { dbType: e.target.value })}
                          className="h-8 w-32"
                        />
                      </TableCell>
                      <TableCell>
                        <Checkbox
                          checked={c.nullable}
                          onCheckedChange={(v) => updateColumn(idx, { nullable: v === true })}
                        />
                      </TableCell>
                      <TableCell>
                        <Checkbox
                          checked={!!c.primary}
                          onCheckedChange={(v) => updateColumn(idx, { primary: v === true })}
                        />
                      </TableCell>
                      <TableCell>
                        <Button size="sm" variant="ghost" onClick={() => removeColumn(idx)}>
                          ✕
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            ) : (
              <p className="text-sm text-muted-foreground">Выберите или создайте таблицу.</p>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Diff миграции ({diff.length})</CardTitle>
          </CardHeader>
          <CardContent className="space-y-2">
            <div className="flex flex-wrap gap-1">
              {diff.map((c, i) => (
                <Badge key={i} variant="secondary">
                  {c.type} {c.table} {c.column?.name ?? c.to ?? ""}
                </Badge>
              ))}
            </div>
            {diff.length === 0 && !sql && <p className="text-sm text-muted-foreground">Нет изменений. Нажмите Diff.</p>}
            <pre className="max-h-48 overflow-auto rounded bg-muted p-2 text-xs">{sql || "—"}</pre>
            {!creatingNew && (
              <Button size="sm" variant="destructive" onClick={applyMigration} disabled={!diff.length || busy}>
                Применить миграцию
              </Button>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
