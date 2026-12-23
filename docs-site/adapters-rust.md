---
title: Rust adapter
keywords: Rust admin panel adapter, laravel-rust, Inertia, query builder
description: The Rust adapter for Quaestor - crate layout, Laravel Rust integration and current status.
---

# Rust adapter

`adapters/laravel-rust` - crate `quaestor-laravel-rust`, a library that
implements the adapter side of `spec/inertia-contract.ts` on
[Laravel Rust](https://laravel.com/rust) 0.5 (`Router`, `laravel::inertia`, the
database query builder).

## Dependencies

```toml
[dependencies]
laravel-rust = { version = "0.5", features = ["database-sqlite"] }
serde = { version = "1", features = ["derive"] }
serde_json = "1"
serde_urlencoded = "0.7"
serde_yaml_ng = "0.10"
indexmap = { version = "2", features = ["serde"] }
```

`database-sqlite` is enabled so the crate builds and tests out of the box;
applications using PostgreSQL or MySQL enable that driver on their own
`laravel-rust` dependency (Cargo features are additive).

## Usage

Register the admin routes from a route file:

```rust
use laravel::prelude::*;
use quaestor_laravel_rust::Admin;

fn web(route: &mut Router) {
    Admin::from_env().routes(route);
}
```

`Admin::routes` registers `GET /admin/{resource}`, `GET /admin/{resource}/create`,
`GET /admin/{resource}/{id}/edit`, `POST /admin/{resource}`,
`PUT|PATCH /admin/{resource}/{id}`, `DELETE /admin/{resource}/{id}`,
`POST /admin/{resource}/bulk-delete`, `POST /admin/{resource}/reorder`,
`GET /admin/{resource}/export`, `POST /admin/{resource}/import`,
`POST /admin/{resource}/{id}/actions/{handler}`, the relation endpoints
(`GET|POST /admin/{resource}/{id}/{relation}`,
`PUT|DELETE /admin/{resource}/{id}/{relation}/{relatedId}`), `POST /admin/upload` and
`GET /_quaestor/uploads/{file}`, and attaches `HandleInertiaRequests` to the
admin group. In dev mode (the schema loader's dev flag, `QUAESTOR_DEV` /
`APP_DEBUG`) it also registers the Builder page (`GET /admin/builder`) and its
API (`/admin/builder/tables|introspect|diff|migration|table|apply|resource|permissions|model`).
Mount the route file in the `web` group
(`routing.web(routes::web::routes)`) so sessions and CSRF protection are
available, and provide the Inertia root view (`resources/views/app.html` with
`{{ inertia }}`) plus the UI bundle and Vite manifest like any Laravel Rust
Inertia application.

Record actions are registered on the builder:

```rust
use quaestor_laravel_rust::{ActionFlash, ActionResult, Admin};

Admin::from_env()
    .action("todos", "onSave", |context| {
        Ok(ActionResult::new().flash(ActionFlash::success("Saved")))
    })
    .action_permission("todos", "onDelete", "modelDelete")
    .routes(route);
```

Configuration comes from the environment or from the builder:

| Variable                     | Meaning                                      | Default              |
| ---------------------------- | -------------------------------------------- | -------------------- |
| `QUAESTOR_RESOURCE_PATH`     | YAML resource directory                      | `admin/resources`    |
| `QUAESTOR_DEV` / `APP_DEBUG` | Re-scan schemas on every access (hot reload) | off                  |
| `QUAESTOR_ADMIN_URL`         | Admin base URL                               | `/admin`             |
| `QUAESTOR_PER_PAGE_CAP`      | Maximum `perPage`                            | `500`                |
| `QUAESTOR_PERMISSIONS`       | Comma-separated granted permission keys      | none                 |
| `QUAESTOR_ASSET_VERSION`     | Inertia asset version override               | Vite manifest hash   |
| `QUAESTOR_UPLOAD_DISK`       | Storage disk for uploads                     | default disk         |
| `QUAESTOR_UPLOAD_DIR`        | Directory on that disk                       | `uploads`            |
| `QUAESTOR_UPLOAD_URL`        | URL uploads are served from                  | `/_quaestor/uploads` |
| `QUAESTOR_UPLOAD_PERMISSION` | Permission for unscoped uploads              | none                 |

## What is implemented

- `SchemaLoader`: YAML -> typed `Resource` with validation, duplicate-key
  detection, an `Arc` cache in production and hot reload in dev mode.
