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
`PUT|PATCH /admin/{resource}/{id}` and `DELETE /admin/{resource}/{id}`, and
attaches `HandleInertiaRequests` to them. Mount the route file in the `web`
group (`routing.web(routes::web::routes)`) so sessions and CSRF protection are
available, and provide the Inertia root view (`resources/views/app.html` with
`{{ inertia }}`) plus the UI bundle and Vite manifest like any Laravel Rust
Inertia application.

Configuration comes from the environment or from the builder:

| Variable                     | Meaning                                      | Default            |
| ---------------------------- | -------------------------------------------- | ------------------ |
| `QUAESTOR_RESOURCE_PATH`     | YAML resource directory                      | `admin/resources`  |
| `QUAESTOR_DEV` / `APP_DEBUG` | Re-scan schemas on every access (hot reload) | off                |
| `QUAESTOR_ADMIN_URL`         | Admin base URL                               | `/admin`           |
| `QUAESTOR_PER_PAGE_CAP`      | Maximum `perPage`                            | `500`              |
| `QUAESTOR_PERMISSIONS`       | Comma-separated granted permission keys      | none               |
| `QUAESTOR_ASSET_VERSION`     | Inertia asset version override               | Vite manifest hash |

## What is implemented

- `SchemaLoader`: YAML -> typed `Resource` with validation, duplicate-key
  detection, an `Arc` cache in production and hot reload in dev mode.
- Shared props through the framework's Inertia middleware:
  `contractVersion` (1), `navigation`, `permissions`, `currentUrl`, `adminUrl`.
- Handlers return `laravel::inertia::Page` for `ResourceIndex` and
  `ResourceForm`, with props matching the contract (`resource`, `records`,
  `query`, `baseUrl`, `canView`, `canManage`, ...).
- List queries on Laravel's query builder: whitelisted sort/filters, bound
  values, `defaultSort`, capped `perPage`, count + page fetch, records decoded
  to JSON.
- Write endpoints: `POST` store, `PUT|PATCH` update and `DELETE` destroy on the
  query builder (`insert`/`update`/`delete` with `Values::set` and bound
  parameters). Submitted data is validated against the field `rules` strings -
  the shared subset from `spec/rule-vectors.md` (the Rust engine passes the
  whole 198-vector fixture) plus `unique`/`exists` on the database - and only
  whitelisted columns are written: read-only, disabled and display-only fields
  never, and an empty password/hidden widget value is skipped so an untouched
  input cannot erase a stored secret.
- Validation failures answer `422` with `{ "errors": { field: message } }`; a
  successful mutation answers `303` to the resource list with an Inertia flash
  message (`laravel::inertia::flash`, overridable through
  `customMessages.flashCreate`/`flashUpdate`/`flashDelete`).
- String permission keys (`view`, `manage`, `modelCreate`, ...), with `*`
  granting everything. Write routes enforce `create`/`update`/`delete`
  (`modelCreate`/`modelUpdate`/`modelDelete`, falling back to `manage`) and
  answer `403`; read routes still only report `can*` props.

## Not implemented yet

Uploads, bulk actions, relation managers, the Builder, read-route permission
enforcement, nested form validation, and UI asset embedding (the old
`rust-embed` over a non-existent `ui/dist` was removed; serve the built UI from
`public/`).

The Go adapter remains the reference implementation.
