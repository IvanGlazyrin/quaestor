---
title: Builder
keywords: admin builder, CRUD generator, database introspection, schema diff migration
description: The dev-only Quaestor Builder - database introspection, schema diff
  and migrations, resource editing and YAML persistence.
---

# Builder

The Builder is a visual constructor for resources and database tables,
available at `/admin/builder` **only** when `Env` is `local` or
`development`. It is never registered in production.

## Tabs

### Database

- Browse tables from `information_schema` (PostgreSQL / MySQL).
- Edit columns, primary keys and foreign keys of the selected table.
- Compute a schema diff and preview the generated migration SQL.
- Apply the migration.
- Create a brand-new table.

### Resource

- Edit list columns, filters and form fields with a live preview.
- On screens ≥ 1024px the editor and preview sit side by side in a resizable
  split: each pane starts at 50% and can be dragged down to 30% with the
  handle. Narrower screens stack them in one column (editor first, preview
  below).
- The preview renders the list with a sample record and the form in create
  mode.
- Create a resource directly from a database table: list columns,
  `searchable`, form fields and relation fields are derived from the table
  and its foreign keys.
- Save strictly to `admin/resources/{name}.yaml` and jump to the generated CRUD.
- Generate an optional model stub.

### Navigation & Permissions

- Set `navigation.group` / `navigation.order`.
- Generate `permissions.view` / `permissions.manage` keys.
- Everything is persisted into the same YAML resource.

## API

| Method | Path                         | Purpose                              |
| ------ | ---------------------------- | ------------------------------------ |
| GET    | `/admin/builder/tables`      | list tables                          |
| POST   | `/admin/builder/introspect`  | full table info                      |
| POST   | `/admin/builder/diff`        | diff current vs desired              |
| POST   | `/admin/builder/migration`   | generate SQL from changes            |
| POST   | `/admin/builder/table`       | create table (`apply: true` runs it) |
| POST   | `/admin/builder/apply`       | apply `{ changes: [...] }`           |
| POST   | `/admin/builder/resource`    | write YAML                           |
| POST   | `/admin/builder/permissions` | permission keys                      |
| POST   | `/admin/builder/model`       | model stub                           |

## API examples

```bash
# list tables
curl http://localhost:8000/admin/builder/tables

# introspect one table
curl -H "Content-Type: application/json" \
  -d '{"name":"todos"}' http://localhost:8000/admin/builder/introspect
```

```json
{
  "name": "todos",
  "columns": [
    { "name": "id", "dbType": "bigint", "type": "number", "nullable": false, "primary": true, "autoIncrement": true },
    { "name": "title", "dbType": "varchar(255)", "type": "text", "nullable": false }
  ],
  "primaryKey": ["id"]
}
```

```bash
# diff current vs desired schema (todos gains a due_at column)
curl -H "Content-Type: application/json" \
  -d '{"current":{"name":"todos","columns":[{"name":"id","dbType":"bigint","type":"number","primary":true,"autoIncrement":true},{"name":"title","dbType":"varchar(255)","type":"text","nullable":false}]},"desired":{"name":"todos","columns":[{"name":"id","dbType":"bigint","type":"number","primary":true,"autoIncrement":true},{"name":"title","dbType":"varchar(255)","type":"text","nullable":false},{"name":"due_at","dbType":"timestamp","type":"datetime","nullable":true}]}}' \
  http://localhost:8000/admin/builder/diff
# -> {"changes":[{"type":"add_column","table":"todos","column":{"name":"due_at","dbType":"timestamp","type":"datetime","nullable":true}}]}

# generate migration SQL from the diff
curl -H "Content-Type: application/json" \
  -d '{"changes":[{"type":"add_column","table":"todos","column":{"name":"due_at","dbType":"timestamp","type":"datetime","nullable":true}}],"dialect":"postgres"}' \
  http://localhost:8000/admin/builder/migration
# -> {"sql":"ALTER TABLE \"todos\" ADD COLUMN \"due_at\" timestamp;\n"}

# create a table (apply: true runs the SQL)
curl -H "Content-Type: application/json" \
  -d '{"table":{"name":"notes","columns":[{"name":"id","dbType":"bigint","type":"number","primary":true,"autoIncrement":true},{"name":"body","dbType":"text","type":"textarea","nullable":true}],"primaryKey":["id"]},"apply":true}' \
  http://localhost:8000/admin/builder/table
# -> {"sql":"CREATE TABLE ...","applied":true}

# apply a schema diff
curl -H "Content-Type: application/json" \
  -d '{"changes":[{"type":"add_column","table":"todos","column":{"name":"due_at","dbType":"timestamp","type":"datetime","nullable":true}}],"dialect":"postgres"}' \
  http://localhost:8000/admin/builder/apply
# -> {"applied":true,"sql":"ALTER TABLE \"todos\" ADD COLUMN \"due_at\" timestamp;\n"}
```

`POST /admin/builder/introspect` returns `503` when no `Introspector` is
configured (the Database tab is empty then).

## Guardrails

- The Builder never stores schema in the database - YAML in the repository is
  the single source of truth.
- `/apply` accepts a **schema diff**, not raw SQL. SQL is generated on the
  server from whitelisted identifiers only.
- All identifiers are validated before they reach SQL.
