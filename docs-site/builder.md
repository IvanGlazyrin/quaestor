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

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/admin/builder/tables` | list tables |
| POST | `/admin/builder/introspect` | full table info |
| POST | `/admin/builder/diff` | diff current vs desired |
| POST | `/admin/builder/migration` | generate SQL from changes |
| POST | `/admin/builder/table` | create table (`apply: true` runs it) |
| POST | `/admin/builder/apply` | apply `{ changes: [...] }` |
| POST | `/admin/builder/resource` | write YAML |
| POST | `/admin/builder/permissions` | permission keys |
| POST | `/admin/builder/model` | model stub |

## Guardrails

- The Builder never stores schema in the database - YAML in the repository is
  the single source of truth.
- `/apply` accepts a **schema diff**, not raw SQL. SQL is generated on the
  server from whitelisted identifiers only.
- All identifiers are validated before they reach SQL.