- Shared props through the framework's Inertia middleware:
  `contractVersion` (1), `navigation`, `permissions`, `currentUrl`, `adminUrl`.
- Handlers return `laravel::inertia::Page` for `ResourceIndex` and
  `ResourceForm`, with props matching the contract (`resource`, `records`,
  `query`, `baseUrl`, `canView`, `canManage`, `canCreate`, `canUpdate`,
  `canDelete`, ...).
- List queries on Laravel's query builder: whitelisted sort/filters, bound
  values, `defaultSort`, capped `perPage`, count + page fetch, records decoded
  to JSON.
- Write endpoints: `POST` store, `PUT|PATCH` update, `DELETE` destroy and
  `POST .../bulk-delete` on the query builder (`insert`/`update`/`delete` with
  `Values::set`, bound parameters and `is_in` for selected ids). Submitted data
  is validated against the field `rules` strings - the shared subset from
  `spec/rule-vectors.md` (the Rust engine passes the whole 198-vector fixture)
  plus `unique`/`exists` on the database - including `nestedform`/`repeater`
  children (`field.child`, `field.index.child`, `minItems`/`maxItems`), and only
  whitelisted columns are written: read-only, disabled and display-only fields
  never, and an empty password/hidden widget value is skipped so an untouched
  input cannot erase a stored secret. On create, read-only fields' schema
  `default`s are applied server-side (HTTP values for them are dropped first).
- Validation failures answer `422` with `{ "errors": { field: message } }`; a
  successful mutation answers `303` to the resource list with an Inertia flash
  message (`laravel::inertia::flash`, overridable through
  `customMessages.flashCreate`/`flashUpdate`/`flashDelete`).
- Record actions (`src/action.rs`): `POST /{resource}/{id}/actions/{handler}`
  runs a handler registered with `Admin::action(resource, handler, fn)`
  (`"*"` = every resource; re-registration replaces), receiving an
  `ActionContext` (resource, id, decoded body, request snapshot) and returning
  an `ActionResult` (`data`, `redirect`, `flash`). The route requires
  `manage`, the handler its `modelUpdate` permission by default (overridable
  per handler with `Admin::action_permission`). Unknown handlers and records
  are `404`, unreadable bodies `400` (oversized `413`), errors and panics
  `500` - a panic is caught, logged with its stack, and never crashes the
  request or reaches the client.
- Reordering (`src/reorder.rs`): `list.reorder: true` (+ `list.reorderColumn`,
  default `sort_order`, validated as an identifier) enables
  `POST /{resource}/reorder` with the Go adapter's three body forms (`ids`,
  October's `record_ids`+`sort_orders`, `id`+`position`). The read runs inside
  the write transaction (row lock where supported), distinct sort values are
  permuted so other pages keep theirs, and duplicated/NULL values trigger a
  whole-table renumbering. Requires `manage` + `modelUpdate`; answers
  `{ok, ids}` or an Inertia `303` redirect.
- CSV import/export (`src/importexport.rs`): `list.exportable` /
  `list.importable` enable `GET /{resource}/export` (the current list
  selection, UTF-8 with BOM, visible columns, 10 000 rows, formula injection
  neutralized) and `POST /{resource}/import` (multipart `file` or raw body,
  10 MB cap, header whitelisted against the writable columns, per-row
  validation and insert, `{imported, skipped, errors?}`). Export requires
  `view` + `modelView`, import `manage` + `modelCreate`.
- Relation managers (`relationManager:` on a form field, `src/relation.rs`):
  `GET /{resource}/{id}/{relation}` answers `{attached, available}` as plain
  JSON - pivot kinds (`belongsToMany`, `morphToMany`) through a pivot `JOIN`
  with pivot columns shaped into a `_pivot` object, `hasMany`/`hasOne`/
  `morphMany` children by foreign key (+ morph type), and `belongsTo`/`morphTo`
  by the owner's foreign key / polymorphic pair. The available options are the
  not-yet-attached rows, paged with the Go adapter's `perPage`/`page`/`q`
  controls (50 rows by default, capped at 200). `POST` attaches ids in one
  transaction and creates related records from a `data` payload, `PUT`
  updates the declared pivot columns and/or the related record from `data`
  (with neither, the body itself is the related record), and `DELETE` detaches
  a pivot row or deletes the related row (children in the owner scope;
  `belongsTo`/`morphTo` targets after clearing the owner link). Related
  writes are ownership-checked like Go, and relation-manager fields submitted
  with the main form are synced after the parent row in the same transaction
  (pivot `sync`, child create/update, owner link). Permissions follow Go:
  `manage` for the relation read, plus
  `modelCreate`/`modelUpdate`/`modelDelete` for the mutations. The edit page
  preloads the contract's `relationManagers` props.
