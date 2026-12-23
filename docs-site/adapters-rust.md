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
`POST /admin/{resource}/bulk-delete`, the relation endpoints
(`GET|POST /admin/{resource}/{id}/{relation}`,
`PUT|DELETE /admin/{resource}/{id}/{relation}/{relatedId}`), `POST /admin/upload` and
`GET /_quaestor/uploads/{file}`, and attaches `HandleInertiaRequests` to the
admin group. Mount the route file in the `web` group
(`routing.web(routes::web::routes)`) so sessions and CSRF protection are
available, and provide the Inertia root view (`resources/views/app.html` with
`{{ inertia }}`) plus the UI bundle and Vite manifest like any Laravel Rust
Inertia application.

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
  ranges, `HEAD`).
- String permission keys (`view`, `manage`, `modelCreate`, ...), with `*`
  granting everything and undeclared keys open. Every route enforces them like
  the Go adapter: reads `view` + `modelView`, create page/store `manage` +
  `modelCreate`, edit/update `manage` + `modelUpdate`, delete/bulk-delete
  `manage` + `modelDelete`, answering `403`; uploads scoped with
  `?resource=` require that resource's `manage`.

## Not implemented yet

Relation search case-folding on PostgreSQL (a bound `LIKE` is case-insensitive
on SQLite/MySQL only), the Builder, navigation beyond grouping resources,
field-level upload checks (`accept`/`maxSize`), deeper nested validation (one
level, no database rules inside nested widgets), and UI asset embedding (the
old `rust-embed` over a non-existent `ui/dist` was removed; serve the built UI
from `public/`).

The Go adapter remains the reference implementation.
