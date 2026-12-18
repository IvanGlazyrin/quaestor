/** Builder page helpers: immutable updates, sample records, table → resource scaffolding. */
import { humanize } from "@/lib/format";
import type { ColumnSchema, FormFields, ResourceSchema, TableInfo } from "@quaestor/spec";

export function clone<T>(v: T): T {
  return JSON.parse(JSON.stringify(v));
}

export function replace<T>(arr: T[], i: number, v: T): T[] {
  const c = arr.slice();
  c[i] = v;
  return c;
}

export function sampleRecord(res: ResourceSchema): Record<string, unknown> {
  const rec: Record<string, unknown> = { id: 1 };
  for (const c of res.list?.columns ?? [])
    if (c.name !== "id") rec[c.name.split(".")[0]] = c.type === "number" ? 0 : c.type === "switch" ? true : "—";
  return rec;
}

export function resourceFromTable(table: TableInfo): ResourceSchema {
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
      type:
        c.type === "switch"
          ? "switch"
          : c.type === "number"
            ? "number"
            : c.type === "datetime"
              ? "datetime"
              : c.type === "date"
                ? "date"
                : "text",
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