- Uploads over the framework's file storage (`laravel::storage`):
  `POST /admin/upload` stores one multipart file (`UploadedFile::store`) and
  answers `{url, path, name, size, disk}`; `GET /_quaestor/uploads/{file}`
  serves it with `FileResponse` (content type, `nosniff`, sandboxing CSP,
  ranges, `HEAD`). When the request names a schema field
  (`?resource=<name>&field=<field>`), the field's `accept` and `maxSize` are
  enforced like the Go adapter (`415` / `413`; the sniffed content type, never
  the client's, decides MIME matches), and an unresolvable `?field=` answers
  `400`.
- String permission keys (`view`, `manage`, `modelCreate`, ...), with `*`
  granting everything and undeclared keys open. Every route enforces them like
  the Go adapter: reads `view` + `modelView`, create page/store `manage` +
  `modelCreate`, edit/update `manage` + `modelUpdate`, delete/bulk-delete
  `manage` + `modelDelete`, reorder `manage` + `modelUpdate`, import `manage` +
  `modelCreate`, export `view` + `modelView`, and actions `manage` plus the
  handler's model permission (default `modelUpdate`), answering `403`;
  uploads scoped with `?resource=` require that resource's `manage`.
- Builder (`src/builder.rs`, dev mode only, like the Go adapter):
  - the `Builder` Inertia page (`GET /admin/builder`) with the introspected
    tables, the loaded resource YAML (`resources`), the navigation tree,
    `permissionKeys`, `pendingChanges`, `tab`, `baseUrl` and `environment`;
  - database introspection (`GET /admin/builder/tables`,
    `POST /admin/builder/introspect`) through the framework's schema
    inspector (`pragma_table_list`/`pragma_table_xinfo` on SQLite,
    `information_schema` on MySQL/PostgreSQL), in the Go adapter's
    `TableInfo`/`DbColumnInfo`/`ForeignKeyInfo` JSON with normalized widget
    types, primary keys and foreign keys;
  - schema diff (`/diff`) and SQL generation (`/migration`) with validated,
    quoted identifiers and a `postgres`/`mysql`/`sqlite` dialect (submitted,
    else the connection driver, else PostgreSQL);
  - create table (`/table`, `apply: true` runs it) and apply migration
    (`/apply`): the client sends a schema diff, never raw SQL; executing DDL
    requires a loopback client or the `builder.apply` permission;
  - resource persistence (`/resource`): the validated resource is written to
    `admin/resources/{name}.yaml` (YAML is the only store) and the loader is
    reloaded, so the CRUD is immediately available; `/permissions` generates
    the `view`/`manage` keys and `/model` a Rust model stub (`{name}.rs`).

## Not implemented yet

Navigation beyond grouping resources (a navigation config file or a custom
navigation callback), and deeper nested validation: nested widgets are
validated one level, database-backed rules included - a child row's `unique`
excludes that row's own id (`id`, or `props.itemKey`), never the parent's,
and a row without an id excludes nothing. Deeper levels and conditional
visibility are not walked. `unique`/`exists` are checked before the write,
but a concurrent insert can still race past them (put a unique index on the
column).

Builder DDL depends on the database: an `alter_column` migration fails on
SQLite, which has no `ALTER COLUMN` (the diff and the SQL preview still
work); introspection, create table and apply work on SQLite, MySQL and
PostgreSQL.

Relation search folds case with `LOWER(CAST(..))` and escapes LIKE
metacharacters, like Go; SQLite folds ASCII only, so non-ASCII text stays
case-sensitive there.

UI assets are not embedded: `adapters/laravel-rust` has no `ui/dist` (the
sync script targets the Go and PHP adapters), and a Laravel Rust application
serves the built UI from `public/` through Vite (`laravel-vite-rust` renders
the tags of the Inertia root view), so the adapter has nothing to embed or
serve.

The Go adapter remains the reference implementation.
