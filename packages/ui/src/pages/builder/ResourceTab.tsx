/** Builder → Resource tab: resource/list/filter/form schema editor with live preview. */
import { useMemo, useState } from "react";
import { toast } from "sonner";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { ListEngine } from "@/engines/list/ListEngine";
import { FormEngine } from "@/engines/form/FormEngine";
import { humanize } from "@/lib/format";
import { jsonMutationHeaders } from "@/lib/http";
import type { ColumnSchema, FieldSpan, FilterSchema, FilterType, FormFields, ResourceSchema } from "@quaestor/spec";
import { replace, sampleRecord } from "./helpers";
import { useMediaQuery } from "./use-media-query";

const SPANS: FieldSpan[] = ["left", "right", "full", "adaptive", "auto"];
const FILTER_TYPES: FilterType[] = ["checkbox", "switch", "select", "relation", "text", "date"];

export interface ResourceTabProps {
  api: string;
  widgetTypes: string[];
  res: ResourceSchema;
  setRes: (next: ResourceSchema) => void;
  onSave: () => Promise<void>;
  saving: boolean;
  savedCrudUrl: string | null;
}

export function ResourceTab({ api, widgetTypes, res, setRes, onSave, saving, savedCrudUrl }: ResourceTabProps) {
  const [newFieldName, setNewFieldName] = useState("");
  const [modelStub, setModelStub] = useState("");
  const wide = useMediaQuery("(min-width: 1024px)");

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
      const r = await fetch(`${api}/model`, {
        method: "POST",
        headers: jsonMutationHeaders(),
        body: JSON.stringify(res),
      });
      if (!r.ok) throw new Error(await r.text());
      const j = await r.json();
      setModelStub(j.model ?? "");
      toast.success("Модель сгенерирована");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Ошибка генерации модели");
    }
  }

  const editor = (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <CardTitle>Ресурс</CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <Label>resource</Label>
            <Input value={res.resource} onChange={(e) => setRes({ ...res, resource: e.target.value })} />
          </div>
          <div>
            <Label>table</Label>
            <Input value={res.table} onChange={(e) => setRes({ ...res, table: e.target.value })} />
          </div>
          <div>
            <Label>label</Label>
            <Input value={res.label} onChange={(e) => setRes({ ...res, label: e.target.value })} />
          </div>
          <div>
            <Label>icon</Label>
            <Input value={res.icon ?? ""} onChange={(e) => setRes({ ...res, icon: e.target.value })} />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex-row items-center justify-between space-y-0">
          <CardTitle>Колонки списка</CardTitle>
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              setRes({
                ...res,
                list: {
                  ...res.list,
                  columns: [...columns, { name: "new_col", label: "New", type: "text", sortable: false }],
                },
              })
            }
          >
            + Колонка
          </Button>
        </CardHeader>
        <CardContent className="space-y-1">
          {columns.map((c, i) => (
            <div key={i} className="flex items-center gap-2">
              <Input
                className="h-8"
                value={c.name}
                onChange={(e) =>
                  setRes({
                    ...res,
                    list: { ...res.list, columns: replace(columns, i, { ...c, name: e.target.value }) },
                  })
                }
              />
              <Input
                className="h-8"
                value={c.label ?? ""}
                onChange={(e) =>
                  setRes({
                    ...res,
                    list: { ...res.list, columns: replace(columns, i, { ...c, label: e.target.value }) },
                  })
                }
              />
              <Checkbox
                checked={!!c.sortable}
                onCheckedChange={(v) =>
                  setRes({
                    ...res,
                    list: { ...res.list, columns: replace(columns, i, { ...c, sortable: v === true }) },
                  })
                }
              />
              <Button
                size="sm"
                variant="ghost"
                onClick={() => setRes({ ...res, list: { ...res.list, columns: columns.filter((_, j) => j !== i) } })}
              >
                ✕
              </Button>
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
            onClick={() =>
              setRes({
                ...res,
                list: { ...res.list, filters: [...filters, { name: "is_active", label: "Активен", type: "checkbox" }] },
              })
            }
          >
            + Фильтр
          </Button>
        </CardHeader>
        <CardContent className="space-y-1">
          {filters.map((f, i) => (
            <div key={i} className="flex items-center gap-2">
              <Input
                className="h-8"
                value={f.name}
                onChange={(e) =>
                  setRes({
                    ...res,
                    list: { ...res.list, filters: replace(filters, i, { ...f, name: e.target.value }) },
                  })
                }
              />
              <Input
                className="h-8"
                value={f.label ?? ""}
                placeholder="label"
                onChange={(e) =>
                  setRes({
                    ...res,
                    list: { ...res.list, filters: replace(filters, i, { ...f, label: e.target.value }) },
                  })
                }
              />
              <Select
                value={f.type}
                onValueChange={(v) =>
                  setRes({ ...res, list: { ...res.list, filters: replace(filters, i, { ...f, type: v }) } })
                }
              >
                <SelectTrigger className="h-8 w-28">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {FILTER_TYPES.map((t) => (
                    <SelectItem key={t} value={t}>
                      {t}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => setRes({ ...res, list: { ...res.list, filters: filters.filter((_, j) => j !== i) } })}
              >
                ✕
              </Button>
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
            <Button size="sm" variant="outline" onClick={addField}>
              + Поле
            </Button>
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
                onChange={(e) =>
                  setRes({
                    ...res,
                    form: { ...res.form, fields: { ...formFields, [name]: { ...f, label: e.target.value } } },
                  })
                }
              />
              <Select
                value={f.type}
                onValueChange={(v) =>
                  setRes({ ...res, form: { ...res.form, fields: { ...formFields, [name]: { ...f, type: v } } } })
                }
              >
                <SelectTrigger className="h-8 w-28">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {widgetTypes.map((t) => (
                    <SelectItem key={t} value={t}>
                      {t}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select
                value={f.span ?? "full"}
                onValueChange={(v) =>
                  setRes({
                    ...res,
                    form: { ...res.form, fields: { ...formFields, [name]: { ...f, span: v as FieldSpan } } },
                  })
                }
              >
                <SelectTrigger className="h-8 w-24">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {SPANS.map((s) => (
                    <SelectItem key={s} value={s}>
                      {s}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Input
                className="h-8 w-28"
                value={f.rules ?? ""}
                placeholder="rules"
                onChange={(e) =>
                  setRes({
                    ...res,
                    form: {
                      ...res.form,
                      fields: { ...formFields, [name]: { ...f, rules: e.target.value || undefined } },
                    },
                  })
                }
              />
              <Button size="sm" variant="ghost" onClick={() => removeField(name)} aria-label={`Удалить ${name}`}>
                ✕
              </Button>
            </div>
          ))}
          {Object.keys(formFields).length === 0 && <p className="text-sm text-muted-foreground">Нет полей.</p>}
        </CardContent>
      </Card>

      <div className="flex flex-wrap items-center gap-2">
        <Button onClick={onSave} disabled={saving}>
          {saving ? "Сохранение…" : "Сохранить YAML"}
        </Button>
        <Button variant="outline" onClick={generateModel}>
          Сгенерировать модель
        </Button>
        {savedCrudUrl && (
          <Button variant="secondary" asChild>
            <a href={savedCrudUrl}>Открыть CRUD</a>
          </Button>
        )}
      </div>

      {modelStub && (
        <Card>
          <CardHeader>
            <CardTitle>Модель (stub)</CardTitle>
          </CardHeader>
          <CardContent>
            <pre className="max-h-48 overflow-auto rounded bg-muted p-2 text-xs">{modelStub}</pre>
          </CardContent>
        </Card>
      )}
    </div>
  );

  const preview = (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <CardTitle>Превью списка</CardTitle>
        </CardHeader>
        <CardContent>
          <ListEngine
            mock
            resource={res}
            records={{ data: [sampleRecord(res)], total: 1, perPage: 15, currentPage: 1, lastPage: 1, from: 1, to: 1 }}
            query={{ page: 1, perPage: 15, filters: {} }}
            baseUrl={"/admin/" + res.resource}
          />
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Превью формы</CardTitle>
        </CardHeader>
        <CardContent>
          <FormEngine
            resource={res}
            mode="create"
            submitUrl="#"
            baseUrl={"/admin/" + res.resource}
            onSubmit={() => {}}
          />
        </CardContent>
      </Card>
    </div>
  );

  // Side-by-side on desktop: let the editor and the live preview share the width interactively.
  if (wide) {
    return (
      <ResizablePanelGroup orientation="horizontal" className="gap-4">
        <ResizablePanel defaultSize="50%" minSize="30%">
          {editor}
        </ResizablePanel>
        <ResizableHandle withHandle />
        <ResizablePanel defaultSize="50%" minSize="30%">
          {preview}
        </ResizablePanel>
      </ResizablePanelGroup>
    );
  }

  return (
    <div className="grid grid-cols-1 gap-4">
      {editor}
      {preview}
    </div>
  );
}
